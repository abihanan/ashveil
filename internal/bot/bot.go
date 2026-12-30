package bot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/ai"
	"ashveil/internal/commands"
	"ashveil/internal/config"
	"ashveil/internal/db"
	"ashveil/internal/guard"
	"ashveil/internal/tools"
)

const (
	genericError = "Maaf, lagi ada gangguan. Coba lagi sebentar lagi ya."
)

var (
	mentionRe = regexp.MustCompile(`@\d+`)
)

type bot struct {
	cfg    config.Config
	db     *db.DB
	ai     *ai.Client
	client *whatsmeow.Client

	reminderMu sync.Mutex

	presenceMu sync.Mutex
	presence   map[string]bool

	games      *commands.GameManager
	ww         *commands.WerewolfManager
	lottery    *commands.LotteryManager
	loanVerify *commands.LoanVerifyManager

	personalityFile string  // kosong = personalities.md di folder kerja
	ttsTempo        float64 // 0 = normal (1)

	startedAt time.Time

	downloadMu   sync.Mutex
	downloadLast map[string]time.Time

	robMu         sync.Mutex
	robLast       map[string]time.Time
	robTargetLast map[string]time.Time

	stopOnce         sync.Once
	stopCh           chan struct{}
	stopMu           sync.Mutex
	restartRequested bool
}

func (b *bot) requestStop(restart bool) {
	b.stopMu.Lock()
	b.restartRequested = restart
	b.stopMu.Unlock()
	b.stopOnce.Do(func() { close(b.stopCh) })
}

func (b *bot) takeRestart() bool {
	b.stopMu.Lock()
	defer b.stopMu.Unlock()
	return b.restartRequested
}

// Run menyiapkan database, koneksi WhatsApp, dan menjalankan bot sampai
// dihentikan lewat sinyal atau perintah owner.
func Run() error {
	cfg := config.Load(".env")
	ownerState, modelState := "kosong", "kosong"
	if guard.UserPart(cfg.OwnerNumber) != "" {
		ownerState = "terisi"
	}
	if cfg.GeminiModel != "" {
		modelState = "terisi"
	}
	fmt.Printf("[info] konfigurasi: OWNER_NUMBER=%s GEMINI_MODEL=%s TTS_TEMPO=%g\n", ownerState, modelState, cfg.TTSTempo)

	store, err := db.Open("ashveil.db")
	if err != nil {
		return fmt.Errorf("membuka database: %w", err)
	}
	defer store.Close()
	mode, _ := store.GetSetting(settingMode)
	if mode == "" {
		mode = "public"
	}
	fmt.Println("[info] mode bot:", mode)

	ctx := context.Background()
	container, err := sqlstore.New(ctx, "sqlite", "file:whatsmeow.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)", nil)
	if err != nil {
		return fmt.Errorf("membuka sesi WhatsApp: %w", err)
	}
	defer container.Close()
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("membaca sesi WhatsApp: %w", err)
	}

	client := whatsmeow.NewClient(device, nil)
	aiClient := ai.New(cfg.GeminiAPIKey, cfg.GeminiModel)
	aiClient.SetMenu(commands.MenuText("lengkap"))
	aiClient.SetMenuSummary(commands.MenuText())
	aiClient.SetDataFile("data.md")
	aiClient.SetOpenRouterKey(cfg.OpenRouterAPIKey)
	aiClient.SetTTSModel(cfg.OpenRouterTTSModel, cfg.OpenRouterTTSVoice)
	b := &bot{
		cfg:          cfg,
		db:           store,
		ai:           aiClient,
		client:       client,
		presence:     map[string]bool{},
		games:        commands.NewGameManager(),
		ww:           commands.NewWerewolfManager(),
		lottery:      commands.NewLotteryManager(),
		loanVerify:   commands.NewLoanVerifyManager(),
		ttsTempo:     cfg.TTSTempo,
		startedAt:    time.Now(),
		downloadLast: map[string]time.Time{},
		stopCh:       make(chan struct{}),
	}
	b.ensureDefaultAIPersonas()
	aiClient.SetNames(b.aiNames())
	b.applyAIPersonalities(b.effectivePersonalities())
	switch n := len(b.loadPersonalityMarkdown()); {
	case n > 0:
		fmt.Printf("[info] kepribadian dari %s dimuat untuk %d nama AI\n", b.personalityPath(), n)
	case !fileExists(b.personalityPath()):
		fmt.Printf("[warn] %s tidak ditemukan (dicari dari folder kerja bot dan folder binary) — kepribadian AI memakai bawaan database/perintah\n", b.personalityPath())
	default:
		fmt.Printf("[warn] %s dimuat tapi tidak ada bagian yang cocok dengan nama AI aktif (%s)\n", b.personalityPath(), strings.Join(b.aiNames(), ", "))
	}

	client.AddEventHandler(b.handleEvent)

	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		select {
		case <-b.stopCh:
			stop()
		case <-runCtx.Done():
		}
	}()

	if client.Store.ID == nil {
		if !b.pair() {
			return errors.New("pairing WhatsApp gagal")
		}
	} else if err := client.Connect(); err != nil {
		return fmt.Errorf("terhubung ke WhatsApp: %w", err)
	}

	go b.reminderLoop(runCtx)

	<-runCtx.Done()
	fmt.Println("Menghentikan bot...")
	client.Disconnect()
	if b.takeRestart() {
		if err := startRestartedProcess(); err != nil {
			fmt.Println("[error] restart:", err)
		}
	}
	return nil
}

// pair menampilkan QR di terminal sampai berhasil dipindai.
func (b *bot) pair() bool {
	qrChan, err := b.client.GetQRChannel(context.Background())
	if err != nil {
		fmt.Println("Gagal menyiapkan QR:", err)
		return false
	}
	if err := b.client.Connect(); err != nil {
		fmt.Println("Gagal terhubung:", err)
		return false
	}
	for item := range qrChan {
		switch item.Event {
		case "code":
			fmt.Println("Scan QR berikut dari WhatsApp > Perangkat Tertaut:")
			qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout)
		case "success":
			fmt.Println("Pairing berhasil.")
			return true
		default:
			fmt.Println("Pairing gagal:", item.Event)
			return false
		}
	}
	return false
}

func (b *bot) handleEvent(evt any) {
	switch v := evt.(type) {
	case *events.Message:
		go b.handleMessage(v)
	case *events.Presence:
		b.updatePresence(v)
	case *events.Connected:
		fmt.Println("Bot terhubung")
		go b.flushReminders()
	case *events.Disconnected:
		fmt.Println("Koneksi terputus, menyambung ulang...")
	case *events.LoggedOut:
		fmt.Println("Sesi logout. Hapus whatsmeow.db lalu jalankan ulang bot untuk scan QR.")
	}
}

func (b *bot) reminderLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.flushReminders()
			b.flushSuggestions()
		}
	}
}

// flushReminders mengirim pengingat yang sudah waktunya; yang terlewat
// saat bot mati dikirim juga, diberi tanda terlambat.
func (b *bot) flushReminders() {
	if !b.client.IsConnected() {
		return
	}
	b.reminderMu.Lock()
	defer b.reminderMu.Unlock()

	now := time.Now().UnixMilli()
	due, err := b.db.DueReminders(now)
	if err != nil {
		fmt.Println("[error] ambil pengingat:", err)
		return
	}
	for _, r := range due {
		jid, err := types.ParseJID(r.JID)
		if err != nil {
			fmt.Println("[error] JID pengingat tidak valid:", err)
			if err := b.db.DeleteReminder(r.ID); err != nil {
				fmt.Println("[error] hapus pengingat:", err)
			}
			continue
		}
		text := "⏰ Pengingat"
		if r.FireAt < now-1000 {
			text += " (terlambat)"
		}
		text += ": " + r.Message
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err = b.client.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
		cancel()
		if err != nil {
			fmt.Println("[error] kirim pengingat:", err)
			continue
		}
		if err := b.db.DeleteReminder(r.ID); err != nil {
			fmt.Println("[error] hapus pengingat:", err)
		}
	}
	b.flushOverdueLoans()
}

func (b *bot) handleMessage(evt *events.Message) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("[error] panic saat memproses pesan:", r)
			fmt.Println(string(debug.Stack()))
		}
	}()
	if evt.Info.IsFromMe && evt.Message != nil {
		if cmd, _ := guard.ParseCommand(messageText(evt.Message)); cmd != "" {
			fmt.Printf("[info] pesan fromMe diabaikan: cmd=.%s\n", cmd)
		}
	}
	if err := b.processMessage(evt); err != nil {
		cmd, _ := guard.ParseCommand(messageText(evt.Message))
		fmt.Printf("[error] proses pesan (cmd=.%s): %v\n", cmd, err)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := b.replyText(ctx, evt.Info.Chat, evt, genericError); err != nil {
			fmt.Println("[error] kirim pesan error:", err)
		}
	}
}

func chatKind(isGroup bool, chat types.JID) string {
	if isGroup {
		return "grup"
	}
	return "pribadi/" + jidServer(chat)
}

func jidServer(j types.JID) string {
	if j.IsEmpty() {
		return "kosong"
	}
	if j.Server == "" {
		return "kosong"
	}
	return j.Server
}

// senderInfo hanya memuat jenis server JID, bukan nomor, supaya aman di log.
func senderInfo(info types.MessageInfo) string {
	alt := jidServer(info.SenderAlt)
	if info.SenderAlt.IsEmpty() {
		alt = "tidak-ada"
	}
	return fmt.Sprintf("sender=%s alt=%s", jidServer(info.Sender), alt)
}

// messageBeforeStart menandai pesan backlog yang diserahkan ulang WhatsApp
// setelah bot nyala; pesan seperti itu tidak boleh dibalas.
func (b *bot) messageBeforeStart(info types.MessageInfo) bool {
	return !b.startedAt.IsZero() && !info.Timestamp.IsZero() && info.Timestamp.Before(b.startedAt)
}

func (b *bot) processMessage(evt *events.Message) error {
	info := evt.Info
	if info.IsFromMe || evt.Message == nil {
		return nil
	}
	msg := evt.Message
	text := messageText(msg)
	cmd, args := guard.ParseCommand(text)
	chat := info.Chat
	isGroup := info.IsGroup || chat.Server == types.GroupServer
	ctx := context.Background()

	if b.messageBeforeStart(info) {
		label := "chat biasa"
		if cmd != "" {
			label = "cmd=." + cmd
		}
		fmt.Printf("[info] pesan lama sebelum bot start diabaikan: %s chat=%s %s\n",
			label, chatKind(isGroup, chat), senderInfo(info))
		return nil
	}
	if b.autoReadEnabled() {
		b.markRead(ctx, info)
	}
	if b.selfModeEnabled() && !b.isOwner(info) {
		if cmd != "" {
			fmt.Printf("[info] diabaikan: mode self dan pengirim bukan owner (cmd=.%s chat=%s %s)\n",
				cmd, chatKind(isGroup, chat), senderInfo(info))
		}
		return nil
	}

	if cmd != "" {
		if cmd != "afk" {
			b.clearAFKIfSet(ctx, evt, chat, info)
		}
		fmt.Printf("[info] perintah .%s: chat=%s %s owner=%v\n",
			cmd, chatKind(isGroup, chat), senderInfo(info), b.isOwner(info))
		return b.handleCommand(ctx, evt, chat, isGroup, cmd, args, info)
	}

	if strings.TrimSpace(text) == "" {
		return nil
	}
	b.clearAFKIfSet(ctx, evt, chat, info)
	if isGroup {
		if b.afkMentionNotice(ctx, evt, chat, info) {
			return nil
		}
	}

	key := historyKey(info)
	if b.groupCategoryOn(chat, isGroup, "game") {
		reward := b.games.Reward(key)
		reply, handled, done, won := b.games.HandleText(key, text)
		if handled {
			return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
		}
	}
	if b.groupCategoryOn(chat, isGroup, "media") {
		if handled, err := b.trySendMediaName(ctx, evt, chat, text); handled {
			return err
		}
	}
	if !b.aiChatAllowed(chat, isGroup) {
		return nil
	}

	botUsers := b.botUserParts()
	ci := contextInfo(msg)
	clean, calledName, wake := guard.ExtractBotPromptMatch(text, b.aiNames())
	if !wake {
		clean = strings.TrimSpace(mentionRe.ReplaceAllString(text, ""))
	}
	// teks biasa: pribadi selalu dijawab AI; grup hanya saat nama bot disebut,
	// di-tag, atau me-reply pesan bot
	triggered := !isGroup ||
		wake ||
		guard.HasBotMention(ci.GetMentionedJID(), botUsers) ||
		guard.IsReplyToBot(ci.GetParticipant(), botUsers)
	if !triggered {
		return nil
	}
	if clean == "" {
		return nil
	}
	actx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	answer, err := b.ai.AskWithProfileAs(actx, historyKey(info), clean, quotedText(ci), b.aiProfileFor(info), calledName)
	if err != nil {
		return err
	}
	return b.replyChatAnswer(ctx, chat, evt, answer)
}

func (b *bot) handleCommand(ctx context.Context, evt *events.Message, chat types.JID, isGroup bool, cmd, args string, info types.MessageInfo) error {
	switch cmd {
	case "ping":
		return b.replyText(ctx, chat, evt, "pong")
	case "menu":
		return b.replyText(ctx, chat, evt, commands.MenuText(args))
	case "help":
		return b.handleHelp(ctx, evt, chat, args)
	case "reset":
		b.ai.Reset(historyKey(info))
		return b.replyText(ctx, chat, evt, "Riwayat chat sudah direset.")
	case "tanya":
		return b.handleTanya(ctx, evt, chat, args, info)
	case "profile", "profil":
		return b.handleProfile(ctx, evt, chat, args, info, isGroup)
	case "profilai", "aiprofile", "aiprofil":
		return b.handleProfileAI(ctx, evt, chat, args, info)
	case "stiker", "sticker", "s":
		return b.handleSticker(ctx, evt, chat)
	case "ingatkan":
		return b.handleIngatkan(ctx, evt, chat, args)
	case "runtime", "rt":
		return b.handleRuntime(ctx, evt, chat)
	case "owner":
		return b.handleOwnerContact(ctx, evt, chat)
	case "donasi", "donate", "saweria", "support":
		return b.handleDonasi(ctx, evt, chat)
	case "setsaweria", "setdonasi":
		return b.handleSetSaweria(ctx, evt, chat, args)
	case "afk":
		return b.handleAFK(ctx, evt, chat, args)
	case "ringkas":
		return b.handleRingkas(ctx, evt, chat, args)
	case "saran":
		return b.handleSaran(ctx, evt, chat, args, info, isGroup)
	case "tts":
		return b.handleTTS(ctx, evt, chat, args)
	case "toqr":
		return b.handleToQR(ctx, evt, chat, args)
	case "toonce", "toviewonce":
		return b.handleToOnce(ctx, evt, chat)
	case "setexif", "exif":
		return b.handleSetExif(ctx, evt, chat, args)
	case "addmedia":
		return b.handleAddMedia(ctx, evt, chat, args)
	case "delmedia":
		return b.handleDelMedia(ctx, evt, chat, args)
	case "listmedia":
		return b.handleListMedia(ctx, evt, chat)
	case "saldo":
		return b.handleSaldo(ctx, evt, chat, info)
	case "daily":
		return b.handleDaily(ctx, evt, chat, info)
	case "transfer":
		return b.handleTransfer(ctx, evt, chat, args, info)
	case "peringkat":
		return b.handlePeringkat(ctx, evt, chat)
	case "redeem", "tebus":
		return b.handleRedeem(ctx, evt, chat, args, info)
	case "pinjam", "loan", "hutang":
		return b.handlePinjam(ctx, evt, chat, args, info)
	case "bayar", "cicil", "lunas", "bayarpinjam":
		return b.handleBayar(ctx, evt, chat, args, info)
	case "pinjaman", "kas", "kasbot", "cekpinjam":
		return b.handlePinjaman(ctx, evt, chat, info)
	case "invest", "investasi", "deposito", "dep":
		return b.handleInvest(ctx, evt, chat, args, info)
	case "tarikinvest", "cairinvest", "tarikdep", "cairkan":
		return b.handleWithdrawInvest(ctx, evt, chat, info)
	case "pasar", "market", "saham", "portofolio", "porto":
		return b.handlePasar(ctx, evt, chat, info)
	case "beli", "belisaham", "buy":
		return b.handleBeli(ctx, evt, chat, args, info)
	case "jual", "jualsaham", "sell":
		return b.handleJual(ctx, evt, chat, args, info)
	case "rampok", "rob", "copet", "maling":
		return b.handleRampok(ctx, evt, chat, info, isGroup)
	case "misi", "missions", "quest":
		return b.handleMisi(ctx, evt, chat, args, info)
	case "klaimmisi", "claimmisi":
		return b.handleClaimMisi(ctx, evt, chat, info)
	case "toko", "shop", "store":
		return b.handleToko(ctx, evt, chat, args, info)
	case "belitoko", "buyitem", "beligelar":
		return b.handleBeliToko(ctx, evt, chat, args, info)
	case "addkoin", "topup", "tambahkoin":
		return b.handleAddCoins(ctx, evt, chat, args, info, isGroup)
	case "buatredeem", "genredeem":
		return b.handleCreateRedeem(ctx, evt, chat, args)
	case "listredeem":
		return b.handleListRedeem(ctx, evt, chat)
	case "hapusredeem", "delredeem":
		return b.handleDeleteRedeem(ctx, evt, chat, args)
	case "announce", "announcement", "pengumuman", "umumkan":
		return b.handleAnnounce(ctx, evt, chat, args)
	case "download":
		return b.handleDownload(ctx, evt, chat, args, info)
	case "kick":
		return b.handleKick(ctx, evt, chat, args)
	case "add":
		return b.handleAdd(ctx, evt, chat, args)
	case "promote", "prom":
		return b.handleRole(ctx, evt, chat, args, "promote")
	case "demote", "dem":
		return b.handleRole(ctx, evt, chat, args, "demote")
	case "tagall", "tag":
		return b.handleTagAll(ctx, evt, chat, args)
	case "setname", "sname", "setsubject":
		return b.handleSetName(ctx, evt, chat, args)
	case "setdesc", "sdesc", "setdesk":
		return b.handleSetDesc(ctx, evt, chat, args)
	case "setppgroup", "setppgrup", "setppgc", "spgc":
		return b.handleSetPPGroup(ctx, evt, chat, args)
	case "editinfo", "einfo":
		return b.handleEditInfo(ctx, evt, chat, args)
	case "linkgroup", "linkgrup", "linkgc", "lgc":
		return b.handleLinkGroup(ctx, evt, chat, args)
	case "revoke", "resetlink":
		return b.handleRevoke(ctx, evt, chat, args)
	case "group", "grup":
		return b.handleGroupOpenClose(ctx, evt, chat, args)
	case "opentime", "otime":
		return b.handleOpenCloseTime(ctx, evt, chat, args, cmd)
	case "closetime", "ctime":
		return b.handleOpenCloseTime(ctx, evt, chat, args, cmd)
	case "groupsettings", "gs":
		return b.handleGroupSettings(ctx, evt, chat, args)
	case "listonline", "lon", "liston":
		return b.handleListOnline(ctx, evt, chat, args)
	case "mode":
		return b.handleMode(ctx, evt, chat, args)
	case "autoread", "aread":
		return b.handleAutoread(ctx, evt, chat, args)
	case "aichat", "ai":
		return b.handleAIChat(ctx, evt, chat, args)
	case "setnamaai", "setainama", "ainama":
		return b.handleAINames(ctx, evt, chat, args)
	case "setpersonality", "setkepribadian", "persona", "setpersona":
		return b.handleAIPersonality(ctx, evt, chat, args)
	case "restart", "rs":
		return b.handleRestart(ctx, evt, chat)
	case "shutdown", "sd":
		return b.handleShutdown(ctx, evt, chat)
	case "backup", "exportdata", "ambildata", "exp":
		return b.handleBackup(ctx, evt, chat, isGroup)
	case "block":
		return b.handleBlock(ctx, evt, chat, args, true)
	case "unblock":
		return b.handleBlock(ctx, evt, chat, args, false)
	case "leave":
		return b.handleLeave(ctx, evt, chat, isGroup)
	case "status":
		return b.handleStatus(ctx, evt, chat, args)
	case "setpp", "setppbot":
		return b.handleSetPP(ctx, evt, chat)
	case "tebak":
		return b.handleTebak(ctx, evt, chat, args, info, isGroup)
	case "kuismath", "math":
		return b.handleKuismath(ctx, evt, chat, args, info, isGroup)
	case "tictactoe", "ttt", "ttc":
		return b.handleTTT(ctx, evt, chat, args, info, isGroup)
	case "suit":
		return b.handleSuit(ctx, evt, chat, args, info, isGroup)
	case "suitpvp":
		return b.handlePvp(ctx, evt, chat, "suit "+args, info, isGroup)
	case "tanding", "pvp", "tantang":
		return b.handlePvp(ctx, evt, chat, args, info, isGroup)
	case "tebakangka":
		return b.handleTebakAngka(ctx, evt, chat, args, info, isGroup)
	case "katla":
		return b.handleKatla(ctx, evt, chat, args, info, isGroup)
	case "hangman":
		return b.handleHangman(ctx, evt, chat, args, info, isGroup)
	case "family100":
		return b.handleFamily100(ctx, evt, chat, args, info, isGroup)
	case "kuis", "trivia":
		return b.handleKuis(ctx, evt, chat, args, info, isGroup)
	case "caklontong", "lontong":
		return b.handleCaklontong(ctx, evt, chat, args, info, isGroup)
	case "tebakemoji", "emoji":
		return b.handleTebakEmoji(ctx, evt, chat, args, info, isGroup)
	case "tebakbendera", "bendera":
		return b.handleTebakBendera(ctx, evt, chat, args, info, isGroup)
	case "tebakgambar":
		return b.handleBankImageGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebakGambarDiff)
	case "tebakkabupaten":
		return b.handleBankImageGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebakKabupatenDiff)
	case "tebakkata":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebakKataDiff)
	case "tebakkalimat":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebakKalimatDiff)
	case "tebaklagu", "tebaklirik":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebakLirikDiff)
	case "tebaktebakan":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebaktebakanDiff)
	case "tekateki":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartTekatekiDiff)
	case "asahotak":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartAsahOtakDiff)
	case "siapakahaku":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartSiapakahAkuDiff)
	case "susunkata":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartSusunKataDiff)
	case "tebakkimia":
		return b.handleBankGame(ctx, evt, chat, args, info, isGroup, b.games.StartTebakKimiaDiff)
	case "blackjack", "bj", "21":
		return b.handleBlackjack(ctx, evt, chat, args, info, isGroup)
	case "slot":
		return b.handleSlot(ctx, evt, chat, args, info, isGroup)
	case "roulette", "roul", "rolet":
		return b.handleRoulette(ctx, evt, chat, args, info, isGroup)
	case "dadu", "dice":
		return b.handleDadu(ctx, evt, chat, args, info, isGroup)
	case "koin", "coinflip", "flip":
		return b.handleKoin(ctx, evt, chat, args, info, isGroup)
	case "werewolf", "ww":
		return b.handleWerewolf(ctx, evt, chat, args, info, isGroup)
	case "lotere", "lottery", "undian":
		return b.handleLotere(ctx, evt, chat, args, info, isGroup)
	default:
		// perintah tak dikenal: di pribadi beri petunjuk, di grup diam saja
		if !isGroup {
			return b.replyText(ctx, chat, evt, "Perintah tidak dikenal. Ketik .menu untuk lihat daftar perintah.")
		}
		fmt.Printf("[info] perintah tidak dikenal di grup: .%s\n", cmd)
		return nil
	}
}

func (b *bot) handleHelp(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	if strings.TrimSpace(args) == "" {
		return b.replyText(ctx, chat, evt, commands.MenuText())
	}
	if help, ok := commands.HelpText(args); ok {
		return b.replyText(ctx, chat, evt, help)
	}
	return b.replyText(ctx, chat, evt, "Perintah tidak dikenal. Ketik .menu untuk lihat daftar perintah.")
}

func (b *bot) handleTanya(ctx context.Context, evt *events.Message, chat types.JID, question string, info types.MessageInfo) error {
	src, ok := imageSource(evt.Message)
	if question == "" || !ok {
		return b.replyText(ctx, chat, evt, "Pakai: kirim gambar dengan caption .tanya <pertanyaan>, atau reply gambar dengan .tanya <pertanyaan>.")
	}
	dctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	buf, err := b.client.Download(dctx, src.media)
	if err != nil {
		return err
	}
	answer, err := b.ai.AskImageWithProfile(dctx, question, buf, src.mime, b.aiProfileFor(info))
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, answer)
}

func (b *bot) handleSticker(ctx context.Context, evt *events.Message, chat types.JID) error {
	if src, ok := imageSource(evt.Message); ok {
		sctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.client.Download(sctx, src.media)
		if err != nil {
			return err
		}
		sticker, err := commands.MakeSticker(buf)
		if err != nil {
			return b.replyText(ctx, chat, evt, "Gambar tidak bisa dijadikan stiker.")
		}
		return b.sendSticker(sctx, chat, evt, b.stickerExif(sticker), false)
	}

	vs, ok := videoSource(evt.Message)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kirim gambar/video dengan caption .sticker, atau reply gambar/video dengan .sticker. Video maksimal 10 detik.")
	}
	if vs.seconds > commands.MaxVideoStickerSeconds {
		return b.replyText(ctx, chat, evt, "Maksimal 10 detik!")
	}
	if vs.size > commands.MaxVideoStickerInput {
		return b.replyText(ctx, chat, evt, "Video terlalu besar (maksimal 16 MB).")
	}
	ffmpeg, err := tools.FindFFmpeg()
	if err != nil {
		return errors.New("ffmpeg tidak ditemukan")
	}
	sctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	buf, err := b.client.Download(sctx, vs.media)
	if err != nil {
		return err
	}
	sticker, err := commands.MakeVideoSticker(sctx, ffmpeg, buf)
	if err != nil {
		switch {
		case errors.Is(err, commands.ErrVideoTooBig):
			return b.replyText(ctx, chat, evt, "Video terlalu besar (maksimal 16 MB).")
		case errors.Is(err, commands.ErrStickerTooBig):
			return b.replyText(ctx, chat, evt, "Stiker video terlalu besar (maksimal 1 MB). Coba video yang lebih pendek.")
		}
		return err
	}
	return b.sendSticker(sctx, chat, evt, b.stickerExif(sticker), true)
}

func (b *bot) sendSticker(ctx context.Context, chat types.JID, evt *events.Message, sticker []byte, animated bool) error {
	resp, err := b.client.Upload(ctx, sticker, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	msg := &waE2E.StickerMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileSHA256:    resp.FileSHA256,
		FileEncSHA256: resp.FileEncSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Mimetype:      proto.String("image/webp"),
		Width:         proto.Uint32(512),
		Height:        proto.Uint32(512),
		ContextInfo:   quoteContext(evt),
	}
	if animated {
		msg.IsAnimated = proto.Bool(true)
	}
	_, err = b.client.SendMessage(ctx, chat, &waE2E.Message{StickerMessage: msg})
	return err
}

func (b *bot) handleIngatkan(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	fireAt, message, err := commands.ParseReminder(args, time.Now())
	if err != nil {
		return b.replyText(ctx, chat, evt, commands.ReminderUsage)
	}
	if err := b.db.AddReminder(chat.ToNonAD().String(), fireAt.UnixMilli(), message); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Siap, pengingat \"%s\" diatur untuk %s WIB.", message, commands.FormatWIB(fireAt)))
}

func (b *bot) replyText(ctx context.Context, chat types.JID, evt *events.Message, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := b.client.SendMessage(ctx, chat, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: quoteContext(evt),
		},
	})
	return err
}

func quoteContext(evt *events.Message) *waE2E.ContextInfo {
	if evt == nil || evt.Message == nil {
		return nil
	}
	return &waE2E.ContextInfo{
		StanzaID:      proto.String(string(evt.Info.ID)),
		Participant:   proto.String(evt.Info.Sender.ToNonAD().String()),
		QuotedMessage: evt.Message,
	}
}

func historyKey(info types.MessageInfo) string {
	return info.Chat.ToNonAD().String() + "|" + info.Sender.ToNonAD().String()
}

func senderUserParts(info types.MessageInfo) []string {
	var out []string
	for _, j := range []types.JID{info.Sender, info.SenderAlt} {
		if u := guard.UserPart(j.String()); u != "" {
			out = append(out, u)
		}
	}
	return out
}

func (b *bot) botUserParts() []string {
	var out []string
	for _, j := range []types.JID{b.client.Store.GetJID(), b.client.Store.GetLID()} {
		if u := guard.UserPart(j.String()); u != "" {
			out = append(out, u)
		}
	}
	return out
}

func jidText(j types.JID) string {
	if j.IsEmpty() {
		return ""
	}
	return j.String()
}

func toMembers(ps []types.GroupParticipant) []guard.Member {
	out := make([]guard.Member, 0, len(ps))
	for _, p := range ps {
		out = append(out, guard.Member{
			JID:          jidText(p.JID),
			PhoneNumber:  jidText(p.PhoneNumber),
			LID:          jidText(p.LID),
			IsAdmin:      p.IsAdmin,
			IsSuperAdmin: p.IsSuperAdmin,
		})
	}
	return out
}

type imageSrc struct {
	media whatsmeow.DownloadableMessage
	mime  string
}

type videoSrc struct {
	media   whatsmeow.DownloadableMessage
	seconds uint32
	size    uint64
}

func contextInfo(m *waE2E.Message) *waE2E.ContextInfo {
	if m == nil {
		return nil
	}
	if x := m.GetExtendedTextMessage(); x != nil {
		return x.GetContextInfo()
	}
	if x := m.GetImageMessage(); x != nil {
		return x.GetContextInfo()
	}
	if x := m.GetVideoMessage(); x != nil {
		return x.GetContextInfo()
	}
	if x := m.GetStickerMessage(); x != nil {
		return x.GetContextInfo()
	}
	if x := m.GetDocumentMessage(); x != nil {
		return x.GetContextInfo()
	}
	if x := m.GetAudioMessage(); x != nil {
		return x.GetContextInfo()
	}
	return nil
}

func messageText(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	if c := m.GetConversation(); c != "" {
		return c
	}
	if x := m.GetExtendedTextMessage(); x != nil {
		return x.GetText()
	}
	if x := m.GetImageMessage(); x != nil {
		return x.GetCaption()
	}
	if x := m.GetVideoMessage(); x != nil {
		return x.GetCaption()
	}
	if x := m.GetDocumentMessage(); x != nil {
		return x.GetCaption()
	}
	if x := m.GetAudioMessage(); x != nil {
		return x.GetCaption()
	}
	return ""
}

func quotedText(ci *waE2E.ContextInfo) string {
	if ci == nil {
		return ""
	}
	return messageText(unwrap(ci.GetQuotedMessage()))
}

func unwrap(m *waE2E.Message) *waE2E.Message {
	for m != nil {
		switch {
		case m.GetEphemeralMessage() != nil:
			m = m.GetEphemeralMessage().GetMessage()
		case m.GetViewOnceMessage() != nil:
			m = m.GetViewOnceMessage().GetMessage()
		case m.GetViewOnceMessageV2() != nil:
			m = m.GetViewOnceMessageV2().GetMessage()
		case m.GetDocumentWithCaptionMessage() != nil:
			m = m.GetDocumentWithCaptionMessage().GetMessage()
		default:
			return m
		}
	}
	return m
}

func findImage(m *waE2E.Message) (imageSrc, bool) {
	m = unwrap(m)
	if m == nil {
		return imageSrc{}, false
	}
	if img := m.GetImageMessage(); img != nil {
		mime := img.GetMimetype()
		if mime == "" {
			mime = "image/jpeg"
		}
		return imageSrc{media: img, mime: mime}, true
	}
	if st := m.GetStickerMessage(); st != nil {
		return imageSrc{media: st, mime: "image/webp"}, true
	}
	return imageSrc{}, false
}

// imageSource: gambar dari pesan ini sendiri (caption) atau dari pesan
// yang di-reply. Stiker terhitung gambar; video/GIF tidak diterima.
func imageSource(m *waE2E.Message) (imageSrc, bool) {
	if src, ok := findImage(m); ok {
		return src, true
	}
	if ci := contextInfo(m); ci != nil {
		if src, ok := findImage(ci.GetQuotedMessage()); ok {
			return src, true
		}
	}
	return imageSrc{}, false
}

func findVideo(m *waE2E.Message) (videoSrc, bool) {
	m = unwrap(m)
	if m == nil {
		return videoSrc{}, false
	}
	if v := m.GetVideoMessage(); v != nil {
		return videoSrc{media: v, seconds: v.GetSeconds(), size: v.GetFileLength()}, true
	}
	return videoSrc{}, false
}

// videoSource: video dari pesan ini sendiri (caption) atau dari pesan yang di-reply.
func videoSource(m *waE2E.Message) (videoSrc, bool) {
	if src, ok := findVideo(m); ok {
		return src, true
	}
	if ci := contextInfo(m); ci != nil {
		if src, ok := findVideo(ci.GetQuotedMessage()); ok {
			return src, true
		}
	}
	return videoSrc{}, false
}

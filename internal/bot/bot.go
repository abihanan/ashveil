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
	"ashveil/internal/logx"
	"ashveil/internal/media"
	"ashveil/internal/search"
)

const (
	genericError = "Maaf, lagi ada gangguan. Coba lagi sebentar lagi ya."
)

var (
	mentionRe = regexp.MustCompile(`@\d+`)
)

type bot struct {
	cfg          config.Config
	wallet       db.WalletStore
	settings     db.SettingsStore
	reminders    db.ReminderStore
	afk          db.AFKStore
	mediaStore   db.MediaStore
	stats        db.StatsStore
	profiles     db.ProfileStore
	redeemStore  db.RedeemStore
	loans        db.LoanStore
	investments  db.InvestmentStore
	market       db.MarketStore
	finance      db.FinanceStore
	priceAlerts  db.PriceAlertStore
	priceHistory db.PriceHistoryStore
	missions     db.MissionStore
	shop         db.ShopStore
	businesses   db.BusinessStore
	suggestions  db.SuggestionStore
	moderation   db.ModerationStore
	ai           *ai.Client
	aiSettings   *aiSettings
	searcher     search.Searcher
	wa           waTransport
	media        *media.FFmpeg

	reminderMu sync.Mutex

	marketMu         sync.Mutex
	lastMarketBucket int64

	stickerMu      sync.Mutex
	stickerPending map[string]*stickerPending

	presenceMu sync.Mutex
	presence   map[string]bool

	games      *commands.GameManager
	ww         *commands.WerewolfManager
	lottery    *commands.LotteryManager
	loanVerify *commands.LoanVerifyManager

	ttsTempo float64 // 0 = normal (1)

	startedAt time.Time
	dbPath    string

	cooldownMu   sync.Mutex
	cooldownLast map[string]time.Time

	aiRateMu      sync.Mutex
	aiUserHits    map[string][]time.Time
	aiChatHits    map[string][]time.Time
	lastBackupDay string

	robMu         sync.Mutex
	robLast       map[string]time.Time
	robTargetLast map[string]time.Time

	stopOnce         sync.Once
	stopCh           chan struct{}
	stopMu           sync.Mutex
	restartRequested bool

	handlerMu sync.Mutex
	handlers  sync.WaitGroup
	stopping  bool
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

// menuText merender menu universal dengan informasi versi build.
func (b *bot) menuText(args ...string) string {
	return b.menuTextFor(modeUniversal, args...)
}

// refreshAIClient menyusun ulang konfigurasi AI dari setting terbaru dan
// menerapkannya ke client dalam satu panggilan.
func (b *bot) refreshAIClient() {
	if b.aiSettings == nil || b.ai == nil {
		return
	}
	b.aiSettings.apply(b.ai, b.menuText("lengkap"), b.menuText())
}

// aiChatAllowed menggabungkan saklar owner (aiSettings) dan pengaturan grup "ai".
func (b *bot) aiChatAllowed(chat types.JID, isGroup bool) bool {
	if b.aiSettings != nil && !b.aiSettings.chatEnabled() {
		return false
	}
	return b.groupCategoryOn(chat, isGroup, "ai")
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
	logx.Infof("konfigurasi: OWNER_NUMBER=%s GEMINI_MODEL=%s TTS_TEMPO=%g", ownerState, modelState, cfg.TTSTempo)

	store, err := db.Open("ashveil.db")
	if err != nil {
		return fmt.Errorf("membuka database: %w", err)
	}
	storeClosed := false
	defer func() {
		if !storeClosed {
			_ = store.Close()
		}
	}()
	mode, _ := store.GetSetting(settingMode)
	if mode == "" {
		mode = "public"
	}
	logx.Infof("mode bot: %v", mode)

	ctx := context.Background()
	container, err := sqlstore.New(ctx, "sqlite", "file:whatsmeow.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)", nil)
	if err != nil {
		return fmt.Errorf("membuka sesi WhatsApp: %w", err)
	}
	containerClosed := false
	defer func() {
		if !containerClosed {
			_ = container.Close()
		}
	}()
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("membaca sesi WhatsApp: %w", err)
	}

	client := whatsmeow.NewClient(device, nil)
	aiClient := ai.New(cfg.GeminiAPIKey, cfg.GeminiModel)
	var searcher search.Searcher
	var reader search.PageReader
	if cfg.SearxURL != "" {
		s, err := search.NewSearxNG(cfg.SearxURL)
		if err != nil {
			logx.Warnf("SEARXNG_URL tidak valid, pencarian web dimatikan")
		} else {
			searcher = s
			reader = search.NewReadabilityReader()
			logx.Infof("pencarian web SearxNG aktif")
		}
	}
	b := &bot{
		cfg:        cfg,
		ai:         aiClient,
		searcher:   searcher,
		wa:         newWAClient(client),
		media:      media.NewFFmpeg(),
		presence:   map[string]bool{},
		games:      commands.NewGameManager(),
		ww:         commands.NewWerewolfManager(),
		lottery:    commands.NewLotteryManager(),
		loanVerify: commands.NewLoanVerifyManager(),
		ttsTempo:   cfg.TTSTempo,
		startedAt:  time.Now(),
		dbPath:     "ashveil.db",
		stopCh:     make(chan struct{}),
	}
	attachStore(b, store)
	b.aiSettings = newAISettings(cfg, b.settings, b.profiles)
	b.aiSettings.searcher = searcher
	b.aiSettings.reader = reader
	b.aiSettings.ensureDefaultPersonas()
	b.aiSettings.apply(aiClient, b.menuText("lengkap"), b.menuText())
	bodies, sources := b.aiSettings.loadPersonalityBodies()
	switch n := len(bodies); {
	case n > 0:
		logx.Infof("kepribadian dimuat untuk %d nama AI dari %s", n, personalitySourcePaths(sources))
	case !b.aiSettings.hasPersonalityFiles():
		logx.Warnf("folder %s dan file %s tidak ditemukan (dicari dari folder kerja bot dan folder binary), kepribadian AI memakai bawaan database/perintah", b.aiSettings.personalityDirPath(), b.aiSettings.legacyPersonalityPath())
	default:
		logx.Warnf("file kepribadian ada tapi tidak ada yang cocok dengan nama AI aktif (%s)", strings.Join(b.aiSettings.names(), ", "))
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

	reminderDone := make(chan struct{})
	go func() {
		defer close(reminderDone)
		b.reminderLoop(runCtx)
	}()

	<-runCtx.Done()
	logx.Infof("Menghentikan bot...")
	b.handlerMu.Lock()
	b.stopping = true
	b.handlerMu.Unlock()
	client.Disconnect()

	select {
	case <-reminderDone:
	case <-time.After(2 * time.Second):
		logx.Warnf("loop pengingat belum selesai saat berhenti")
	}
	waitDone := make(chan struct{})
	go func() {
		b.handlers.Wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
	case <-time.After(5 * time.Second):
		logx.Warnf("masih ada pesan yang diproses saat berhenti")
	}
	b.cleanupState(time.Now())
	if err := container.Close(); err != nil {
		logx.Errorf("menutup sesi WhatsApp: %v", err)
	}
	containerClosed = true
	if err := store.Close(); err != nil {
		logx.Errorf("menutup database: %v", err)
	}
	storeClosed = true
	logx.Infof("bot berhenti dengan rapi")
	if b.takeRestart() {
		if err := startRestartedProcess(); err != nil {
			logx.Errorf("restart: %v", err)
		}
	}
	return nil
}

// pair menampilkan QR di terminal sampai berhasil dipindai.
func (b *bot) pair() bool {
	wa := b.wa.(*waClient)
	qrChan, err := wa.GetQRChannel(context.Background())
	if err != nil {
		logx.Errorf("Gagal menyiapkan QR: %v", err)
		return false
	}
	if err := wa.Connect(); err != nil {
		logx.Errorf("Gagal terhubung: %v", err)
		return false
	}
	for item := range qrChan {
		switch item.Event {
		case "code":
			logx.Infof("Scan QR berikut dari WhatsApp > Perangkat Tertaut:")
			qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout)
		case "success":
			logx.Successf("Pairing berhasil.")
			return true
		default:
			logx.Warnf("Pairing gagal: %v", item.Event)
			return false
		}
	}
	return false
}

func (b *bot) handleEvent(evt any) {
	switch v := evt.(type) {
	case *events.Message:
		b.handlerMu.Lock()
		if b.stopping {
			b.handlerMu.Unlock()
			return
		}
		b.handlers.Add(1)
		b.handlerMu.Unlock()
		go func() {
			defer b.handlers.Done()
			b.handleMessage(v)
		}()
	case *events.Presence:
		b.updatePresence(v)
	case *events.Connected:
		logx.Successf("Bot terhubung")
		go b.flushReminders()
	case *events.Disconnected:
		logx.Warnf("Koneksi terputus, menyambung ulang...")
	case *events.LoggedOut:
		logx.Errorf("Sesi logout. Hapus whatsmeow.db lalu jalankan ulang bot untuk scan QR.")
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
			b.flushMarketWatch()
			b.flushDailyBackup()
			b.cleanupState(time.Now())
		}
	}
}

// flushReminders mengirim pengingat yang sudah waktunya; yang terlewat
// saat bot mati dikirim juga, diberi tanda terlambat.
func (b *bot) flushReminders() {
	if !b.wa.IsConnected() {
		return
	}
	b.reminderMu.Lock()
	defer b.reminderMu.Unlock()

	now := time.Now().UnixMilli()
	due, err := b.reminders.DueReminders(now)
	if err != nil {
		logx.Errorf("ambil pengingat: %v", err)
		return
	}
	for _, r := range due {
		jid, err := types.ParseJID(r.JID)
		if err != nil {
			logx.Errorf("JID pengingat tidak valid: %v", err)
			if err := b.reminders.DeleteReminder(r.ID); err != nil {
				logx.Errorf("hapus pengingat: %v", err)
			}
			continue
		}
		text := "⏰ Pengingat"
		if r.FireAt < now-1000 {
			text += " (terlambat)"
		}
		text += ": " + r.Message
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = b.wa.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
		cancel()
		if err != nil {
			logx.Errorf("kirim pengingat: %v", err)
			continue
		}
		if err := b.reminders.DeleteReminder(r.ID); err != nil {
			logx.Errorf("hapus pengingat: %v", err)
		} else {
			logx.Successf("pengingat terkirim chat=%s", chatKind(jid.Server == types.GroupServer, jid))
		}
	}
	b.flushOverdueLoans()
}

func (b *bot) handleMessage(evt *events.Message) {
	defer func() {
		if r := recover(); r != nil {
			logx.Errorf("panic saat memproses pesan: %v", r)
			logx.Errorf("stack: %s", strings.TrimSpace(string(debug.Stack())))
		}
	}()
	if evt.Info.IsFromMe && evt.Message != nil {
		if cmd, _ := guard.ParseCommand(messageText(evt.Message)); cmd != "" {
			logx.Infof("pesan fromMe diabaikan: cmd=.%s", cmd)
		}
	}
	if err := b.processMessage(evt); err != nil {
		cmd, _ := guard.ParseCommand(messageText(evt.Message))
		// Error perintah sudah dicatat handleCommand beserta durasinya.
		if cmd == "" {
			logx.Errorf("proses pesan: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := b.replyText(ctx, evt.Info.Chat, evt, genericError); err != nil {
			logx.Errorf("kirim pesan error: %v", err)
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
		logx.Infof("pesan lama sebelum bot start diabaikan: %s chat=%s %s",
			label, chatKind(isGroup, chat), senderInfo(info))
		return nil
	}
	if b.autoReadEnabled() {
		b.markRead(ctx, info)
	}
	if b.selfModeEnabled() && !b.isOwner(info) {
		if cmd != "" {
			logx.Infof("diabaikan: mode self dan pengirim bukan owner (cmd=.%s chat=%s %s)",
				cmd, chatKind(isGroup, chat), senderInfo(info))
		}
		return nil
	}
	if s, blocked := b.activeSanctionForSender(info); blocked && !b.isOwner(info) {
		logx.Infof("diabaikan: pengirim %s chat=%s %s",
			sanctionLabel(s.Kind), chatKind(isGroup, chat), senderInfo(info))
		return nil
	}

	if cmd != "" {
		if isAICommand(cmd) && b.gameAILocked(chat, info, isGroup) {
			logx.Warnf("perintah .%s diblokir: game masih berjalan chat=%s %s",
				cmd, chatKind(isGroup, chat), senderInfo(info))
			if err := b.replyText(ctx, chat, evt, "Game masih berjalan. AI dinonaktifkan sementara sampai game selesai."); err != nil {
				logx.Errorf("balas kunci game .%s: %v", cmd, err)
				return err
			}
			return nil
		}
		if cmd != "afk" {
			b.clearAFKIfSet(ctx, evt, chat, info)
		}
		logx.Infof("perintah .%s: chat=%s %s owner=%v",
			cmd, chatKind(isGroup, chat), senderInfo(info), b.isOwner(info))
		return b.handleCommand(ctx, evt, chat, isGroup, cmd, args, info)
	}

	if trimmed := strings.TrimSpace(text); trimmed == "" {
		return nil
	} else if handled, err := b.handleStickerChoice(ctx, evt, chat, trimmed, info); handled {
		return err
	}
	b.clearAFKIfSet(ctx, evt, chat, info)
	if isGroup {
		if b.afkMentionNotice(ctx, evt, chat, info) {
			return nil
		}
	}

	key := historyKey(info)
	if b.groupCategoryOn(chat, isGroup, "game") {
		if isGroup {
			chatKey := chat.ToNonAD().String()
			if res := b.games.AnswerGroupLobby(chatKey, walletID(info), playerName(info), text); res.Handled {
				logx.Infof("jawaban game grup diproses chat=%s %s", chatKind(isGroup, chat), senderInfo(info))
				return b.replyGroupLobbyResult(ctx, chat, evt, res)
			}
		}
		reward := b.games.Reward(key)
		staked := b.games.RewardStaked(key)
		reply, handled, done, won := b.games.Answer(key, text)
		if handled {
			logx.Infof("jawaban game diproses chat=%s %s selesai=%v menang=%v", chatKind(isGroup, chat), senderInfo(info), done, won)
			return b.finishGame(ctx, chat, evt, info, reply, done, won, reward, staked)
		}
	}
	if b.groupCategoryOn(chat, isGroup, "media") {
		if handled, err := b.trySendMediaName(ctx, evt, chat, text); handled {
			return err
		}
	}
	if b.gameAILocked(chat, info, isGroup) {
		return nil
	}
	if !b.aiChatAllowed(chat, isGroup) {
		return nil
	}

	botUsers := b.botUserParts()
	ci := contextInfo(msg)
	var names []string
	if b.aiSettings != nil {
		names = b.aiSettings.names()
	} else {
		names = []string{config.DefaultNamaBot}
	}
	clean, calledName, wake := guard.ExtractBotPromptMatch(text, names)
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
	if msg := inputLimitError(evt.Message); msg != "" {
		logx.Warnf("pesan AI ditolak: input melebihi batas chat=%s %s", chatKind(isGroup, chat), senderInfo(info))
		return b.replyText(ctx, chat, evt, msg)
	}
	if !b.allowAIRequest(info, chat, isGroup) {
		logx.Warnf("pesan AI ditolak: rate limit chat=%s %s", chatKind(isGroup, chat), senderInfo(info))
		return b.replyText(ctx, chat, evt, aiLimitText)
	}
	start := time.Now()
	logx.Infof("AI chat: chat=%s %s nama=%q", chatKind(isGroup, chat), senderInfo(info), calledName)
	actx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	mode := b.groupMode(chat, isGroup)
	answer, err := b.ai.AskWithProfileAsToolsMenu(actx, historyKey(info), clean, quotedText(ci), b.aiSettings.profileFor(walletID(info)), calledName, b.aiTools(chat, isGroup, evt, info), b.aiMenuFor(mode))
	if err != nil {
		return err
	}
	logx.Successf("AI chat menjawab (%s) chat=%s %s", time.Since(start).Round(time.Millisecond), chatKind(isGroup, chat), senderInfo(info))
	return b.replyChatAnswer(ctx, chat, evt, answer)
}

func (b *bot) handleCommand(ctx context.Context, evt *events.Message, chat types.JID, isGroup bool, cmd, args string, info types.MessageInfo) error {
	start := time.Now()
	err := b.runCommand(ctx, evt, chat, isGroup, cmd, args, info)
	dur := time.Since(start).Round(time.Millisecond)
	if err != nil {
		logx.Errorf("perintah .%s gagal (%s): %v", cmd, dur, err)
		return err
	}
	logx.Successf("perintah .%s selesai (%s)", cmd, dur)
	return nil
}

func (b *bot) runCommand(ctx context.Context, evt *events.Message, chat types.JID, isGroup bool, cmd, args string, info types.MessageInfo) error {
	if msg := inputLimitError(evt.Message); msg != "" {
		logx.Warnf("perintah .%s ditolak: input melebihi batas chat=%s %s",
			cmd, chatKind(isGroup, chat), senderInfo(info))
		return b.replyText(ctx, chat, evt, msg)
	}
	mode := modeUniversal
	if isGroup {
		mode = b.groupMode(chat, isGroup)
	}
	entry, ok := lookupModeCommand(mode, cmd)
	if !ok {
		// Perintah universal yang dimatikan mode aktif dibalas jelas; perintah
		// yang memang tak dikenal tetap seperti biasa (pribadi ditanya, grup diam).
		if mode != modeUniversal {
			if _, exists := commandLookup[cmd]; exists {
				logx.Warnf("perintah .%s ditolak: tidak ada di mode %s chat=%s %s",
					cmd, mode, chatKind(isGroup, chat), senderInfo(info))
				return b.replyText(ctx, chat, evt, fmt.Sprintf("Perintah .%s tidak tersedia di mode %s. Ketik .menu untuk lihat perintah mode ini.", cmd, mode))
			}
		}
		logx.Warnf("perintah tidak dikenal: .%s chat=%s %s", cmd, chatKind(isGroup, chat), senderInfo(info))
		if !isGroup {
			return b.replyText(ctx, chat, evt, "Perintah tidak dikenal. Ketik .menu untuk lihat daftar perintah.")
		}
		return nil
	}
	return entry.Handler(b, &cmdRequest{
		ctx:     ctx,
		evt:     evt,
		chat:    chat,
		args:    args,
		info:    info,
		isGroup: isGroup,
		cmd:     cmd,
		mode:    mode,
	})
}

func (b *bot) handleHelp(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if strings.TrimSpace(args) == "" {
		return b.replyText(ctx, chat, evt, b.menuTextFor(r.mode))
	}
	if help, ok := commands.HelpText(modeInfos(r.mode), args); ok {
		return b.replyText(ctx, chat, evt, help)
	}
	if normalizeModeName(r.mode) != modeUniversal {
		if _, exists := commands.HelpText(commandInfos(), args); exists {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Perintah %s tidak tersedia di mode %s. Ketik .menu untuk lihat perintah mode ini.", strings.TrimSpace(args), r.mode))
		}
	}
	return b.replyText(ctx, chat, evt, "Perintah tidak dikenal. Ketik .menu untuk lihat daftar perintah.")
}

func (b *bot) handleTanya(r *cmdRequest) error {
	ctx, evt, chat, question, info := r.ctx, r.evt, r.chat, r.args, r.info
	srcs := imageSources(evt.Message)
	if question == "" || len(srcs) == 0 {
		return b.replyText(ctx, chat, evt, "Pakai: kirim gambar dengan caption .tanya <pertanyaan>, atau reply gambar dengan .tanya <pertanyaan>.")
	}
	if len(srcs) > maxImagesPerRequest {
		return b.replyText(ctx, chat, evt, imageCountText())
	}
	src := srcs[0]
	if src.size > maxImageBytes {
		return b.replyText(ctx, chat, evt, imageTooBigText())
	}
	if !b.allowAIRequest(info, chat, r.isGroup) {
		logx.Warnf("tanya ditolak: rate limit chat=%s %s", chatKind(r.isGroup, chat), senderInfo(info))
		return b.replyText(ctx, chat, evt, aiLimitText)
	}
	dctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	buf, err := b.wa.Download(dctx, src.media)
	if err != nil {
		return err
	}
	if len(buf) > maxImageBytes {
		return b.replyText(ctx, chat, evt, imageTooBigText())
	}
	answer, err := b.ai.AskImageWithProfileMenu(dctx, question, buf, src.mime, b.aiSettings.profileFor(walletID(info)), b.aiMenuFor(r.mode))
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, answer)
}

func (b *bot) handleSticker(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if src, ok := imageSource(evt.Message); ok {
		if src.size > maxImageBytes {
			return b.replyText(ctx, chat, evt, imageTooBigText())
		}
		sctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.wa.Download(sctx, src.media)
		if err != nil {
			return err
		}
		if len(buf) > maxImageBytes {
			return b.replyText(ctx, chat, evt, imageTooBigText())
		}
		sticker, err := commands.MakeSticker(buf)
		if err != nil {
			return b.replyText(ctx, chat, evt, "Gambar tidak bisa dijadikan stiker.")
		}
		err = b.sendSticker(sctx, chat, evt, b.stickerExif(sticker), false)
		if err == nil {
			logx.Successf("stiker gambar dikirim chat=%s %s", chatKind(r.isGroup, chat), senderInfo(r.info))
		}
		return err
	}

	vs, ok := videoSource(evt.Message)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kirim gambar/video dengan caption .sticker, atau reply gambar/video dengan .sticker. Video maksimal 10 detik.")
	}
	if vs.seconds > media.MaxVideoStickerSeconds {
		return b.replyText(ctx, chat, evt, "Maksimal 10 detik!")
	}
	if vs.size > media.MaxVideoStickerInput {
		return b.replyText(ctx, chat, evt, "Video terlalu besar (maksimal 16 MB).")
	}
	if wait, ok := b.allowHeavy(walletID(r.info), "sticker_video"); !ok {
		return b.replyText(ctx, chat, evt, cooldownText("sticker_video", wait))
	}
	if err := b.media.Check(); err != nil {
		return errors.New("ffmpeg tidak ditemukan")
	}
	sctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	buf, err := b.wa.Download(sctx, vs.media)
	if err != nil {
		return err
	}

	arg := strings.ToLower(strings.TrimSpace(args))
	wantSound := arg == "suara" || arg == "sound" || arg == "audio" || arg == "bersuara"
	wantPlain := arg == "gif" || arg == "biasa" || arg == "stiker" || arg == "sticker"

	if wantPlain {
		return b.finishVideoSticker(sctx, chat, evt, buf, nil)
	}

	audio, audioErr := b.media.VideoToStickerAudio(sctx, buf)
	if wantSound {
		if audioErr != nil {
			logx.Errorf("ambil suara video stiker: %v", audioErr)
			return b.replyText(ctx, chat, evt, "Suara video tidak bisa diambil: "+stickerAudioErrorText(audioErr))
		}
		return b.finishVideoSticker(sctx, chat, evt, buf, audio)
	}
	if audioErr != nil {
		// Video tanpa suara: langsung jadi stiker biasa.
		return b.finishVideoSticker(sctx, chat, evt, buf, nil)
	}
	b.setStickerPending(evt.Info, buf)
	return b.replyText(sctx, chat, evt, commands.StickerChoicePrompt())
}

func (b *bot) sendSticker(ctx context.Context, chat types.JID, evt *events.Message, sticker []byte, animated bool) error {
	resp, err := b.wa.Upload(ctx, sticker, whatsmeow.MediaImage)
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
	err = b.wa.SendMessage(ctx, chat, &waE2E.Message{StickerMessage: msg})
	return err
}

func (b *bot) handleIngatkan(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	fireAt, message, err := commands.ParseReminder(args, time.Now())
	if err != nil {
		return b.replyText(ctx, chat, evt, commands.ReminderUsage)
	}
	if err := b.reminders.AddReminder(chat.ToNonAD().String(), fireAt.UnixMilli(), message); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Siap, pengingat \"%s\" diatur untuk %s WIB.", message, commands.FormatWIB(fireAt)))
}

func (b *bot) replyText(ctx context.Context, chat types.JID, evt *events.Message, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := b.wa.SendMessage(ctx, chat, &waE2E.Message{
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
	for _, j := range []types.JID{b.wa.OwnJID(), b.wa.OwnLID()} {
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
	size  uint64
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

func findImages(m *waE2E.Message) []imageSrc {
	m = unwrap(m)
	if m == nil {
		return nil
	}
	if img := m.GetImageMessage(); img != nil {
		mime := img.GetMimetype()
		if mime == "" {
			mime = "image/jpeg"
		}
		return []imageSrc{{media: img, mime: mime, size: img.GetFileLength()}}
	}
	if st := m.GetStickerMessage(); st != nil {
		return []imageSrc{{media: st, mime: "image/webp", size: st.GetFileLength()}}
	}
	return nil
}

func findImage(m *waE2E.Message) (imageSrc, bool) {
	imgs := findImages(m)
	if len(imgs) == 0 {
		return imageSrc{}, false
	}
	return imgs[0], true
}

// imageSources mengumpulkan gambar dari pesan ini dan pesan yang di-reply
// supaya handler bisa menolak kalau jumlahnya melebihi batas.
func imageSources(m *waE2E.Message) []imageSrc {
	out := findImages(m)
	if ci := contextInfo(m); ci != nil {
		out = append(out, findImages(ci.GetQuotedMessage())...)
	}
	return out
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

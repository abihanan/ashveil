package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/logx"
)

// parseGameStartArgs membaca argumen mulai game gaya judi: [taruhan] [level],
// misalnya ".tebakangka 50 sulit"; tanpa angka berarti hadiah flat per level.
func parseGameStartArgs(args string) (int64, commands.Difficulty) {
	stake := int64(0)
	diff := commands.DifficultySedang
	for _, f := range strings.Fields(args) {
		if n, err := strconv.ParseInt(f, 10, 64); err == nil && n > 0 {
			stake = n
			continue
		}
		diff = commands.ParseDifficulty(f)
	}
	return stake, diff
}

// debitGameBet mem-parsing argumen mulai game dan langsung memotong taruhan
// dari saldo kalau ada. proceed=false berarti balasan sudah dikirim.
func (b *bot) debitGameBet(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) (int64, commands.Difficulty, bool, error) {
	stake, diff := parseGameStartArgs(args)
	if stake > commands.MaxGameBet {
		return 0, diff, false, b.replyText(ctx, chat, evt, fmt.Sprintf("Taruhan maksimal %d koin.", commands.MaxGameBet))
	}
	if stake > 0 {
		maxPayout := stake * diff.PayoutMultiplier()
		if err := b.wallet.StakeToPool(walletID(info), stake, maxPayout, "game"); err != nil {
			switch {
			case errors.Is(err, db.ErrInsufficient):
				return 0, diff, false, b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo koin tidak cukup untuk taruhan %d.", stake))
			case errors.Is(err, db.ErrPoolInsufficient):
				return 0, diff, false, b.replyText(ctx, chat, evt, "Kas bot belum cukup untuk menanggung hadiah maksimum taruhan ini. Coba taruhan lebih kecil.")
			case errors.Is(err, db.ErrInvalidAmount):
				return 0, diff, false, b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
			default:
				return 0, diff, false, err
			}
		}
	}
	return stake, diff, true, nil
}

// gameKey memeriksa apakah fitur game aktif di chat ini (di grup bisa
// dimatikan admin lewat .groupsettings game off).
func (b *bot) gameKey(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo, isGroup bool) (string, bool, error) {
	if !b.groupCategoryOn(chat, isGroup, "game") {
		return "", false, b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	return historyKey(info), true, nil
}

// stripGroupFlag memisahkan kata kunci multiplayer ("lobi", "lobby", "meja",
// "grup", "group", "multi", "mp") dari argumen perintah. Secara default,
// semua game dan judi berjalan solo kecuali diminta atau ada lobi/meja aktif.
func stripGroupFlag(args string) (string, bool) {
	fields := strings.Fields(args)
	if len(fields) == 0 {
		return "", false
	}
	kept := make([]string, 0, len(fields))
	multi := false
	for _, f := range fields {
		switch strings.ToLower(f) {
		case "lobi", "lobby", "meja", "grup", "group", "multi", "mp", "bareng":
			multi = true
			continue
		}
		kept = append(kept, f)
	}
	if !multi {
		return args, false
	}
	return strings.Join(kept, " "), true
}

func isLobbySubcommand(args string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(args)))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "join", "gabung", "start", "mulai", "keluar", "leave", "out", "status":
		return true
	}
	return false
}

func (b *bot) handleSuit(r *cmdRequest) error {
	cleanArgs, multi := stripGroupFlag(r.args)
	if r.isGroup {
		chatKey := r.chat.ToNonAD().String()
		_, hasRoom := b.games.SuitGroupStatus(chatKey)
		if multi || hasRoom || isLobbySubcommand(cleanArgs) {
			rc := *r
			rc.args = cleanArgs
			return b.handleSuitGroup(&rc)
		}
	}
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, cleanArgs, r.info, r.isGroup
	if _, ok, err := b.gameKey(ctx, evt, chat, info, isGroup); !ok {
		return err
	}
	botChoice, result, valid := b.games.Suit(args)
	if !valid {
		return b.replyText(ctx, chat, evt, "Pakai: .suit batu / gunting / kertas")
	}
	reply := fmt.Sprintf("Kamu: %s\nBot: %s\nHasil: %s", strings.ToLower(strings.TrimSpace(args)), botChoice, result)
	switch result {
	case "menang":
		return b.finishGame(ctx, chat, evt, info, reply, true, true, commands.GameReward, false)
	case "kalah":
		return b.finishGame(ctx, chat, evt, info, reply, true, false, commands.GameReward, false)
	}
	return b.replyText(ctx, chat, evt, reply)
}

type gameStartSpec struct {
	// activeMsg dikirim saat pemain punya game berjalan tapi argumen kosong.
	activeMsg string
	// parse mengubah argumen teks jadi jawaban; ok=false berarti argumen tidak valid.
	parse func(args string) (string, bool)
}

var gameStartSpecs = map[string]gameStartSpec{
	"tebak":          {activeMsg: "Masih ada game tebak kata berjalan. Kirim jawabanmu atau selesaikan dulu."},
	"kuismath":       {activeMsg: "Masih ada soal berjalan. Kirim jawabanmu (angka bulat/desimal) atau selesaikan dulu.", parse: parseMathArg},
	"tebakangka":     {activeMsg: "Masih ada game tebak angka berjalan. Kirim tebakanmu.", parse: parseIntegerArg},
	"katla":          {activeMsg: "Masih ada game katla berjalan. Kirim tebakan 5 huruf."},
	"hangman":        {activeMsg: "Masih ada game hangman berjalan. Kirim satu huruf atau tebak kata."},
	"family100":      {activeMsg: "Masih ada game family100 berjalan. Kirim jawabanmu."},
	"kuis":           {activeMsg: "Masih ada kuis berjalan. Jawab dengan huruf A-D."},
	"caklontong":     {activeMsg: "Masih ada game caklontong berjalan. Kirim jawabanmu."},
	"tebakemoji":     {activeMsg: "Masih ada game tebak emoji berjalan. Kirim jawabanmu."},
	"tebakbendera":   {activeMsg: "Masih ada game tebak bendera berjalan. Kirim nama negaranya."},
	"tictactoe":      {activeMsg: "Masih ada game tic-tac-toe berjalan. Kirim posisi 1-9.", parse: parseIntegerArg},
	"tebakgambar":    {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"tebakkabupaten": {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"tebakkata":      {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"tebakkalimat":   {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"tebaklagu":      {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"tebaktebakan":   {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"tekateki":       {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"asahotak":       {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"siapakahaku":    {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"susunkata":      {activeMsg: "Masih ada game berjalan. Kirim jawabanmu."},
	"kuiskimia":      {activeMsg: "Masih ada kuis kimia berjalan. Kirim jawabanmu."},
	"kuiscoding":     {activeMsg: "Masih ada kuis coding berjalan. Jawab dengan huruf A-D."},
}

// lobbyEligibleGames adalah game yang di grup dimainkan lewat lobi bersama;
// di chat pribadi tetap solo.
var lobbyEligibleGames = map[string]bool{
	"tebak": true, "kuismath": true, "kuiskimia": true, "kuiscoding": true, "tebakangka": true,
	"katla": true, "hangman": true, "family100": true, "kuis": true,
	"caklontong": true, "tebakemoji": true, "tebakbendera": true,
	"tebakgambar": true, "tebakkata": true, "tebakkalimat": true,
	"tebaklagu": true, "tebaktebakan": true, "tekateki": true,
	"asahotak": true, "siapakahaku": true, "susunkata": true,
	"tebakkabupaten": true,
}

func parseIntegerArg(args string) (string, bool) {
	if _, err := strconv.Atoi(args); err != nil {
		return "", false
	}
	return args, true
}

func parseMathArg(args string) (string, bool) {
	trimmed := strings.TrimSpace(args)
	if _, ok := commands.ParseMathAnswer(trimmed); !ok {
		return "", false
	}
	return trimmed, true
}

// handleGame menjalankan satu permintaan perintah untuk game teks/bergambar:
// kalau ada game berjalan, argumen dianggap jawaban; kalau tidak, game dimulai.
func (b *bot) handleGame(r *cmdRequest, gameKey string) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	spec, registered := gameStartSpecs[gameKey]
	if !registered {
		return b.replyText(ctx, chat, evt, "Game tidak dikenal.")
	}
	cleanArgs, multi := stripGroupFlag(args)
	if isGroup && lobbyEligibleGames[gameKey] && !b.games.Active(key) {
		chatKey := chat.ToNonAD().String()
		_, lobbyGame, hasLobby := b.games.GroupLobbyPhase(chatKey)
		if multi || (hasLobby && lobbyGame == gameKey) || isLobbySubcommand(cleanArgs) {
			rc := *r
			rc.args = cleanArgs
			return b.handleGroupLobby(&rc, gameKey)
		}
	}
	args = strings.TrimSpace(cleanArgs)
	if b.games.Active(key) {
		if commands.IsSurrenderText(args) {
			reward := b.games.Reward(key)
			staked := b.games.RewardStaked(key)
			reply, ok := b.games.Surrender(key)
			if !ok {
				return b.replyText(ctx, chat, evt, "Belum ada game berjalan. Mulai dengan perintah gamenya.")
			}
			return b.finishGame(ctx, chat, evt, info, reply, true, false, reward, staked)
		}
		if args == "" {
			return b.replyText(ctx, chat, evt, spec.activeMsg)
		}
		if spec.parse != nil {
			parsed, valid := spec.parse(args)
			if !valid {
				switch gameKey {
				case "kuismath":
					return b.replyText(ctx, chat, evt, "Jawaban harus berupa angka (bulat atau desimal).")
				case "tebakangka":
					return b.replyText(ctx, chat, evt, "Tebakan harus berupa angka.")
				case "tictactoe":
					return b.replyText(ctx, chat, evt, "Posisi harus angka 1-9.")
				}
				return b.replyText(ctx, chat, evt, "Jawaban tidak valid.")
			}
			args = parsed
		}
		reward := b.games.Reward(key)
		staked := b.games.RewardStaked(key)
		reply, done, won := b.games.AnswerCommand(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward, staked)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	prompt := b.games.Start(key, gameKey, diff, stake)
	if prompt.ImageURL == "" {
		return b.replyText(ctx, chat, evt, prompt.Text)
	}
	ictx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	data, mime, derr := downloadGameImage(ictx, prompt.ImageURL)
	if derr != nil {
		logx.Errorf("unduh gambar soal: %v", derr)
		return b.replyText(ctx, chat, evt, prompt.Caption+"\n"+prompt.ImageURL)
	}
	return b.sendImage(ctx, chat, evt, data, mime, prompt.Caption, false)
}

// handleSurrender menangani .nyerah: mengakhiri game solo yang sedang
// dimainkan pengirim sebagai kalah.
func (b *bot) handleSurrender(r *cmdRequest) error {
	ctx, evt, chat, info, isGroup := r.ctx, r.evt, r.chat, r.info, r.isGroup
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	reward := b.games.Reward(key)
	staked := b.games.RewardStaked(key)
	reply, found := b.games.Surrender(key)
	if !found {
		return b.replyText(ctx, chat, evt, "Kamu tidak sedang bermain game solo. Mulai dulu dengan perintah gamenya, misalnya .tebakangka. Untuk duel tic-tac-toe ketik .ttt nyerah.")
	}
	return b.finishGame(ctx, chat, evt, info, reply, true, false, reward, staked)
}

func roleLabel(role string) string {
	if role == "werewolf" {
		return "Werewolf 🐺"
	}
	return "Warga 🧑‍🌾"
}

func roleHelp(role string) string {
	if role == "werewolf" {
		return "Malam hari, pilih korban lewat chat pribadi bot: .ww kill <nomor>. Siang hari, ikut vote di grup."
	}
	return "Siang hari, vote werewolf di grup: .ww vote <nomor>. Tidak ada aksi di malam hari."
}

func (b *bot) rewardWerewolf(out commands.WWOutcome) {
	if !out.Finished {
		return
	}
	for _, id := range out.Winners {
		if _, _, ok := b.addFreeGameCoins(id, commands.GameReward); !ok {
			logx.Errorf("hadiah werewolf gagal dicatat")
		}
		b.recordGameStat(id, true)
	}
	for _, id := range out.Losers {
		b.recordGameStat(id, false)
	}
}

func (b *bot) replyWerewolfOutcome(ctx context.Context, evt *events.Message, chat types.JID, out commands.WWOutcome) error {
	text := out.Text
	if out.OK && out.Finished && len(out.Winners) > 0 {
		b.rewardWerewolf(out)
		text += fmt.Sprintf("\n🪙 Masing-masing pemenang +%d koin (maks. %d koin/hari).", commands.GameReward, b.ecoConfig().GameCap)
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleWerewolf(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	args = strings.TrimSpace(args)
	fields := strings.Fields(args)
	sub, rest := "", ""
	if len(fields) > 0 {
		sub = strings.ToLower(fields[0])
		rest = strings.TrimSpace(strings.TrimPrefix(args, fields[0]))
	}
	id := walletID(info)

	if !isGroup {
		switch sub {
		case "kill":
			n, err := strconv.Atoi(strings.TrimSpace(rest))
			if err != nil {
				return b.replyText(ctx, chat, evt, "Pakai: .ww kill <nomor>")
			}
			out, gameChat, found := b.ww.KillAny(id, n)
			if !found {
				return b.replyText(ctx, chat, evt, out.Text)
			}
			gj, err := types.ParseJID(gameChat)
			if err != nil {
				return b.replyText(ctx, chat, evt, out.Text)
			}
			text := out.Text
			if out.OK && out.Finished && len(out.Winners) > 0 {
				b.rewardWerewolf(out)
				text += fmt.Sprintf("\n🪙 Masing-masing pemenang +%d koin (maks. %d koin/hari).", commands.GameReward, b.ecoConfig().GameCap)
			}
			if err := b.sendText(ctx, gj, text); err != nil {
				return err
			}
			return b.replyText(ctx, chat, evt, "Aksi terkirim ke grup.")
		default:
			return b.replyText(ctx, chat, evt, "Perintah werewolf di chat pribadi hanya .ww kill <nomor> saat fase malam. Perintah lain di grup.")
		}
	}

	if !b.groupCategoryOn(chat, isGroup, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	chatKey := chat.ToNonAD().String()
	name := strings.TrimSpace(info.PushName)
	if name == "" {
		name = "Pemain"
	}
	jid := info.Sender.ToNonAD().String()

	switch sub {
	case "", "join", "gabung":
		text, _ := b.ww.JoinOrCreate(chatKey, id, jid, name)
		return b.replyText(ctx, chat, evt, text)
	case "start", "mulai":
		roles, text, ok := b.ww.Start(chatKey, id)
		if !ok {
			return b.replyText(ctx, chat, evt, text)
		}
		var failed []string
		for _, r := range roles {
			pj, err := types.ParseJID(r.JID)
			if err != nil {
				failed = append(failed, r.Name)
				continue
			}
			dm := "🐺 Peranmu: " + roleLabel(r.Role) + "\n" + roleHelp(r.Role)
			if err := b.sendText(ctx, pj, dm); err != nil {
				logx.Errorf("kirim peran werewolf: %v", err)
				failed = append(failed, r.Name)
			}
		}
		if len(failed) > 0 {
			text += "\n⚠️ Gagal kirim peran lewat chat pribadi ke: " + strings.Join(failed, ", ") + ". Buka chat pribadi bot dulu ya."
		}
		return b.replyText(ctx, chat, evt, text)
	case "kill":
		n, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil {
			return b.replyText(ctx, chat, evt, "Pakai: .ww kill <nomor>")
		}
		return b.replyWerewolfOutcome(ctx, evt, chat, b.ww.Kill(chatKey, id, n))
	case "vote":
		n, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil {
			return b.replyText(ctx, chat, evt, "Pakai: .ww vote <nomor>")
		}
		return b.replyWerewolfOutcome(ctx, evt, chat, b.ww.Vote(chatKey, id, n))
	case "cancel", "stop", "batal":
		text, _ := b.ww.Cancel(chatKey, id)
		return b.replyText(ctx, chat, evt, text)
	case "status", "info":
		text, _ := b.ww.Status(chatKey)
		return b.replyText(ctx, chat, evt, text)
	default:
		return b.replyText(ctx, chat, evt, "Werewolf: .ww join, .ww start (host), .ww status, .ww cancel (host).\nMalam (werewolf): .ww kill <nomor> lewat chat pribadi bot.\nSiang (semua hidup): .ww vote <nomor> di grup.")
	}
}

const maxGameImageBytes = 5 << 20

func downloadGameImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("http %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxGameImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 || len(data) > maxGameImageBytes {
		return nil, "", fmt.Errorf("ukuran gambar tidak valid")
	}
	mime := http.DetectContentType(data)
	if mime == "" || !strings.HasPrefix(mime, "image/") {
		return nil, "", fmt.Errorf("bukan gambar")
	}
	return data, mime, nil
}

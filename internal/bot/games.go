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
)

// parseGameStartArgs membaca argumen mulai game gaya judi:
// [taruhan] [level], misalnya ".tebakangka 50 sulit". Tanpa angka berarti
// tanpa taruhan (hadiah flat per level seperti sebelumnya).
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
		if err := b.db.DebitCoins(walletID(info), stake); err != nil {
			switch {
			case errors.Is(err, db.ErrInsufficient):
				return 0, diff, false, b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo koin tidak cukup untuk taruhan %d.", stake))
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

func (b *bot) handleSuit(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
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
		return b.finishGame(ctx, chat, evt, info, reply, true, true, commands.GameReward)
	case "kalah":
		return b.finishGame(ctx, chat, evt, info, reply, true, false, commands.GameReward)
	}
	return b.replyText(ctx, chat, evt, reply)
}

func (b *bot) handleTebak(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if args != "" && b.games.Active(key) {
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerTebak(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	if b.games.Active(key) {
		return b.replyText(ctx, chat, evt, "Masih ada game tebak kata berjalan. Kirim jawabanmu atau selesaikan dulu.")
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartTebakDiff(key, diff, stake))
}

func (b *bot) handleKuismath(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada soal berjalan. Kirim jawabanmu (angka) atau selesaikan dulu.")
		}
		n, perr := strconv.Atoi(args)
		if perr != nil {
			return b.replyText(ctx, chat, evt, "Jawaban harus berupa angka.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerKuismath(key, n)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartKuismathDiff(key, diff, stake))
}

func (b *bot) handleTebakAngka(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game tebak angka berjalan. Kirim tebakanmu.")
		}
		n, perr := strconv.Atoi(args)
		if perr != nil {
			return b.replyText(ctx, chat, evt, "Tebakan harus berupa angka.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.GuessTebakAngka(key, n)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartTebakAngkaDiff(key, diff, stake))
}

func (b *bot) handleKatla(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game katla berjalan. Kirim tebakan 5 huruf.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.GuessKatla(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartKatlaDiff(key, diff, stake))
}

func (b *bot) handleHangman(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game hangman berjalan. Kirim satu huruf atau tebak kata.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.GuessHangman(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartHangmanDiff(key, diff, stake))
}

func (b *bot) handleFamily100(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game family100 berjalan. Kirim jawabanmu.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.GuessFamily100(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartFamily100Diff(key, diff, stake))
}

func (b *bot) handleKuis(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada kuis berjalan. Jawab dengan huruf A-D.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerKuis(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartKuisDiff(key, diff, stake))
}

func (b *bot) handleCaklontong(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game caklontong berjalan. Kirim jawabanmu.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerCaklontong(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartCaklontongDiff(key, diff, stake))
}

func (b *bot) handleTebakEmoji(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game tebak emoji berjalan. Kirim jawabanmu.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerTebakEmoji(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartTebakEmojiDiff(key, diff, stake))
}

func (b *bot) handleTebakBendera(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game tebak bendera berjalan. Kirim nama negaranya.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerTebakBendera(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartTebakBenderaDiff(key, diff, stake))
}

func (b *bot) handleTTT(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game tic-tac-toe berjalan. Kirim posisi 1-9.")
		}
		n, perr := strconv.Atoi(args)
		if perr != nil {
			return b.replyText(ctx, chat, evt, "Posisi harus angka 1-9.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.MoveTicTacToe(key, n)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, b.games.StartTicTacToeDiff(key, diff, stake))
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
		if err := b.db.AddCoins(id, commands.GameReward); err != nil {
			fmt.Println("[error] hadiah werewolf:", err)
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
		text += fmt.Sprintf("\n🪙 Masing-masing pemenang +%d koin.", commands.GameReward)
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleWerewolf(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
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
				text += fmt.Sprintf("\n🪙 Masing-masing pemenang +%d koin.", commands.GameReward)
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
				fmt.Println("[error] kirim peran werewolf:", err)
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

// handleBankGame menangani game bank soal teks generik (tebakkalimat, lagu, dst).
func (b *bot) handleBankGame(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool, start func(string, commands.Difficulty, int64) string) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game berjalan. Kirim jawabanmu.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerBankGame(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	return b.replyText(ctx, chat, evt, start(key, diff, stake))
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

// handleBankImageGame menangani game bank soal bergambar (tebakgambar, kabupaten).
func (b *bot) handleBankImageGame(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool, start func(string, commands.Difficulty, int64) (string, string, bool)) error {
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	if b.games.Active(key) {
		if args == "" {
			return b.replyText(ctx, chat, evt, "Masih ada game berjalan. Kirim jawabanmu.")
		}
		reward := b.games.Reward(key)
		reply, done, won := b.games.AnswerBankGame(key, args)
		return b.finishGame(ctx, chat, evt, info, reply, done, won, reward)
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, args, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	imageURL, caption, started := start(key, diff, stake)
	if !started {
		return b.replyText(ctx, chat, evt, caption)
	}
	ictx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	data, mime, derr := downloadGameImage(ictx, imageURL)
	if derr != nil {
		fmt.Println("[error] unduh gambar soal:", derr)
		return b.replyText(ctx, chat, evt, caption+"\n"+imageURL)
	}
	return b.sendImage(ctx, chat, evt, data, mime, caption, false)
}

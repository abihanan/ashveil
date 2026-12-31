package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
)

func parseKuisGroupLevel(s string) (commands.Difficulty, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mudah", "gampang", "easy", "ringan", "noob", "pemula", "1":
		return commands.DifficultyMudah, true
	case "sedang", "normal", "2":
		return commands.DifficultySedang, true
	case "sulit", "hard", "expert", "susah", "dewa", "3":
		return commands.DifficultySulit, true
	}
	return "", false
}

func (b *bot) replyGroupKuisResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.GroupKuisResult) error {
	if res.OK && res.WinnerID != "" && res.Reward > 0 {
		if err := b.wallet.AddCoins(res.WinnerID, res.Reward); err != nil {
			fmt.Println("[error] tambah koin kuis grup:", err)
		} else {
			if coins, err := b.wallet.Wallet(res.WinnerID); err == nil {
				res.Text += fmt.Sprintf("\n🪙 +%d koin (saldo: %d)", res.Reward, coins)
			} else {
				res.Text += fmt.Sprintf("\n🪙 +%d koin", res.Reward)
			}
		}
		b.recordGameStat(res.WinnerID, true)
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handleKuis(r *cmdRequest) error {
	if !r.isGroup {
		return b.handleGame(r, "kuis")
	}
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	name := playerName(info)
	trimmed := strings.TrimSpace(args)
	fields := strings.Fields(strings.ToLower(trimmed))
	sub := ""
	if len(fields) > 0 {
		sub = fields[0]
	}
	const usage = "Pakai: .kuis [mudah|sedang|sulit] untuk buka kuis grup, .kuis join untuk ikut, .kuis start untuk mulai (host), .kuis batal untuk batal."

	phase, exists := b.games.KuisGroupPhase(chatKey)
	if exists && phase == "playing" {
		switch sub {
		case "status":
			status, _ := b.games.KuisGroupStatus(chatKey)
			return b.replyText(ctx, chat, evt, status)
		case "batal", "cancel":
			return b.replyGroupKuisResult(ctx, chat, evt, b.games.CancelKuisGroup(chatKey, myID))
		case "join", "gabung", "start", "mulai", "keluar", "leave", "out":
			return b.replyText(ctx, chat, evt, "Kuis sedang berjalan. Jawab soalnya atau host ketik .kuis batal.")
		}
		if trimmed == "" {
			status, _ := b.games.KuisGroupStatus(chatKey)
			return b.replyText(ctx, chat, evt, status)
		}
		res := b.games.AnswerKuisGroup(chatKey, myID, name, trimmed)
		if !res.Handled {
			if res.Text != "" {
				return b.replyText(ctx, chat, evt, res.Text)
			}
			return b.replyText(ctx, chat, evt, "Jawab dengan huruf A-D atau teks pilihan. Ketik .kuis untuk lihat soal.")
		}
		return b.replyGroupKuisResult(ctx, chat, evt, res)
	}

	if exists {
		switch sub {
		case "", "status":
			status, _ := b.games.KuisGroupStatus(chatKey)
			return b.replyText(ctx, chat, evt, status)
		case "join", "gabung":
			return b.replyGroupKuisResult(ctx, chat, evt, b.games.JoinKuisGroup(chatKey, myID, name))
		case "start", "mulai":
			return b.replyGroupKuisResult(ctx, chat, evt, b.games.StartKuisGroup(chatKey, myID))
		case "batal", "cancel":
			return b.replyGroupKuisResult(ctx, chat, evt, b.games.CancelKuisGroup(chatKey, myID))
		case "keluar", "leave", "out":
			return b.replyGroupKuisResult(ctx, chat, evt, b.games.LeaveKuisGroup(chatKey, myID))
		}
		return b.replyText(ctx, chat, evt, "Lobi kuis sedang menunggu. Ketik .kuis join, .kuis start (host), atau .kuis batal.")
	}

	switch sub {
	case "", "status":
		return b.replyText(ctx, chat, evt, usage)
	case "join", "gabung":
		return b.replyGroupKuisResult(ctx, chat, evt, b.games.JoinKuisGroup(chatKey, myID, name))
	case "start", "mulai":
		return b.replyGroupKuisResult(ctx, chat, evt, b.games.StartKuisGroup(chatKey, myID))
	case "batal", "cancel", "keluar", "leave", "out":
		return b.replyGroupKuisResult(ctx, chat, evt, b.games.CancelKuisGroup(chatKey, myID))
	}
	diff, ok := parseKuisGroupLevel(trimmed)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	return b.replyGroupKuisResult(ctx, chat, evt, b.games.CreateKuisGroup(chatKey, myID, name, diff))
}

func (b *bot) replyTttDuelResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.TttDuelResult) error {
	if res.OK {
		if len(res.Credits) > 0 {
			b.applyCredits(res.Credits)
		}
		if !res.Draw && res.WinnerID != "" && res.LoserID != "" {
			if res.Stake > 0 {
				b.recordBetStat(res.WinnerID, true)
				b.recordBetStat(res.LoserID, false)
			} else {
				b.recordGameStat(res.WinnerID, true)
				b.recordGameStat(res.LoserID, false)
			}
		}
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handleTttAccept(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	bet, targetID, ok := b.games.TttDuelChallengeInfo(chatKey)
	if !ok {
		return b.replyTttDuelResult(ctx, chat, evt, b.games.AcceptTttDuel(chatKey, myID, playerName(info)))
	}
	if targetID != myID {
		return b.replyText(ctx, chat, evt, "Tantangan ini bukan untukmu.")
	}
	if bet > 0 {
		if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
			return derr
		}
	}
	res := b.games.AcceptTttDuel(chatKey, myID, playerName(info))
	if !res.OK && bet > 0 {
		if cerr := b.wallet.AddCoins(myID, bet); cerr != nil {
			fmt.Println("[error] refund taruhan:", cerr)
		}
	}
	return b.replyTttDuelResult(ctx, chat, evt, res)
}

func (b *bot) handleTicTacToe(r *cmdRequest) error {
	if !r.isGroup {
		return b.handleGame(r, "tictactoe")
	}
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	name := playerName(info)
	raw := strings.Fields(args)
	fields := make([]string, 0, len(raw))
	for _, f := range raw {
		if strings.HasPrefix(f, "@") {
			continue
		}
		fields = append(fields, f)
	}
	sub := ""
	if len(fields) > 0 {
		sub = strings.ToLower(fields[0])
	}
	switch sub {
	case "terima", "accept":
		return b.handleTttAccept(r)
	case "tolak", "reject", "batal", "cancel":
		return b.replyTttDuelResult(ctx, chat, evt, b.games.RejectTttDuel(chatKey, myID))
	}

	if status, ok := b.games.TttDuelStatus(chatKey); ok {
		if len(fields) == 0 {
			return b.replyText(ctx, chat, evt, status)
		}
		pos, err := strconv.Atoi(fields[0])
		if err != nil || len(fields) != 1 {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyTttDuelResult(ctx, chat, evt, b.games.MoveTttDuel(chatKey, myID, pos))
	}

	if targetRaw := pvpTarget(evt); targetRaw != "" {
		var bet int64
		if len(fields) > 0 {
			if len(fields) != 1 {
				return b.replyText(ctx, chat, evt, "Pakai: .tictactoe @lawan [taruhan]")
			}
			n, ok := commands.ParseBetAmount(fields[0])
			if !ok {
				return b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
			}
			bet = n
		}
		targetID := b.resolveTargetWallet(ctx, chat, true, targetRaw)
		if targetID == myID {
			return b.replyText(ctx, chat, evt, "Tidak bisa menantang diri sendiri.")
		}
		if bet > 0 {
			if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
				return derr
			}
		}
		res := b.games.CreateTttDuel(chatKey, myID, name, targetID, targetID, bet)
		if !res.OK && bet > 0 {
			if cerr := b.wallet.AddCoins(myID, bet); cerr != nil {
				fmt.Println("[error] refund taruhan:", cerr)
			}
		}
		return b.replyTttDuelResult(ctx, chat, evt, res)
	}
	return b.handleGame(r, "tictactoe")
}

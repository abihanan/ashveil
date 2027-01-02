package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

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

func (b *bot) replyGroupLobbyResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.GroupLobbyResult) error {
	if len(res.Refunds) > 0 {
		b.applyCredits(res.Refunds)
	}
	if res.OK && res.WinnerID != "" {
		switch {
		case res.Pot > 0:
			if coins, net, ok := b.creditPoolPayout(res.WinnerID, res.Pot, "game"); ok {
				taxNote := ""
				if tax := res.Pot - net; tax > 0 {
					taxNote = fmt.Sprintf(" (termasuk pajak %d koin ke kas bot)", tax)
				}
				res.Text += fmt.Sprintf("\n🪙 Pemenang +%d koin%s (saldo: %d)", net, taxNote, coins)
			}
			b.recordBetStat(res.WinnerID, true)
		case res.Reward > 0:
			granted, coins, ok := b.addFreeGameCoins(res.WinnerID, res.Reward)
			switch {
			case ok && granted > 0:
				res.Text += fmt.Sprintf("\n🪙 +%d koin (saldo: %d)", granted, coins)
			case ok && granted == 0:
				res.Text += fmt.Sprintf("\n🪙 Hadiah game gratis hari ini sudah mencapai batas %d koin.", b.ecoConfig().GameCap)
			}
			b.recordGameStat(res.WinnerID, true)
		}
	}
	if res.HasPrompt && res.Prompt.ImageURL != "" {
		ictx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		data, mime, derr := downloadGameImage(ictx, res.Prompt.ImageURL)
		if derr != nil {
			return b.replyText(ctx, chat, evt, res.Prompt.Caption+"\n"+res.Prompt.ImageURL)
		}
		return b.sendImage(ctx, chat, evt, data, mime, res.Prompt.Caption, false)
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) replyGroupKuisResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.GroupKuisResult) error {
	return b.replyGroupLobbyResult(ctx, chat, evt, res)
}

func validLobbyStartArg(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mudah", "gampang", "easy", "ringan", "noob", "pemula", "sedang", "normal", "sulit", "hard", "expert", "susah", "dewa":
		return true
	}
	_, ok := commands.ParseBetAmount(s)
	return ok
}

func (b *bot) handleGroupLobby(r *cmdRequest, gameKey string) error {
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
	usage := fmt.Sprintf("Pakai: .%s [mudah|sedang|sulit] [taruhan] untuk buka lobi grup, .%s join untuk ikut, .%s start untuk mulai (host), .%s batal untuk batal.", gameKey, gameKey, gameKey, gameKey)

	phase, lobbyGame, exists := b.games.GroupLobbyPhase(chatKey)
	if exists && lobbyGame != gameKey {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Masih ada lobi %s yang berjalan di grup ini. Tunggu selesai atau host ketik .%s batal.", lobbyGame, lobbyGame))
	}
	if exists && phase == "playing" {
		switch sub {
		case "status":
			status, _ := b.games.GroupLobbyStatus(chatKey)
			return b.replyText(ctx, chat, evt, status)
		case "batal", "cancel":
			return b.replyGroupLobbyResult(ctx, chat, evt, b.games.CancelGroupLobby(chatKey, myID))
		case "join", "gabung", "start", "mulai", "keluar", "leave", "out":
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Game sedang berjalan. Jawab soalnya atau host ketik .%s batal.", gameKey))
		}
		if trimmed == "" {
			status, _ := b.games.GroupLobbyStatus(chatKey)
			return b.replyText(ctx, chat, evt, status)
		}
		res := b.games.AnswerGroupLobby(chatKey, myID, name, trimmed)
		if !res.Handled {
			if res.Text != "" {
				return b.replyText(ctx, chat, evt, res.Text)
			}
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Kirim jawabanmu sebagai teks biasa atau .%s <jawaban>.", gameKey))
		}
		return b.replyGroupLobbyResult(ctx, chat, evt, res)
	}

	if exists {
		switch sub {
		case "", "status":
			status, _ := b.games.GroupLobbyStatus(chatKey)
			return b.replyText(ctx, chat, evt, status)
		case "join", "gabung":
			bet, hasBet := b.games.GroupLobbyBet(chatKey)
			if hasBet && bet > 0 {
				if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*2, "game_lobby"); !paid {
					return derr
				}
				res := b.games.JoinGroupLobby(chatKey, myID, name)
				if !res.OK {
					b.refundStake(myID, bet)
				}
				return b.replyGroupLobbyResult(ctx, chat, evt, res)
			}
			return b.replyGroupLobbyResult(ctx, chat, evt, b.games.JoinGroupLobby(chatKey, myID, name))
		case "start", "mulai":
			return b.replyGroupLobbyResult(ctx, chat, evt, b.games.StartGroupLobby(chatKey, myID))
		case "batal", "cancel":
			return b.replyGroupLobbyResult(ctx, chat, evt, b.games.CancelGroupLobby(chatKey, myID))
		case "keluar", "leave", "out":
			return b.replyGroupLobbyResult(ctx, chat, evt, b.games.LeaveGroupLobby(chatKey, myID))
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Lobi sedang menunggu. Ketik .%s join, .%s start (host), atau .%s batal.", gameKey, gameKey, gameKey))
	}

	switch sub {
	case "", "status":
		return b.replyText(ctx, chat, evt, usage)
	case "join", "gabung", "start", "mulai", "batal", "cancel", "keluar", "leave", "out":
		return b.replyText(ctx, chat, evt, usage)
	}
	for _, f := range fields {
		if !validLobbyStartArg(f) {
			return b.replyText(ctx, chat, evt, usage)
		}
	}
	stake, diff, proceed, err := b.debitGameBet(ctx, evt, chat, trimmed, info)
	if err != nil {
		return err
	}
	if !proceed {
		return nil
	}
	res := b.games.CreateGroupLobby(chatKey, gameKey, myID, name, diff, stake)
	if !res.OK && stake > 0 {
		b.refundStake(myID, stake)
	}
	return b.replyGroupLobbyResult(ctx, chat, evt, res)
}

func (b *bot) handleKuis(r *cmdRequest) error {
	if !r.isGroup {
		return b.handleGame(r, "kuis")
	}
	return b.handleGroupLobby(r, "kuis")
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
		if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*2, "ttt"); !paid {
			return derr
		}
	}
	res := b.games.AcceptTttDuel(chatKey, myID, playerName(info))
	if !res.OK && bet > 0 {
		b.refundStake(myID, bet)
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
	case "nyerah", "menyerah", "surrender", "resign":
		return b.replyTttDuelResult(ctx, chat, evt, b.games.ResignTttDuel(chatKey, myID))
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
			if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*2, "ttt"); !paid {
				return derr
			}
		}
		res := b.games.CreateTttDuel(chatKey, myID, name, targetID, targetID, bet)
		if !res.OK && bet > 0 {
			b.refundStake(myID, bet)
		}
		return b.replyTttDuelResult(ctx, chat, evt, res)
	}
	return b.handleGame(r, "tictactoe")
}

func (b *bot) replySuitGroupResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.SuitGroupResult) error {
	if res.OK && len(res.Winners) > 0 {
		var notes []string
		for _, id := range res.Winners {
			granted, _, ok := b.addFreeGameCoins(id, commands.GameReward)
			if ok && granted > 0 {
				notes = append(notes, fmt.Sprintf("+%d koin", granted))
			}
			b.recordGameStat(id, true)
		}
		if len(notes) > 0 {
			res.Text += "\n🪙 Pemenang masing-masing " + notes[0] + " (batas hadiah gratis harian berlaku)."
		}
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handleSuitGroup(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	name := playerName(info)
	fields := strings.Fields(args)
	sub := ""
	if len(fields) > 0 {
		sub = strings.ToLower(fields[0])
	}
	const usage = "Pakai: .suit batu|gunting|kertas untuk ikut suit grup, .suit start untuk mulai (host), .suit batal untuk batal."
	switch sub {
	case "":
		if status, ok := b.games.SuitGroupStatus(chatKey); ok {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyText(ctx, chat, evt, usage)
	case "status":
		if status, ok := b.games.SuitGroupStatus(chatKey); ok {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyText(ctx, chat, evt, usage)
	case "start", "mulai":
		return b.replySuitGroupResult(ctx, chat, evt, b.games.StartSuitGroup(chatKey, myID))
	case "batal", "cancel":
		return b.replySuitGroupResult(ctx, chat, evt, b.games.CancelSuitGroup(chatKey, myID))
	case "keluar", "leave", "out":
		return b.replySuitGroupResult(ctx, chat, evt, b.games.LeaveSuitGroup(chatKey, myID))
	case "join", "gabung":
		if len(fields) != 2 {
			return b.replyText(ctx, chat, evt, usage)
		}
		choice, ok := commands.NormalizeSuit(fields[1])
		if !ok {
			return b.replyText(ctx, chat, evt, usage)
		}
		return b.replySuitGroupResult(ctx, chat, evt, b.games.JoinSuitGroup(chatKey, myID, name, choice))
	}
	choice, ok := commands.NormalizeSuit(sub)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	return b.replySuitGroupResult(ctx, chat, evt, b.games.JoinSuitGroup(chatKey, myID, name, choice))
}

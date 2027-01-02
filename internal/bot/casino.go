package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/logx"
)

func (b *bot) debitBet(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo, bet, maxPayout int64, source string) (bool, error) {
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return false, err
	}
	id := walletID(info)
	if err := b.wallet.StakeToPool(id, bet, maxPayout, source); err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficient):
			coins, _ := b.wallet.Wallet(id)
			return false, b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin", coins))
		case errors.Is(err, db.ErrPoolInsufficient):
			return false, b.replyText(ctx, chat, evt, "Kas bot belum cukup untuk menanggung hadiah maksimum taruhan ini. Coba taruhan lebih kecil.")
		case errors.Is(err, db.ErrInvalidAmount):
			return false, b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
		default:
			return false, err
		}
	}
	return true, nil
}

func (b *bot) refundStake(userID string, amount int64) {
	if amount <= 0 {
		return
	}
	if _, err := b.wallet.CreditFromPool(userID, amount, "refund"); err != nil {
		logx.Errorf("refund taruhan: %v", err)
	}
}

// replyBetResult membayar payout dari kas bot (taruhan sudah masuk kas),
// lalu membalas dengan saldo terbaru; outcome "win"/"loss" untuk statistik.
func (b *bot) replyBetResult(ctx context.Context, chat types.JID, evt *events.Message, info types.MessageInfo, text string, payout int64, outcome string) error {
	switch outcome {
	case "win":
		b.recordBetStat(walletID(info), true)
	case "loss":
		b.recordBetStat(walletID(info), false)
	}
	if payout > 0 {
		if coins, _, ok := b.creditPoolPayout(walletID(info), payout, "judi"); ok {
			text += fmt.Sprintf("\n🪙 Saldo: %d koin", coins)
		}
	} else if coins, err := b.wallet.Wallet(walletID(info)); err == nil {
		text += fmt.Sprintf("\n🪙 Saldo: %d koin", coins)
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) wantsGroupCasino(r *cmdRequest, kind, cleanArgs string, multi bool) bool {
	if !r.isGroup {
		return false
	}
	if multi || isLobbySubcommand(cleanArgs) {
		return true
	}
	existingKind, _, exists := b.games.CasinoTableStatus(r.chat.ToNonAD().String())
	return exists && existingKind == kind
}

func (b *bot) handleSlot(r *cmdRequest) error {
	cleanArgs, multi := stripGroupFlag(r.args)
	if b.wantsGroupCasino(r, "slot", cleanArgs, multi) {
		rc := *r
		rc.args = cleanArgs
		return b.handleCasinoTable(&rc, "slot")
	}
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, cleanArgs, r.info, r.isGroup
	if _, ok, err := b.gameKey(ctx, evt, chat, info, isGroup); !ok {
		return err
	}
	bet, ok := commands.ParseBetAmount(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .slot <taruhan>")
	}
	if paid, err := b.debitBet(ctx, evt, chat, info, bet, bet*10, "slot"); !paid {
		return err
	}
	res := b.games.SpinSlot()
	text := fmt.Sprintf("🎰 %s | %s | %s", res.Reels[0], res.Reels[1], res.Reels[2])
	payout := bet * res.Multiplier
	outcome := "loss"
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Menang +%d koin (x%d)!", payout-bet, res.Multiplier)
	} else {
		text += fmt.Sprintf("\n😢 Zonk! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, outcome)
}

func (b *bot) handleRoulette(r *cmdRequest) error {
	cleanArgs, multi := stripGroupFlag(r.args)
	if b.wantsGroupCasino(r, "roulette", cleanArgs, multi) {
		rc := *r
		rc.args = cleanArgs
		return b.handleCasinoTable(&rc, "roulette")
	}
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, cleanArgs, r.info, r.isGroup
	if _, ok, err := b.gameKey(ctx, evt, chat, info, isGroup); !ok {
		return err
	}
	const usage = "Pakai: .roulette <taruhan> merah|hitam|hijau|<angka 0-36>"
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, usage)
	}
	bet, ok := commands.ParseBetAmount(fields[0])
	if !ok {
		return b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
	}
	choice, ok := commands.ParseRouletteChoice(strings.Join(fields[1:], " "))
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	if paid, err := b.debitBet(ctx, evt, chat, info, bet, bet*36, "roulette"); !paid {
		return err
	}
	spin := b.games.SpinRoulette()
	mult := commands.RouletteMultiplier(choice, spin)
	payout := bet * mult
	text := fmt.Sprintf("🎡 Roulette: %d (%s)", spin, commands.RouletteColor(spin))
	outcome := "loss"
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Menang +%d koin (x%d)!", payout-bet, mult)
	} else {
		text += fmt.Sprintf("\n😢 Kalah! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, outcome)
}

func (b *bot) handleDadu(r *cmdRequest) error {
	cleanArgs, multi := stripGroupFlag(r.args)
	if b.wantsGroupCasino(r, "dadu", cleanArgs, multi) {
		rc := *r
		rc.args = cleanArgs
		return b.handleCasinoTable(&rc, "dadu")
	}
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, cleanArgs, r.info, r.isGroup
	if _, ok, err := b.gameKey(ctx, evt, chat, info, isGroup); !ok {
		return err
	}
	const usage = "Pakai: .dadu <taruhan> <1-6>"
	fields := strings.Fields(args)
	if len(fields) != 2 {
		return b.replyText(ctx, chat, evt, usage)
	}
	bet, ok := commands.ParseBetAmount(fields[0])
	if !ok {
		return b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
	}
	guess, err := strconv.Atoi(fields[1])
	if err != nil || guess < 1 || guess > 6 {
		return b.replyText(ctx, chat, evt, "Tebakan dadu harus angka 1-6.")
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*5, "dadu"); !paid {
		return derr
	}
	roll := b.games.RollDice()
	mult := commands.DiceMultiplier(roll, guess)
	payout := bet * mult
	text := fmt.Sprintf("🎲 Dadu: %d", roll)
	outcome := "loss"
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Benar! Menang +%d koin (x%d)!", payout-bet, mult)
	} else {
		text += fmt.Sprintf("\n😢 Salah! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, outcome)
}

func (b *bot) handleKoin(r *cmdRequest) error {
	cleanArgs, multi := stripGroupFlag(r.args)
	if b.wantsGroupCasino(r, "koin", cleanArgs, multi) {
		rc := *r
		rc.args = cleanArgs
		return b.handleCasinoTable(&rc, "koin")
	}
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, cleanArgs, r.info, r.isGroup
	if _, ok, err := b.gameKey(ctx, evt, chat, info, isGroup); !ok {
		return err
	}
	const usage = "Pakai: .koin <taruhan> angka|gambar"
	fields := strings.Fields(args)
	if len(fields) != 2 {
		return b.replyText(ctx, chat, evt, usage)
	}
	bet, ok := commands.ParseBetAmount(fields[0])
	if !ok {
		return b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
	}
	guess, ok := commands.NormalizeCoinChoice(fields[1])
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*2, "koin"); !paid {
		return derr
	}
	result := b.games.FlipCoin()
	mult := commands.CoinMultiplier(result, guess)
	payout := bet * mult
	text := fmt.Sprintf("🪙 Koin: %s", result)
	outcome := "loss"
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Menang +%d koin (x%d)!", payout-bet, mult)
	} else {
		text += fmt.Sprintf("\n😢 Kalah! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, outcome)
}

func (b *bot) applyCredits(credits []commands.CoinCredit) {
	for _, c := range credits {
		if c.Amount > 0 {
			if _, err := b.wallet.CreditFromPool(c.ID, c.Amount, "hadiah"); err != nil {
				logx.Errorf("kredit koin: %v", err)
			}
		}
	}
}

func playerName(info types.MessageInfo) string {
	name := strings.TrimSpace(info.PushName)
	if name == "" {
		return "Pemain"
	}
	return name
}

func (b *bot) replyTableResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.BlackjackTableResult) error {
	if res.OK && len(res.Credits) > 0 {
		b.applyCredits(res.Credits)
	}
	if res.OK {
		b.recordOutcomes(res.Outcomes)
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handleGroupBlackjack(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	name := playerName(info)
	const usage = "Pakai: .bj <taruhan> untuk buka meja, .bj join untuk ikut, .bj start untuk mulai (host)."
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(args)))
	sub := ""
	if len(fields) > 0 {
		sub = fields[0]
	}
	switch sub {
	case "":
		if status, ok := b.games.BlackjackTableStatus(chatKey); ok {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyText(ctx, chat, evt, usage)
	case "join", "gabung":
		bet, ok := b.games.BlackjackTableBet(chatKey)
		if !ok {
			return b.replyTableResult(ctx, chat, evt, b.games.JoinBlackjackTable(chatKey, myID, name))
		}
		if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*5/2, "bj_meja"); !paid {
			return derr
		}
		res := b.games.JoinBlackjackTable(chatKey, myID, name)
		if !res.OK {
			b.refundStake(myID, bet)
		}
		return b.replyTableResult(ctx, chat, evt, res)
	case "start", "mulai":
		return b.replyTableResult(ctx, chat, evt, b.games.StartBlackjackTable(chatKey, myID))
	case "hit", "h", "tambah":
		return b.replyTableResult(ctx, chat, evt, b.games.BlackjackTableHit(chatKey, myID))
	case "stand", "s", "stop", "berhenti":
		return b.replyTableResult(ctx, chat, evt, b.games.BlackjackTableStand(chatKey, myID))
	case "batal", "cancel", "fold", "nyerah", "surrender":
		return b.replyTableResult(ctx, chat, evt, b.games.BlackjackTableCancel(chatKey, myID))
	case "keluar", "leave", "out":
		return b.replyTableResult(ctx, chat, evt, b.games.LeaveBlackjackTable(chatKey, myID))
	}
	bet, ok := commands.ParseBetAmount(strings.TrimSpace(args))
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	if _, exists := b.games.BlackjackTableStatus(chatKey); exists {
		return b.replyText(ctx, chat, evt, "Masih ada meja blackjack di grup ini. Ikut dengan .bj join atau tunggu selesai.")
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*5/2, "bj_meja"); !paid {
		return derr
	}
	res := b.games.CreateBlackjackTable(chatKey, myID, name, bet)
	if !res.OK {
		b.refundStake(myID, bet)
	}
	return b.replyTableResult(ctx, chat, evt, res)
}

func (b *bot) handleBlackjack(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	cleanArgs, multi := stripGroupFlag(args)
	if isGroup && !b.games.Active(key) {
		_, hasTable := b.games.BlackjackTableStatus(chat.ToNonAD().String())
		if multi || hasTable || isLobbySubcommand(cleanArgs) {
			return b.handleGroupBlackjack(&cmdRequest{ctx: ctx, evt: evt, chat: chat, args: cleanArgs, info: info, isGroup: isGroup})
		}
	}
	args = strings.TrimSpace(cleanArgs)
	switch strings.ToLower(args) {
	case "hit", "h", "tambah":
		res, found := b.games.BlackjackHit(key)
		if !found {
			return b.replyText(ctx, chat, evt, res.Text)
		}
		return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.Outcome)
	case "stand", "s", "stop", "berhenti":
		res, found := b.games.BlackjackStand(key)
		if !found {
			return b.replyText(ctx, chat, evt, res.Text)
		}
		return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.Outcome)
	case "batal", "cancel", "fold", "nyerah", "surrender":
		res, found := b.games.BlackjackCancel(key)
		if !found {
			return b.replyText(ctx, chat, evt, res.Text)
		}
		return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.Outcome)
	}
	if b.games.Active(key) {
		return b.replyText(ctx, chat, evt, "Masih ada game berjalan. Selesaikan dulu atau ketik .bj batal.")
	}
	bet, ok := commands.ParseBetAmount(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .bj <taruhan> lalu .bj hit / .bj stand / .bj batal.")
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet, bet*5/2, "bj"); !paid {
		return derr
	}
	res, err := b.games.StartBlackjack(key, bet)
	if err != nil {
		// game tidak jadi dimulai: kembalikan taruhan
		b.refundStake(walletID(info), bet)
		if errors.Is(err, commands.ErrGameActive) {
			return b.replyText(ctx, chat, evt, "Masih ada game berjalan. Selesaikan dulu ya.")
		}
		return err
	}
	return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.Outcome)
}

// parseCasinoTableBetChoice membaca taruhan + pilihan untuk meja judi grup.
func parseCasinoTableBetChoice(kind string, fields []string) (int64, commands.CasinoChoice, bool) {
	if len(fields) == 0 {
		return 0, commands.CasinoChoice{}, false
	}
	bet, ok := commands.ParseBetAmount(fields[0])
	if !ok {
		return 0, commands.CasinoChoice{}, false
	}
	rest := fields[1:]
	switch kind {
	case "slot":
		if len(rest) != 0 {
			return 0, commands.CasinoChoice{}, false
		}
		return bet, commands.CasinoChoice{}, true
	case "roulette":
		if len(rest) == 0 {
			return 0, commands.CasinoChoice{}, false
		}
		choice, ok := commands.ParseRouletteChoice(strings.Join(rest, " "))
		if !ok {
			return 0, commands.CasinoChoice{}, false
		}
		return bet, commands.CasinoChoice{Roulette: choice}, true
	case "dadu":
		if len(rest) != 1 {
			return 0, commands.CasinoChoice{}, false
		}
		guess, err := strconv.Atoi(rest[0])
		if err != nil || guess < 1 || guess > 6 {
			return 0, commands.CasinoChoice{}, false
		}
		return bet, commands.CasinoChoice{Guess: guess}, true
	case "koin":
		if len(rest) != 1 {
			return 0, commands.CasinoChoice{}, false
		}
		guess, ok := commands.NormalizeCoinChoice(rest[0])
		if !ok {
			return 0, commands.CasinoChoice{}, false
		}
		return bet, commands.CasinoChoice{Coin: guess}, true
	}
	return 0, commands.CasinoChoice{}, false
}

func casinoTableMaxPayout(kind string, bet int64) int64 {
	switch kind {
	case "slot":
		return bet * 10
	case "roulette":
		return bet * 36
	case "dadu":
		return bet * 5
	case "koin":
		return bet * 2
	}
	return bet
}

func (b *bot) replyCasinoTableResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.CasinoTableResult) error {
	if len(res.Refunds) > 0 {
		b.applyCredits(res.Refunds)
	}
	if len(res.Payouts) > 0 {
		var taxTotal int64
		for _, c := range res.Payouts {
			if _, net, ok := b.creditPoolPayout(c.ID, c.Amount, "judi"); ok && net < c.Amount {
				taxTotal += c.Amount - net
			}
		}
		if taxTotal > 0 {
			res.Text += fmt.Sprintf("\nTermasuk pajak %d koin ke kas bot.", taxTotal)
		}
	}
	if res.OK {
		b.recordOutcomes(res.Outcomes)
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handleCasinoTable(r *cmdRequest, kind string) error {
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
	usage := map[string]string{
		"slot":     "Pakai: .slot <taruhan> untuk buka meja grup, .slot join <taruhan> untuk ikut, .slot start untuk mulai (host).",
		"roulette": "Pakai: .roulette <taruhan> merah|hitam|hijau|<angka> untuk buka meja grup, .roulette join <taruhan> <pilihan> untuk ikut, .roulette start (host).",
		"dadu":     "Pakai: .dadu <taruhan> <1-6> untuk buka meja grup, .dadu join <taruhan> <1-6> untuk ikut, .dadu start (host).",
		"koin":     "Pakai: .koin <taruhan> angka|gambar untuk buka meja grup, .koin join <taruhan> <pilihan> untuk ikut, .koin start (host).",
	}[kind]

	switch sub {
	case "":
		if _, status, ok := b.games.CasinoTableStatus(chatKey); ok {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyText(ctx, chat, evt, usage)
	case "status":
		if _, status, ok := b.games.CasinoTableStatus(chatKey); ok {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyText(ctx, chat, evt, usage)
	case "start", "mulai":
		return b.replyCasinoTableResult(ctx, chat, evt, b.games.StartCasinoTable(chatKey, myID))
	case "batal", "cancel":
		return b.replyCasinoTableResult(ctx, chat, evt, b.games.CancelCasinoTable(chatKey, myID))
	case "keluar", "leave", "out":
		return b.replyCasinoTableResult(ctx, chat, evt, b.games.LeaveCasinoTable(chatKey, myID))
	case "join", "gabung":
		bet, choice, ok := parseCasinoTableBetChoice(kind, fields[1:])
		if !ok {
			return b.replyText(ctx, chat, evt, usage)
		}
		if paid, derr := b.debitBet(ctx, evt, chat, info, bet, casinoTableMaxPayout(kind, bet), kind+"_meja"); !paid {
			return derr
		}
		res := b.games.JoinCasinoTable(chatKey, myID, name, bet, choice)
		if !res.OK {
			b.refundStake(myID, bet)
		}
		return b.replyCasinoTableResult(ctx, chat, evt, res)
	}

	if existingKind, _, exists := b.games.CasinoTableStatus(chatKey); exists {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Masih ada meja %s di grup ini. Ikut dengan .%s join atau tunggu selesai.", existingKind, existingKind))
	}
	bet, choice, ok := parseCasinoTableBetChoice(kind, fields)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet, casinoTableMaxPayout(kind, bet), kind+"_meja"); !paid {
		return derr
	}
	res := b.games.CreateCasinoTable(chatKey, kind, myID, name, bet, choice)
	if !res.OK {
		b.refundStake(myID, bet)
	}
	return b.replyCasinoTableResult(ctx, chat, evt, res)
}

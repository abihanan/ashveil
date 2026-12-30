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
)

func (b *bot) debitBet(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo, bet int64) (bool, error) {
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return false, err
	}
	id := walletID(info)
	if err := b.wallet.DebitCoins(id, bet); err != nil {
		if errors.Is(err, db.ErrInsufficient) {
			coins, _ := b.wallet.Wallet(id)
			return false, b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin", coins))
		}
		return false, err
	}
	return true, nil
}

// replyBetResult mengembalikan payout ke dompet, mencatat kemenangan kas bot,
// lalu membalas dengan saldo terbaru.
// outcome hanya "win"/"loss" untuk statistik; kosong atau "push" tidak dihitung.
func (b *bot) replyBetResult(ctx context.Context, chat types.JID, evt *events.Message, info types.MessageInfo, text string, payout, houseWin int64, outcome string) error {
	switch outcome {
	case "win":
		b.recordBetStat(walletID(info), true)
	case "loss":
		b.recordBetStat(walletID(info), false)
	}
	if houseWin > 0 {
		if err := b.wallet.AddBotPool(houseWin); err != nil {
			fmt.Println("[error] tambah kas bot:", err)
		}
	}
	if payout > 0 {
		if coins, ok := b.addGameCoins(info, payout); ok {
			text += fmt.Sprintf("\n🪙 Saldo: %d koin", coins)
		}
	} else if coins, err := b.wallet.Wallet(walletID(info)); err == nil {
		text += fmt.Sprintf("\n🪙 Saldo: %d koin", coins)
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleSlot(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	if _, ok, err := b.gameKey(ctx, evt, chat, info, isGroup); !ok {
		return err
	}
	bet, ok := commands.ParseBetAmount(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .slot <taruhan>")
	}
	if paid, err := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return err
	}
	res := b.games.SpinSlot()
	text := fmt.Sprintf("🎰 %s | %s | %s", res.Reels[0], res.Reels[1], res.Reels[2])
	payout := bet * res.Multiplier
	outcome := "loss"
	var houseWin int64
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Menang +%d koin (x%d)!", payout-bet, res.Multiplier)
	} else {
		houseWin = bet
		text += fmt.Sprintf("\n😢 Zonk! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, houseWin, outcome)
}

func (b *bot) handleRoulette(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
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
	if paid, err := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return err
	}
	spin := b.games.SpinRoulette()
	mult := commands.RouletteMultiplier(choice, spin)
	payout := bet * mult
	text := fmt.Sprintf("🎡 Roulette: %d (%s)", spin, commands.RouletteColor(spin))
	outcome := "loss"
	var houseWin int64
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Menang +%d koin (x%d)!", payout-bet, mult)
	} else {
		houseWin = bet
		text += fmt.Sprintf("\n😢 Kalah! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, houseWin, outcome)
}

func (b *bot) handleDadu(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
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
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return derr
	}
	roll := b.games.RollDice()
	mult := commands.DiceMultiplier(roll, guess)
	payout := bet * mult
	text := fmt.Sprintf("🎲 Dadu: %d", roll)
	outcome := "loss"
	var houseWin int64
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Benar! Menang +%d koin (x%d)!", payout-bet, mult)
	} else {
		houseWin = bet
		text += fmt.Sprintf("\n😢 Salah! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, houseWin, outcome)
}

func (b *bot) handleKoin(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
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
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return derr
	}
	result := b.games.FlipCoin()
	mult := commands.CoinMultiplier(result, guess)
	payout := bet * mult
	text := fmt.Sprintf("🪙 Koin: %s", result)
	outcome := "loss"
	var houseWin int64
	if payout > 0 {
		outcome = "win"
		text += fmt.Sprintf("\n🎉 Menang +%d koin (x%d)!", payout-bet, mult)
	} else {
		houseWin = bet
		text += fmt.Sprintf("\n😢 Kalah! Taruhan %d koin hangus.", bet)
	}
	return b.replyBetResult(ctx, chat, evt, info, text, payout, houseWin, outcome)
}

func (b *bot) applyCredits(credits []commands.CoinCredit) {
	for _, c := range credits {
		if c.Amount > 0 {
			if err := b.wallet.AddCoins(c.ID, c.Amount); err != nil {
				fmt.Println("[error] kredit koin:", err)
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
	if res.OK && res.HouseWin > 0 {
		if err := b.wallet.AddBotPool(res.HouseWin); err != nil {
			fmt.Println("[error] tambah kas bot:", err)
		}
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
		if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
			return derr
		}
		res := b.games.JoinBlackjackTable(chatKey, myID, name)
		if !res.OK {
			if cerr := b.wallet.AddCoins(myID, bet); cerr != nil {
				fmt.Println("[error] refund taruhan:", cerr)
			}
		}
		return b.replyTableResult(ctx, chat, evt, res)
	case "start", "mulai":
		return b.replyTableResult(ctx, chat, evt, b.games.StartBlackjackTable(chatKey, myID))
	case "hit", "h", "tambah":
		return b.replyTableResult(ctx, chat, evt, b.games.BlackjackTableHit(chatKey, myID))
	case "stand", "s", "stop", "berhenti":
		return b.replyTableResult(ctx, chat, evt, b.games.BlackjackTableStand(chatKey, myID))
	case "batal", "cancel", "fold":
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
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return derr
	}
	res := b.games.CreateBlackjackTable(chatKey, myID, name, bet)
	if !res.OK {
		if cerr := b.wallet.AddCoins(myID, bet); cerr != nil {
			fmt.Println("[error] refund taruhan:", cerr)
		}
	}
	return b.replyTableResult(ctx, chat, evt, res)
}

func (b *bot) handleBlackjack(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	if isGroup {
		return b.handleGroupBlackjack(&cmdRequest{ctx: ctx, evt: evt, chat: chat, args: args, info: info, isGroup: isGroup})
	}
	key, ok, err := b.gameKey(ctx, evt, chat, info, isGroup)
	if !ok {
		return err
	}
	args = strings.TrimSpace(args)
	switch strings.ToLower(args) {
	case "hit", "h", "tambah":
		res, found := b.games.BlackjackHit(key)
		if !found {
			return b.replyText(ctx, chat, evt, res.Text)
		}
		return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.HouseWin, res.Outcome)
	case "stand", "s", "stop", "berhenti":
		res, found := b.games.BlackjackStand(key)
		if !found {
			return b.replyText(ctx, chat, evt, res.Text)
		}
		return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.HouseWin, res.Outcome)
	case "batal", "cancel", "fold":
		res, found := b.games.BlackjackCancel(key)
		if !found {
			return b.replyText(ctx, chat, evt, res.Text)
		}
		return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.HouseWin, res.Outcome)
	}
	if b.games.Active(key) {
		return b.replyText(ctx, chat, evt, "Masih ada game berjalan. Selesaikan dulu atau ketik .bj batal.")
	}
	bet, ok := commands.ParseBetAmount(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .bj <taruhan> lalu .bj hit / .bj stand / .bj batal.")
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return derr
	}
	res, err := b.games.StartBlackjack(key, bet)
	if err != nil {
		// game tidak jadi dimulai: kembalikan taruhan
		if cerr := b.wallet.AddCoins(walletID(info), bet); cerr != nil {
			fmt.Println("[error] refund taruhan:", cerr)
		}
		if errors.Is(err, commands.ErrGameActive) {
			return b.replyText(ctx, chat, evt, "Masih ada game berjalan. Selesaikan dulu ya.")
		}
		return err
	}
	return b.replyBetResult(ctx, chat, evt, info, res.Text, res.Payout, res.HouseWin, res.Outcome)
}

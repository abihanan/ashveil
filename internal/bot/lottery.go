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

func (b *bot) lotteryMgr() *commands.LotteryManager {
	if b.lottery == nil {
		b.lottery = commands.NewLotteryManager()
	}
	return b.lottery
}

func (b *bot) replyLotteryResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.LotteryResult) error {
	if res.OK && len(res.Credits) > 0 {
		b.applyCredits(res.Credits)
	}
	if res.OK && res.HouseFee > 0 {
		if err := b.wallet.AddBotPool(res.HouseFee); err != nil {
			fmt.Println("[error] tambah fee lotere ke kas bot:", err)
		}
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handleLotere(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	if !isGroup {
		return b.replyText(ctx, chat, evt, "Lotere hanya bisa dimainkan di grup.")
	}
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}

	mgr := b.lotteryMgr()
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	name := playerName(info)
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(args)))

	const usage = "Pakai: .lotere <harga_tiket> untuk buka lotere, .lotere join [jumlah] untuk ikut, .lotere undi untuk mengundi (host)."
	if len(fields) == 0 {
		if status, ok := mgr.Status(chatKey); ok {
			return b.replyText(ctx, chat, evt, status)
		}
		return b.replyText(ctx, chat, evt, usage)
	}

	switch fields[0] {
	case "join", "ikut", "beli":
		price, ok := mgr.TicketPrice(chatKey)
		if !ok {
			return b.replyText(ctx, chat, evt, "Belum ada lotere aktif. Buka dengan .lotere <harga_tiket>.")
		}
		count := 1
		if len(fields) > 1 {
			n, err := strconv.Atoi(fields[1])
			if err != nil || n <= 0 || n > commands.MaxTicketsPerBuy {
				return b.replyText(ctx, chat, evt, fmt.Sprintf("Jumlah tiket harus 1–%d.", commands.MaxTicketsPerBuy))
			}
			count = n
		}
		cost := price * int64(count)
		if paid, derr := b.debitBet(ctx, evt, chat, info, cost); !paid {
			return derr
		}
		res := mgr.Join(chatKey, myID, name, count)
		if !res.OK {
			if cerr := b.wallet.AddCoins(myID, cost); cerr != nil {
				fmt.Println("[error] refund tiket lotere:", cerr)
			}
		}
		return b.replyLotteryResult(ctx, chat, evt, res)
	case "undi", "draw", "start", "mulai":
		return b.replyLotteryResult(ctx, chat, evt, mgr.Draw(chatKey, myID))
	case "batal", "cancel":
		return b.replyLotteryResult(ctx, chat, evt, mgr.Cancel(chatKey, myID))
	}

	price, ok := commands.ParseBetAmount(fields[0])
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	if _, exists := mgr.TicketPrice(chatKey); exists {
		return b.replyText(ctx, chat, evt, "Masih ada lotere aktif di grup ini. Ketik .lotere join untuk ikut.")
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, price); !paid {
		return derr
	}
	res := mgr.Open(chatKey, myID, name, price)
	if !res.OK {
		if cerr := b.wallet.AddCoins(myID, price); cerr != nil {
			fmt.Println("[error] refund buka lotere:", cerr)
		}
	}
	return b.replyLotteryResult(ctx, chat, evt, res)
}

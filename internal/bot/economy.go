package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/guard"
)

const dailyReward int64 = 100

func (b *bot) handleSaldo(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) error {
	coins, err := b.db.Wallet(walletID(info))
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo koin kamu: %d", coins))
}

func (b *bot) handleDaily(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) error {
	ok, coins, err := b.db.DailyClaim(walletID(info), commands.DateWIB(time.Now()), dailyReward)
	if err != nil {
		return err
	}
	if !ok {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu sudah klaim daily hari ini (WIB). Saldo: %d koin", coins))
	}
	b.recordMission(walletID(info), "daily")
	note := b.autoCollectNotice(walletID(info), dailyReward)
	if note != "" {
		coins, _ = b.db.Wallet(walletID(info))
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Daily +%d koin!%s\nSaldo sekarang: %d koin", dailyReward, note, coins))
}

func (b *bot) resolveTargetWallet(ctx context.Context, chat types.JID, isGroup bool, raw string) string {
	if !isGroup {
		return walletIDFromJID(raw)
	}
	gctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	members, _, err := b.groupMembers(gctx, chat)
	if err == nil {
		if m, ok := guard.FindMember(members, []string{guard.UserPart(raw)}); ok {
			if m.PhoneNumber != "" {
				return walletIDFromJID(m.PhoneNumber)
			}
			if m.JID != "" {
				return walletIDFromJID(m.JID)
			}
		}
	}
	return walletIDFromJID(raw)
}

func (b *bot) handleTransfer(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) error {
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	ci := contextInfo(evt.Message)
	fields := strings.Fields(args)
	var targetRaw, amountStr string
	if ci != nil && strings.TrimSpace(ci.GetParticipant()) != "" {
		targetRaw = strings.TrimSpace(ci.GetParticipant())
		if len(fields) > 0 {
			amountStr = fields[len(fields)-1]
		}
	} else if ci != nil && len(ci.GetMentionedJID()) > 0 {
		targetRaw = ci.GetMentionedJID()[0]
		if len(fields) > 0 {
			amountStr = fields[len(fields)-1]
		}
	} else if len(fields) >= 2 {
		targetRaw = fields[0]
		amountStr = fields[1]
	}
	if targetRaw == "" || amountStr == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .transfer @member 100, reply pesan member dengan .transfer 100, atau .transfer 628xxxx 100")
	}
	amount, err := strconv.ParseInt(amountStr, 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
	}
	from := walletID(info)
	to := b.resolveTargetWallet(ctx, chat, evt.Info.IsGroup || chat.Server == types.GroupServer, targetRaw)
	if from == to {
		return b.replyText(ctx, chat, evt, "Tidak bisa transfer ke diri sendiri.")
	}
	if err := b.db.TransferCoins(from, to, amount); err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficient):
			coins, _ := b.db.Wallet(from)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin", coins))
		case errors.Is(err, db.ErrInvalidAmount):
			return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
		default:
			return err
		}
	}
	coins, _ := b.db.Wallet(from)
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Berhasil transfer %d koin.\nSaldo kamu sekarang: %d koin", amount, coins))
}

func (b *bot) handlePeringkat(ctx context.Context, evt *events.Message, chat types.JID) error {
	top, err := b.db.TopWallets(10)
	if err != nil {
		return err
	}
	if len(top) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada yang punya koin. Klaim .daily dulu yuk!")
	}
	var sb strings.Builder
	sb.WriteString("🏆 Peringkat koin:\n")
	for i, w := range top {
		sb.WriteString(fmt.Sprintf("%d. %s - %d koin\n", i+1, w.UserID, w.Coins))
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) addGameCoins(info types.MessageInfo, amount int64) (int64, bool) {
	if amount <= 0 {
		return 0, false
	}
	id := walletID(info)
	if err := b.db.AddCoins(id, amount); err != nil {
		fmt.Println("[error] tambah koin game:", err)
		return 0, false
	}
	coins, err := b.db.Wallet(id)
	if err != nil {
		return amount, true
	}
	return coins, true
}

func (b *bot) finishGame(ctx context.Context, chat types.JID, evt *events.Message, info types.MessageInfo, reply string, done, won bool, reward int64) error {
	if done {
		switch {
		case won:
			b.recordGameStat(walletID(info), true)
		case strings.Contains(reply, "Seri!"):
			// seri tidak dihitung menang atau kalah
		default:
			b.recordGameStat(walletID(info), false)
		}
	}
	if done && won && reward > 0 {
		if coins, ok := b.addGameCoins(info, reward); ok {
			note := b.autoCollectNotice(walletID(info), reward)
			if note != "" {
				coins, _ = b.db.Wallet(walletID(info))
			}
			reply += fmt.Sprintf("\n🪙 +%d koin%s (saldo: %d)", reward, note, coins)
		}
	}
	return b.replyText(ctx, chat, evt, reply)
}

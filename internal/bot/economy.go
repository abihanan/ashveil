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
	"ashveil/internal/logx"
)

const (
	dailyReward            int64 = 75
	dailyStreakBonus       int64 = 5
	dailyStreakMaxBonusDay int64 = 6 // hari ke-7 dst. dapat bonus penuh +30
	dailyFreeGameRewardCap int64 = 50
)

func (b *bot) handleSaldo(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	coins, err := b.wallet.Wallet(walletID(info))
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo koin kamu: %d", coins))
}

func (b *bot) handleDaily(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	res, err := b.wallet.DailyClaim(walletID(info), commands.DateWIB(time.Now()), dailyReward, dailyStreakBonus, dailyStreakMaxBonusDay)
	if err != nil {
		return err
	}
	if !res.Claimed {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu sudah klaim daily hari ini (WIB). Streak: %d hari. Saldo: %d koin", res.Streak, res.Coins))
	}
	b.recordMission(walletID(info), "daily")
	note := b.autoCollectNotice(walletID(info), res.Reward)
	if note != "" {
		coins, err := b.wallet.Wallet(walletID(info))
		if err != nil {
			logx.Warnf("baca saldo setelah daily: %v", err)
		} else {
			res.Coins = coins
		}
	}
	streakLine := fmt.Sprintf("Streak: %d hari", res.Streak)
	if bonus := res.Reward - dailyReward; bonus > 0 {
		streakLine += fmt.Sprintf(" (bonus +%d)", bonus)
	}
	if res.Reset {
		streakLine += "\nStreak sebelumnya terputus, mulai dari 1 lagi."
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Daily +%d koin!%s\n%s\nSaldo sekarang: %d koin", res.Reward, note, streakLine, res.Coins))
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

func (b *bot) handleTransfer(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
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
	if err := b.wallet.TransferCoins(from, to, amount); err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficient):
			coins, _ := b.wallet.Wallet(from)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin", coins))
		case errors.Is(err, db.ErrInvalidAmount):
			return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
		default:
			return err
		}
	}
	coins, _ := b.wallet.Wallet(from)
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Berhasil transfer %d koin.\nSaldo kamu sekarang: %d koin", amount, coins))
}

func (b *bot) handlePeringkat(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	top, err := b.wallet.TopWallets(10)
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

// creditPoolPayout membayar hadiah dari kas bot (taruhan yang sudah masuk kas).
func (b *bot) creditPoolPayout(userID string, amount int64, source string) (int64, bool) {
	if amount <= 0 {
		return 0, false
	}
	if _, err := b.wallet.CreditFromPool(userID, amount, source); err != nil {
		logx.Errorf("bayar hadiah dari kas bot: %v", err)
		return 0, false
	}
	coins, err := b.wallet.Wallet(userID)
	if err != nil {
		return amount, true
	}
	return coins, true
}

// addFreeGameCoins memberi hadiah game gratis dengan batas harian per pengguna.
// ok=false berarti penyimpanan gagal; granted=0 dengan ok=true berarti batas tercapai.
func (b *bot) addFreeGameCoins(userID string, amount int64) (granted, coins int64, ok bool) {
	if amount <= 0 {
		return 0, 0, true
	}
	g, err := b.wallet.ClaimFreeGameReward(userID, commands.DateWIB(time.Now()), amount, dailyFreeGameRewardCap)
	if err != nil {
		logx.Errorf("tambah koin game: %v", err)
		return 0, 0, false
	}
	c, err := b.wallet.Wallet(userID)
	if err != nil {
		return g, 0, true
	}
	return g, c, true
}

func (b *bot) finishGame(ctx context.Context, chat types.JID, evt *events.Message, info types.MessageInfo, reply string, done, won bool, reward int64, staked bool) error {
	id := walletID(info)
	if done {
		switch {
		case won:
			b.recordGameStat(id, true)
		case strings.Contains(reply, "Seri!"):
			// seri tidak dihitung menang atau kalah
		default:
			b.recordGameStat(id, false)
		}
	}
	if done && won && reward > 0 {
		if staked {
			if coins, ok := b.creditPoolPayout(id, reward, "game"); ok {
				note := b.autoCollectNotice(id, reward)
				if note != "" {
					if bal, err := b.wallet.Wallet(id); err != nil {
						logx.Warnf("baca saldo setelah hadiah game: %v", err)
					} else {
						coins = bal
					}
				}
				reply += fmt.Sprintf("\n🪙 +%d koin%s (saldo: %d)", reward, note, coins)
			}
		} else {
			granted, coins, ok := b.addFreeGameCoins(id, reward)
			switch {
			case ok && granted > 0:
				note := b.autoCollectNotice(id, granted)
				if note != "" {
					if bal, err := b.wallet.Wallet(id); err != nil {
						logx.Warnf("baca saldo setelah hadiah game: %v", err)
					} else {
						coins = bal
					}
				}
				reply += fmt.Sprintf("\n🪙 +%d koin%s (saldo: %d)", granted, note, coins)
			case ok && granted == 0:
				reply += fmt.Sprintf("\n🪙 Hadiah game gratis hari ini sudah mencapai batas %d koin.", dailyFreeGameRewardCap)
			}
		}
	}
	return b.replyText(ctx, chat, evt, reply)
}

func (b *bot) handleEkonomi(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	loc := wibLocation()
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	stats, err := b.wallet.EconomyStats(start.UnixMilli(), start.Add(24*time.Hour).UnixMilli())
	if err != nil {
		return err
	}
	var sb strings.Builder
	sb.WriteString("📊 *Ekonomi Ashveil (hari ini WIB)*\n")
	sb.WriteString(fmt.Sprintf("• Uang beredar: %d koin (dompet %d + kas bot %d)\n",
		stats.WalletTotal+stats.PoolTotal, stats.WalletTotal, stats.PoolTotal))
	sb.WriteString(fmt.Sprintf("• Dicetak hari ini: %d koin\n", stats.Minted))
	sb.WriteString(fmt.Sprintf("• Ditarik dari dompet: %d koin\n", stats.Withdrawn))
	sb.WriteString(fmt.Sprintf("• Dibayar dari kas bot: %d koin\n", stats.Released))
	if len(stats.TopSources) == 0 {
		sb.WriteString("• Belum ada sumber koin hari ini.")
	} else {
		sb.WriteString("• Sumber terbesar hari ini:\n")
		max := len(stats.TopSources)
		if max > 5 {
			max = 5
		}
		for i := 0; i < max; i++ {
			sb.WriteString(fmt.Sprintf("  %d. %s: %d koin\n", i+1, stats.TopSources[i].Source, stats.TopSources[i].Amount))
		}
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

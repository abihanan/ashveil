package bot

import (
	"fmt"
	"math/rand/v2"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/logx"
)

func (b *bot) checkRobCooldown(attackerID, targetID string, now time.Time) (string, bool) {
	b.robMu.Lock()
	defer b.robMu.Unlock()
	if b.robLast == nil {
		b.robLast = map[string]time.Time{}
	}
	if b.robTargetLast == nil {
		b.robTargetLast = map[string]time.Time{}
	}
	if last, ok := b.robLast[attackerID]; ok {
		if rem := commands.RobCooldown - now.Sub(last); rem > 0 {
			return fmt.Sprintf("Kamu baru saja merampok. Tunggu %s lagi.", commands.FormatDurationShort(rem)), false
		}
	}
	if last, ok := b.robTargetLast[targetID]; ok {
		if rem := commands.RobTargetGrace - now.Sub(last); rem > 0 {
			return fmt.Sprintf("Target baru saja dirampok. Tunggu %s lagi.", commands.FormatDurationShort(rem)), false
		}
	}
	return "", true
}

func (b *bot) markRobCooldown(attackerID, targetID string, now time.Time) {
	b.robMu.Lock()
	defer b.robMu.Unlock()
	if b.robLast == nil {
		b.robLast = map[string]time.Time{}
	}
	if b.robTargetLast == nil {
		b.robTargetLast = map[string]time.Time{}
	}
	b.robLast[attackerID] = now
	b.robTargetLast[targetID] = now
}

func (b *bot) handleRampok(r *cmdRequest) error {
	ctx, evt, chat, info, isGroup := r.ctx, r.evt, r.chat, r.info, r.isGroup
	if !isGroup {
		return b.replyText(ctx, chat, evt, "Rampok hanya bisa dilakukan di grup.")
	}
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	targetRaw := pvpTarget(evt)
	if targetRaw == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .rampok @member (atau reply pesan target).")
	}
	attackerID := walletID(info)
	targetID := b.resolveTargetWallet(ctx, chat, true, targetRaw)
	if targetID == attackerID {
		return b.replyText(ctx, chat, evt, "Tidak bisa merampok diri sendiri.")
	}

	now := time.Now()
	items, err := b.shop.GetUserItems(targetID, now.UnixMilli())
	if err != nil {
		logx.Warnf("cek item target rampok: %v", err)
	} else if exp, protected := items["PERISAI"]; protected && exp > now.UnixMilli() {
		return b.replyText(ctx, chat, evt, "🛡️ Rampok gagal! Target sedang dilindungi Perisai Anti-Rampok.")
	}
	if msg, ok := b.checkRobCooldown(attackerID, targetID, now); !ok {
		return b.replyText(ctx, chat, evt, msg)
	}

	attackerBal, err := b.wallet.Wallet(attackerID)
	if err != nil {
		return err
	}
	if attackerBal < commands.MinRobAttackerBal {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu minimal %d koin untuk merampok (jaminan denda kalau tertangkap).", commands.MinRobAttackerBal))
	}
	targetBal, err := b.wallet.Wallet(targetID)
	if err != nil {
		return err
	}
	if targetBal < commands.MinRobTargetBalance {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Target terlalu miskin (saldo < %d koin). Cari target lain!", commands.MinRobTargetBalance))
	}

	outcome := commands.RollRob(targetBal, attackerBal, rand.IntN(100), 10+rand.IntN(16))
	b.markRobCooldown(attackerID, targetID, now)

	if outcome.Success {
		if err := b.wallet.TransferCoins(targetID, attackerID, outcome.Amount, 0); err != nil {
			return err
		}
		newBal, _ := b.wallet.Wallet(attackerID)
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"🥷 Rampok berhasil! Kamu mencuri %d koin!\n🪙 Saldo sekarang: %d koin",
			outcome.Amount, newBal,
		))
	}

	newBal, err := b.wallet.RobPenaltyToPool(attackerID, outcome.Amount)
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"🚓 Ketahuan! Rampok gagal, kamu didenda %d koin (masuk ke kas bot).\n🪙 Saldo sekarang: %d koin",
		outcome.Amount, newBal,
	))
}

package bot

import (
	crand "crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ashveil/internal/db"
)

// 32 karakter (tanpa I, O, 0, 1) supaya modulo byte acak tetap seragam.
const redeemAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const redeemPrefix = "ASHVEIL-"

func randomRedeemCode() (string, error) {
	buf := make([]byte, 8)
	if _, err := crand.Read(buf); err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(redeemPrefix)
	for _, b := range buf {
		sb.WriteByte(redeemAlphabet[int(b)%len(redeemAlphabet)])
	}
	return sb.String(), nil
}

func normalizeRedeemCode(s string) string {
	code := strings.ToUpper(strings.Join(strings.Fields(s), ""))
	if code == "" {
		return ""
	}
	if !strings.Contains(code, "-") && len(code) == 8 {
		code = redeemPrefix + code
	}
	return code
}

func parseRedeemCreate(args string) (coins int64, maxUses int, ok bool) {
	fields := strings.Fields(args)
	if len(fields) < 1 || len(fields) > 2 {
		return 0, 0, false
	}
	coins, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || coins <= 0 {
		return 0, 0, false
	}
	maxUses = 1
	if len(fields) == 2 {
		n, err := strconv.Atoi(fields[1])
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		maxUses = n
	}
	return coins, maxUses, true
}

func (b *bot) handleAddCoins(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.isOwner(evt.Info) {
		return nil
	}
	const usage = "Pakai: .addkoin @member 100, reply pesan member dengan .addkoin 100, atau .addkoin 628xxxx 100"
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
		return b.replyText(ctx, chat, evt, usage)
	}
	amount, err := strconv.ParseInt(amountStr, 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
	}
	target := b.resolveTargetWallet(ctx, chat, isGroup, targetRaw)
	if err := b.wallet.MintCoins(target, amount, "addkoin"); err != nil {
		return err
	}
	coins, err := b.wallet.Wallet(target)
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Berhasil menambah %d koin ke %s.\nSaldo sekarang: %d koin", amount, target, coins))
}

const redeemCreateUsage = "Pakai: .buatredeem <koin> [maks pakai] (contoh: .buatredeem 500 atau .buatredeem 100 10)"

func (b *bot) handleCreateRedeem(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.isOwner(evt.Info) {
		return nil
	}
	coins, maxUses, ok := parseRedeemCreate(args)
	if !ok {
		return b.replyText(ctx, chat, evt, redeemCreateUsage)
	}
	code, err := randomRedeemCode()
	if err != nil {
		return err
	}
	if err := b.redeemStore.CreateRedeemCode(code, coins, maxUses, time.Now().UnixMilli()); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("🎟️ Kode redeem dibuat!\nKode: %s\nKoin: %d\nMaks. pakai: %d\nPemakai: .redeem %s", code, coins, maxUses, code))
}

func (b *bot) handleListRedeem(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.isOwner(evt.Info) {
		return nil
	}
	codes, err := b.redeemStore.ListRedeemCodes()
	if err != nil {
		return err
	}
	if len(codes) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada kode redeem.")
	}
	var sb strings.Builder
	sb.WriteString("🎟️ Daftar kode redeem:\n")
	for _, c := range codes {
		status := fmt.Sprintf("%d/%d dipakai", c.UsedCount, c.MaxUses)
		if c.UsedCount >= c.MaxUses {
			status = "habis"
		}
		sb.WriteString(fmt.Sprintf("- %s | %d koin | %s\n", c.Code, c.Coins, status))
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleDeleteRedeem(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.isOwner(evt.Info) {
		return nil
	}
	code := normalizeRedeemCode(args)
	if code == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .hapusredeem <kode>")
	}
	deleted, err := b.redeemStore.DeleteRedeemCode(code)
	if err != nil {
		return err
	}
	if !deleted {
		return b.replyText(ctx, chat, evt, "Kode redeem tidak ditemukan.")
	}
	return b.replyText(ctx, chat, evt, "Kode redeem "+code+" dihapus.")
}

func (b *bot) handleRedeem(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	code := normalizeRedeemCode(args)
	if code == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .redeem <kode>")
	}
	id := walletID(info)
	coins, err := b.redeemStore.RedeemCode(code, id, time.Now().UnixMilli())
	if err != nil {
		switch {
		case errors.Is(err, db.ErrRedeemNotFound):
			return b.replyText(ctx, chat, evt, "Kode redeem tidak ditemukan.")
		case errors.Is(err, db.ErrRedeemAlreadyUsed):
			return b.replyText(ctx, chat, evt, "Kamu sudah pernah memakai kode ini.")
		case errors.Is(err, db.ErrRedeemExhausted):
			return b.replyText(ctx, chat, evt, "Kode redeem sudah habis dipakai.")
		default:
			return err
		}
	}
	saldo, err := b.wallet.Wallet(id)
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("🎟️ Redeem berhasil! +%d koin.\nSaldo sekarang: %d koin", coins, saldo))
}

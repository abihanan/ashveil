package bot

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/db"
)

func (b *bot) handleToko(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	fields := strings.Fields(args)
	if len(fields) >= 2 && strings.EqualFold(fields[0], "beli") {
		return b.handleBeliToko(&cmdRequest{ctx: ctx, evt: evt, chat: chat, args: fields[1], info: info})
	}

	id := walletID(info)
	nowMs := time.Now().UnixMilli()
	bal, _ := b.wallet.Wallet(id)
	items, err := b.shop.GetUserItems(id, nowMs)
	if err != nil {
		return err
	}

	var sb strings.Builder
	sb.WriteString("🏪 *Toko Ashveil*\n")
	for _, it := range commands.ShopItems() {
		tag := ""
		if exp, ok := items[it.Code]; ok {
			if it.Duration == 0 {
				tag = " ✅ (dimiliki)"
			} else {
				rem := time.Duration(exp-nowMs) * time.Millisecond
				tag = fmt.Sprintf(" 🛡️ (aktif %s)", commands.FormatDurationShort(rem))
			}
		}
		sb.WriteString(fmt.Sprintf("• *%s* (%s) — %d koin%s\n  %s\n", it.Code, it.Name, it.Price, tag, it.Description))
	}
	sb.WriteString(fmt.Sprintf("\n🪙 Saldo: %d koin\nPakai: .belitoko <kode> (atau .toko beli <kode>)", bal))
	return b.replyText(ctx, chat, evt, sb.String())
}

func (b *bot) handleBeliToko(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	code := strings.TrimSpace(args)
	if code == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .belitoko <kode> (cek daftar item dengan .toko).")
	}
	it, ok := commands.FindShopItem(code)
	if !ok {
		return b.replyText(ctx, chat, evt, "Item tidak ditemukan. Cek daftar item dengan .toko.")
	}

	id := walletID(info)
	var expiresAt int64
	permanent := it.Duration == 0
	if !permanent {
		expiresAt = time.Now().Add(it.Duration).UnixMilli()
	}

	newBal, err := b.shop.BuyShopItem(id, it.Code, it.Price, expiresAt, permanent)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrItemOwned):
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu sudah memiliki %s.", it.Name))
		case errors.Is(err, db.ErrInsufficient):
			bal, _ := b.wallet.Wallet(id)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup (butuh %d koin, saldo %d koin).", it.Price, bal))
		default:
			return err
		}
	}

	if permanent {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("🎉 Berhasil membeli %s (%d koin)! Gelar langsung tampil di .profile.\n🪙 Saldo sekarang: %d koin", it.Name, it.Price, newBal))
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("🛡️ Berhasil membeli %s (%d koin), aktif selama %s!\n🪙 Saldo sekarang: %d koin", it.Name, it.Price, commands.FormatDurationShort(it.Duration), newBal))
}

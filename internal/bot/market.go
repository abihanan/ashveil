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
)

func formatPriceTrend(price, prev int64) string {
	if prev <= 0 {
		return ""
	}
	diff := price - prev
	pct := float64(diff) * 100 / float64(prev)
	switch {
	case diff > 0:
		return fmt.Sprintf("📈 +%.1f%%", pct)
	case diff < 0:
		return fmt.Sprintf("📉 %.1f%%", pct)
	default:
		return "➖ 0.0%"
	}
}

func (b *bot) handlePasar(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) error {
	now := time.Now()
	quotes := commands.MarketQuotes(now)
	id := walletID(info)
	bal, _ := b.db.Wallet(id)
	holdings, err := b.db.GetHoldings(id)
	if err != nil {
		return err
	}
	holdingMap := make(map[string]db.Holding, len(holdings))
	for _, h := range holdings {
		holdingMap[h.Asset] = h
	}

	var sb strings.Builder
	sb.WriteString("📊 *Pasar Aset Ashveil*\n")
	for _, q := range quotes {
		sb.WriteString(fmt.Sprintf("• *%s* (%s): %d koin/unit %s\n",
			q.Asset.Code, q.Asset.Name, q.Price, formatPriceTrend(q.Price, q.PrevPrice)))
	}
	sb.WriteString(fmt.Sprintf("⏳ Update harga berikutnya: %s\n", commands.FormatDurationShort(commands.NextMarketUpdate(now))))

	if len(holdings) > 0 {
		sb.WriteString("\n💼 *Portofolio Kamu:*\n")
		var totalVal, totalCost int64
		for _, q := range quotes {
			h, ok := holdingMap[q.Asset.Code]
			if !ok {
				continue
			}
			val := h.Units * q.Price
			pnl := val - h.CostBasis
			totalVal += val
			totalCost += h.CostBasis
			sign := "+"
			if pnl < 0 {
				sign = ""
			}
			sb.WriteString(fmt.Sprintf("• %s: %d unit (nilai %d | %s%d)\n", h.Asset, h.Units, val, sign, pnl))
		}
		totalPnl := totalVal - totalCost
		sign := "+"
		if totalPnl < 0 {
			sign = ""
		}
		sb.WriteString(fmt.Sprintf("Total nilai aset: %d koin (%s%d)\n", totalVal, sign, totalPnl))
	} else {
		sb.WriteString("\n💼 Portofolio kosong.\n")
	}

	sb.WriteString(fmt.Sprintf("\n🪙 Saldo: %d koin\nPakai: .beli <aset> <jumlah|all> | .jual <aset> <jumlah|all>", bal))
	return b.replyText(ctx, chat, evt, sb.String())
}

func (b *bot) handleBeli(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) error {
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, "Pakai: .beli <ASH|VEIL|GOLD> <jumlah|all>")
	}
	q, ok := commands.QuoteForAsset(fields[0], time.Now())
	if !ok {
		return b.replyText(ctx, chat, evt, "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD (cek .pasar).")
	}
	id := walletID(info)
	bal, err := b.db.Wallet(id)
	if err != nil {
		return err
	}

	var units int64
	rawAmt := strings.ToLower(fields[1])
	if rawAmt == "all" || rawAmt == "maks" || rawAmt == "max" || rawAmt == "semua" {
		units = bal / q.Price
		if units <= 0 {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu (%d koin) belum cukup untuk membeli 1 %s (%d koin).", bal, q.Asset.Code, q.Price))
		}
	} else {
		n, err := strconv.ParseInt(rawAmt, 10, 64)
		if err != nil || n <= 0 {
			return b.replyText(ctx, chat, evt, "Jumlah unit harus angka positif atau 'all'.")
		}
		units = n
	}

	totalCost := units * q.Price
	newBal, err := b.db.BuyAsset(id, q.Asset.Code, units, totalCost)
	if err != nil {
		if errors.Is(err, db.ErrInsufficient) {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup (butuh %d koin, saldo %d koin).", totalCost, bal))
		}
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"✅ Berhasil beli %d %s @ %d koin (total %d koin).\n🪙 Saldo sekarang: %d koin",
		units, q.Asset.Code, q.Price, totalCost, newBal,
	))
}

func (b *bot) handleJual(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) error {
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, "Pakai: .jual <ASH|VEIL|GOLD> <jumlah|all>")
	}
	q, ok := commands.QuoteForAsset(fields[0], time.Now())
	if !ok {
		return b.replyText(ctx, chat, evt, "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD (cek .pasar).")
	}
	id := walletID(info)
	holdings, err := b.db.GetHoldings(id)
	if err != nil {
		return err
	}
	var owned int64
	for _, h := range holdings {
		if h.Asset == q.Asset.Code {
			owned = h.Units
			break
		}
	}
	if owned <= 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu tidak punya aset %s.", q.Asset.Code))
	}

	var units int64
	rawAmt := strings.ToLower(fields[1])
	if rawAmt == "all" || rawAmt == "semua" {
		units = owned
	} else {
		n, err := strconv.ParseInt(rawAmt, 10, 64)
		if err != nil || n <= 0 {
			return b.replyText(ctx, chat, evt, "Jumlah unit harus angka positif atau 'all'.")
		}
		units = n
	}

	proceeds, profit, newBal, err := b.db.SellAsset(id, q.Asset.Code, units, q.Price)
	if err != nil {
		if errors.Is(err, db.ErrInsufficientAsset) {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Unit %s kamu tidak cukup (dimiliki: %d unit).", q.Asset.Code, owned))
		}
		return err
	}
	sign := "+"
	if profit < 0 {
		sign = ""
	}
	note := b.autoCollectNotice(id, proceeds)
	if note != "" {
		newBal, _ = b.db.Wallet(id)
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"💰 Berhasil jual %d %s @ %d koin = %d koin (%s%d).%s\n🪙 Saldo sekarang: %d koin",
		units, q.Asset.Code, q.Price, proceeds, sign, profit, note, newBal,
	))
}

package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/logx"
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

func (b *bot) marketSeeds() commands.SeedFunc {
	return func(asset string, bucket int64) int64 {
		if b.market == nil {
			return 0
		}
		seed, err := b.market.MarketSeed(asset, bucket)
		if err != nil {
			logx.Errorf("seed pasar: %v", err)
			return 0
		}
		return seed
	}
}

func (b *bot) handlePasar(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	now := time.Now()
	b.recordMarketSnapshot(now)
	quotes := commands.MarketQuotes(now, b.marketSeeds())
	id := walletID(info)
	bal, _ := b.wallet.Wallet(id)
	holdings, err := b.market.GetHoldings(id)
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
		sb.WriteString(fmt.Sprintf("• *%s* (%s): beli %d / jual %d koin/unit %s\n",
			q.Asset.Code, q.Asset.Name, q.BuyPrice(), q.SellPrice(), formatPriceTrend(q.Price, q.PrevPrice)))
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
			val := h.Units * q.SellPrice()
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

func (b *bot) handleBeli(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	now := time.Now()
	if !commands.IsMarketOpen(now) {
		return b.replyText(ctx, chat, evt, "📉 Pasar tutup. Jam operasional: Senin-Jumat 09:00-16:00 WIB.")
	}
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, "Pakai: .beli <aset> <jumlah|all> (ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM; cek .pasar)")
	}
	q, ok := commands.QuoteForAsset(fields[0], now, b.marketSeeds())
	if !ok {
		return b.replyText(ctx, chat, evt, "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM (cek .pasar).")
	}
	id := walletID(info)
	bal, err := b.wallet.Wallet(id)
	if err != nil {
		return err
	}
	buyPrice := q.BuyPrice()

	var units int64
	rawAmt := strings.ToLower(fields[1])
	if rawAmt == "all" || rawAmt == "maks" || rawAmt == "max" || rawAmt == "semua" {
		// Fee dikurangi dari total beli
		maxSpend := bal
		feeEst := maxSpend * commands.MarketBuyFeePercent / 100
		if feeEst < 1 {
			feeEst = 1
		}
		units = (maxSpend - feeEst) / buyPrice
		if units <= 0 {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu (%d koin) belum cukup untuk membeli 1 %s (@ %d koin + fee).", bal, q.Asset.Code, buyPrice))
		}
	} else {
		n, err := strconv.ParseInt(rawAmt, 10, 64)
		if err != nil || n <= 0 {
			return b.replyText(ctx, chat, evt, "Jumlah unit harus angka positif atau 'all'.")
		}
		units = n
	}

	gross := units * buyPrice
	fee, totalCost := commands.ApplyTransactionFee(gross, true)
	if totalCost <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah terlalu kecil setelah biaya transaksi.")
	}
	if totalCost > bal {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo tidak cukup (butuh %d koin termasuk fee %d, saldo %d koin).", totalCost, fee, bal))
	}

	newBal, err := b.market.BuyAsset(id, q.Asset.Code, units, totalCost)
	if err != nil {
		if errors.Is(err, db.ErrInsufficient) {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup (butuh %d koin, saldo %d koin).", totalCost, bal))
		}
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"✅ Berhasil beli %d %s @ %d koin (gross %d koin - fee %d).\n🪙 Saldo sekarang: %d koin",
		units, q.Asset.Code, buyPrice, gross, fee, newBal,
	))
}

func (b *bot) handleJual(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	now := time.Now()
	if !commands.IsMarketOpen(now) {
		return b.replyText(ctx, chat, evt, "📉 Pasar tutup. Jam operasional: Senin-Jumat 09:00-16:00 WIB.")
	}
	fields := strings.Fields(args)
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, "Pakai: .jual <aset> <jumlah|all> (ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM; cek .pasar)")
	}
	q, ok := commands.QuoteForAsset(fields[0], now, b.marketSeeds())
	if !ok {
		return b.replyText(ctx, chat, evt, "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM (cek .pasar).")
	}
	sellPrice := q.SellPrice()
	id := walletID(info)
	holdings, err := b.market.GetHoldings(id)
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

	gross := units * sellPrice
	// Apply transaction fee instead of regular tax
	fee, _ := commands.ApplyTransactionFee(gross, false)
	tax := commands.TaxAmount(gross, b.ecoConfig().Tax)
	// Use the larger of transaction fee or regular tax
	if tax > fee {
		fee = tax
	}
	proceeds, profit, dividend, err := b.market.SellAsset(id, q.Asset.Code, units, sellPrice, fee)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficientAsset):
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Unit %s kamu tidak cukup (dimiliki: %d unit).", q.Asset.Code, owned))
		case errors.Is(err, db.ErrPoolInsufficient):
			return b.replyText(ctx, chat, evt, "Kas bot belum cukup untuk membeli aset ini sekarang. Coba jumlah lebih kecil atau nanti.")
		default:
			return err
		}
	}
	sign := "+"
	if profit < 0 {
		sign = ""
	}
	var newBal int64
	if bal, err := b.wallet.Wallet(id); err == nil {
		newBal = bal
	}
	note := b.autoCollectNotice(id, proceeds)
	divNote := ""
	if dividend > 0 {
		divNote = fmt.Sprintf("\n🎁 Dividen (hold %d hari): +%d koin", commands.MinHoldingDaysForDividend, dividend)
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"💰 Berhasil jual %d %s @ %d koin = %d koin.\n📋 Fee: %d koin | Profit: %s%d koin.%s%s\n🪙 Saldo sekarang: %d koin",
		units, q.Asset.Code, sellPrice, gross, fee, sign, profit, divNote, note, newBal,
	))
}

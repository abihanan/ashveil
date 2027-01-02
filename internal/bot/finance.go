package bot

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/logx"
)

// financeSubActive mengembalikan langganan aktif pengguna, false bila
// tidak ada atau sudah lewat masa aktifnya.
func (b *bot) financeSubActive(userID string) (db.FinanceSub, bool) {
	if b.finance == nil {
		return db.FinanceSub{}, false
	}
	sub, ok, err := b.finance.GetFinanceSub(userID)
	if err != nil {
		logx.Warnf("baca langganan keuangan: %v", err)
		return db.FinanceSub{}, false
	}
	if !ok || sub.ExpiresAt <= time.Now().UnixMilli() {
		return sub, false
	}
	return sub, true
}

func financeTierLines() string {
	var sb strings.Builder
	for _, t := range commands.FinanceTiers() {
		sb.WriteString(fmt.Sprintf("- %s (%s): %d koin / %d hari — %s\n", t.Code, t.Name, t.PriceCoins, t.DurationDays, t.Description))
	}
	return strings.TrimSpace(sb.String())
}

const financeUpsellText = "Rekomendasi pengelola keuangan adalah fitur langganan berbayar koin:\n"

func (b *bot) handleKeuangan(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if b.finance == nil {
		return b.replyText(ctx, chat, evt, "Fitur langganan keuangan belum tersedia.")
	}
	id := walletID(info)
	fields := strings.Fields(strings.ToLower(args))
	sub, active := b.financeSubActive(id)

	if len(fields) == 0 || fields[0] == "status" {
		var sb strings.Builder
		sb.WriteString("🧭 *Pengelola Keuangan Ashveil*\n")
		if active {
			name := sub.Tier
			if t, ok := commands.FindFinanceTier(sub.Tier); ok {
				name = t.Name
			}
			sb.WriteString(fmt.Sprintf("Langganan aktif: %s sampai %s.\n", name, commands.FormatTimeWIB(sub.ExpiresAt)))
		} else {
			sb.WriteString("Langgananmu belum aktif.\n")
		}
		sb.WriteString("Paket (dibayar koin, masuk kas bot):\n" + financeTierLines() + "\n")
		sb.WriteString("Pakai: .keuangan langganan <dasar|ahli|sultan> | .keuangan rekomendasi [aset]\n")
		sb.WriteString("Catatan: rekomendasi hanya bacaan data harga virtual, bukan jaminan untung.")
		if active {
			sb.WriteString("\nKetik .keuangan rekomendasi untuk laporan terbaru.")
		}
		return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
	}

	switch fields[0] {
	case "langganan", "beli", "subscribe":
		if len(fields) != 2 {
			return b.replyText(ctx, chat, evt, "Pakai: .keuangan langganan <dasar|ahli|sultan> (harga mulai "+fmt.Sprint(commands.MinFinancePrice)+" koin).")
		}
		tier, ok := commands.FindFinanceTier(fields[1])
		if !ok {
			return b.replyText(ctx, chat, evt, "Paket tidak dikenal. Pilihan: dasar, ahli, sultan.")
		}
		if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
			return err
		}
		durationMs := int64(tier.DurationDays) * 24 * int64(time.Hour/time.Millisecond)
		newSub, bal, err := b.finance.SubscribeFinance(id, tier.Code, tier.PriceCoins, durationMs, time.Now().UnixMilli())
		if err != nil {
			if errors.Is(err, db.ErrInsufficient) {
				coins, _ := b.wallet.Wallet(id)
				return b.replyText(ctx, chat, evt, fmt.Sprintf("Koin tidak cukup untuk paket %s (%d koin). Saldo kamu: %d koin.", tier.Name, tier.PriceCoins, coins))
			}
			return err
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("✅ Langganan %s aktif sampai %s (%d koin dibayar ke kas bot).\n🪙 Saldo sekarang: %d koin\nKetik .keuangan rekomendasi untuk laporan.", tier.Name, commands.FormatTimeWIB(newSub.ExpiresAt), tier.PriceCoins, bal))
	case "rekomendasi", "rekom", "saran":
		if !active {
			return b.replyText(ctx, chat, evt, financeUpsellText+financeTierLines()+"\nAktifkan: .keuangan langganan <paket>")
		}
		assetRaw := ""
		if len(fields) >= 2 {
			assetRaw = fields[1]
		}
		return b.replyText(ctx, chat, evt, b.financeRecommendationText(id, sub, assetRaw))
	default:
		return b.replyText(ctx, chat, evt, "Pakai: .keuangan [status|langganan <paket>|rekomendasi [aset]]")
	}
}

// financeRecommendationText membuat laporan rekomendasi dari riwayat
// harga. Pemilik langganan Ahli ke atas juga mendapat saran portofolio.
func (b *bot) financeRecommendationText(userID string, sub db.FinanceSub, assetRaw string) string {
	now := time.Now()
	b.recordMarketSnapshot(now)
	rank := commands.FinanceTierRank(sub.Tier)

	var quotes []commands.AssetQuote
	if code := strings.TrimSpace(assetRaw); code != "" {
		q, ok := commands.QuoteForAsset(code, now, b.marketSeeds())
		if !ok {
			return "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM."
		}
		quotes = []commands.AssetQuote{q}
	} else {
		quotes = commands.MarketQuotes(now, b.marketSeeds())
	}

	windowBuckets := int64(48) // 24 jam
	if rank >= 3 {
		windowBuckets = 48 * 7 // 7 hari untuk Sultan
	}
	since := commands.MarketBucket(now) - windowBuckets

	var sb strings.Builder
	sb.WriteString("🧭 *Rekomendasi Pengelola Keuangan*\n")
	for _, q := range quotes {
		a := b.analyzeAsset(q, since)
		sb.WriteString(fmt.Sprintf("- %s (%s): %d koin (beli %d / jual %d) | 30m %+.1f%%", q.Asset.Code, q.Asset.Name, q.Price, q.BuyPrice(), q.SellPrice(), a.Change30mPercent))
		if a.Has24h {
			sb.WriteString(fmt.Sprintf(" | 24j %+.1f%%", a.Change24hPercent))
		}
		sb.WriteString(fmt.Sprintf("\n  Rekomendasi: %s (skor %d). %s.\n", a.Recommendation, a.Score, a.Reason))
		if rank >= 3 && a.HighPrice > 0 {
			sb.WriteString(fmt.Sprintf("  Rentang historis: terendah %d / tertinggi %d koin.\n", a.LowPrice, a.HighPrice))
		}
	}

	if rank >= 2 {
		sb.WriteString("\n💼 *Saran portofoliomu:*\n")
		sb.WriteString(b.portfolioAdviceText(userID, quotes))
	}
	sb.WriteString("\nCatatan: harga aset virtual berubah tiap 30 menit; ini bacaan data, bukan jaminan untung. Keputusan beli/jual tetap pakai .beli/.jual.")
	return strings.TrimSpace(sb.String())
}

func (b *bot) analyzeAsset(q commands.AssetQuote, sinceBucket int64) commands.AssetAnalysis {
	var history []commands.PricePoint
	if b.priceHistory != nil {
		points, err := b.priceHistory.PriceHistory(q.Asset.Code, sinceBucket)
		if err != nil {
			logx.Warnf("riwayat harga %s: %v", q.Asset.Code, err)
		} else {
			for _, p := range points {
				price := p.Price
				if p.Bucket == commands.MarketBucket(time.Now()) {
					price = q.Price
				}
				history = append(history, commands.PricePoint{Bucket: p.Bucket, Price: price})
			}
		}
	}
	return commands.AnalyzeAsset(q, history)
}

// portfolioAdviceText memberi saran tahan/jual per aset yang dimiliki
// pengirim, berdasarkan untung/rugi dan posisi harga di rentangnya.
func (b *bot) portfolioAdviceText(userID string, quotes []commands.AssetQuote) string {
	if b.market == nil {
		return "Data portofolio belum tersedia."
	}
	holdings, err := b.market.GetHoldings(userID)
	if err != nil {
		logx.Warnf("portofolio saran: %v", err)
		return "Data portofolio tidak bisa dibaca saat ini."
	}
	if len(holdings) == 0 {
		return "Portofolio kosong. Cek harga dengan .pasar."
	}
	byCode := map[string]db.Holding{}
	for _, h := range holdings {
		byCode[h.Asset] = h
	}
	var sb strings.Builder
	for _, q := range quotes {
		h, ok := byCode[q.Asset.Code]
		if !ok {
			continue
		}
		val := h.Units * q.SellPrice()
		pnl := val - h.CostBasis
		pnlPct := 0.0
		if h.CostBasis > 0 {
			pnlPct = float64(pnl) * 100 / float64(h.CostBasis)
		}
		a := b.analyzeAsset(q, commands.MarketBucket(time.Now())-48)
		var advice string
		switch {
		case pnlPct >= 20 && a.PositionPercent >= 70:
			advice = "pertimbangkan jual sebagian untuk mengunci untung"
		case pnlPct <= -20 && a.PositionPercent <= 30:
			advice = "harga sedang rendah; pertimbangkan tahan/pantau, jangan panik jual"
		case pnl > 0:
			advice = "sedang untung; tahan dan pantau trennya"
		case pnl < 0:
			advice = "sedang rugi; pantau, pertimbangkan keluar bila tren memburuk"
		default:
			advice = "tahan dan pantau"
		}
		sb.WriteString(fmt.Sprintf("- %s: %d unit, nilai %d koin (%+.1f%%) — %s.\n", h.Asset, h.Units, val, pnlPct, advice))
	}
	return strings.TrimSpace(sb.String())
}

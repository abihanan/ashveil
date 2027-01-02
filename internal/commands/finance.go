package commands

import (
	"fmt"
	"math"
	"strings"
)

// MinFinancePrice adalah harga langganan keuangan termurah (koin).
const MinFinancePrice int64 = 1_000_000

// FinanceTier adalah paket langganan pengelola keuangan berbayar koin.
type FinanceTier struct {
	Code         string
	Name         string
	PriceCoins   int64
	DurationDays int
	Description  string
}

var financeTiers = []FinanceTier{
	{Code: "dasar", Name: "Dasar", PriceCoins: 1_000_000, DurationDays: 30, Description: "rekomendasi aset dan tren 24 jam"},
	{Code: "ahli", Name: "Ahli", PriceCoins: 2_500_000, DurationDays: 30, Description: "semua Dasar + saran untuk portofoliomu sendiri"},
	{Code: "sultan", Name: "Sultan", PriceCoins: 5_000_000, DurationDays: 30, Description: "semua Ahli + riwayat harga 7 hari dan rentang tertinggi/terendah"},
}

// FinanceTiers mengembalikan semua paket langganan dari yang termurah.
func FinanceTiers() []FinanceTier {
	out := make([]FinanceTier, len(financeTiers))
	copy(out, financeTiers)
	return out
}

// FindFinanceTier mencari paket dari kode atau nama umum.
func FindFinanceTier(raw string) (FinanceTier, bool) {
	code := strings.ToLower(strings.TrimSpace(raw))
	aliases := map[string]string{"basic": "dasar", "pro": "ahli", "premium": "sultan"}
	if mapped, ok := aliases[code]; ok {
		code = mapped
	}
	for _, t := range financeTiers {
		if t.Code == code {
			return t, true
		}
	}
	return FinanceTier{}, false
}

// FinanceTierRank memberi urutan paket; kode tak dikenal bernilai 0.
func FinanceTierRank(code string) int {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "dasar":
		return 1
	case "ahli":
		return 2
	case "sultan":
		return 3
	}
	return 0
}

// PricePoint adalah satu harga historis dalam satu bucket pasar.
type PricePoint struct {
	Bucket int64
	Price  int64
}

// AssetAnalysis adalah bacaan tren satu aset dari riwayat harga.
type AssetAnalysis struct {
	Asset             MarketAsset
	Price             int64
	Change30mPercent  float64
	Change24hPercent  float64
	Has24h            bool
	VolatilityPercent float64
	PositionPercent   float64
	HighPrice         int64
	LowPrice          int64
	Score             int
	Recommendation    string
	Reason            string
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func percentChange(now, before int64) float64 {
	if before <= 0 {
		return 0
	}
	return float64(now-before) * 100 / float64(before)
}

// AnalyzeAsset menilai satu aset dari posisi harga di rentangnya dan
// perubahan historis. Riwayat kosong berarti hanya tren 30 menit yang
// terbaca dari quote. Skor di atas 25 cenderung beli, di bawah -25
// cenderung jual/hindari, selain itu netral.
func AnalyzeAsset(q AssetQuote, history []PricePoint) AssetAnalysis {
	a := AssetAnalysis{Asset: q.Asset, Price: q.Price, HighPrice: q.Price, LowPrice: q.Price}
	a.Change30mPercent = percentChange(q.Price, q.PrevPrice)

	span := float64(q.Asset.MaxPrice - q.Asset.MinPrice)
	if span > 0 {
		a.PositionPercent = clampFloat(float64(q.Price-q.Asset.MinPrice)*100/span, 0, 100)
	}

	var change1h float64
	if len(history) >= 2 {
		// Perubahan dihitung dari bucket yang sebenarnya: 24 jam = 48
		// bucket, 1 jam = 2 bucket dari bucket sekarang. Quote tanpa
		// bucket memakai bucket titik riwayat terakhir sebagai acuan.
		curBucket := q.Bucket
		byBucket := make(map[int64]int64, len(history))
		for _, p := range history {
			byBucket[p.Bucket] = p.Price
			if p.Bucket > curBucket {
				curBucket = p.Bucket
			}
		}
		if p, ok := byBucket[curBucket-48]; ok {
			a.Has24h = true
			a.Change24hPercent = percentChange(q.Price, p)
		}
		if p, ok := byBucket[curBucket-2]; ok {
			change1h = percentChange(q.Price, p)
		}
		var sum float64
		for _, p := range history {
			sum += float64(p.Price)
			if p.Price > a.HighPrice {
				a.HighPrice = p.Price
			}
			if p.Price < a.LowPrice {
				a.LowPrice = p.Price
			}
		}
		mean := sum / float64(len(history))
		var variance float64
		for _, p := range history {
			d := float64(p.Price) - mean
			variance += d * d
		}
		if mean > 0 {
			a.VolatilityPercent = math.Sqrt(variance/float64(len(history))) * 100 / mean
		}
	}

	positionScore := 40 - a.PositionPercent*0.8
	score := positionScore + clampFloat(a.Change24hPercent, -20, 20) + clampFloat(change1h, -10, 10)*0.5
	a.Score = int(math.Round(clampFloat(score, -100, 100)))

	switch {
	case a.Score >= 25:
		a.Recommendation = "Cenderung beli"
	case a.Score <= -25:
		a.Recommendation = "Cenderung jual / hindari"
	default:
		a.Recommendation = "Netral, pantau dulu"
	}

	var posText string
	switch {
	case a.PositionPercent <= 30:
		posText = "harga sedang di sepertiga bawah rentangnya"
	case a.PositionPercent >= 70:
		posText = "harga sedang di sepertiga atas rentangnya"
	default:
		posText = "harga sedang di tengah rentangnya"
	}
	trendText := "tren 24 jam belum terbaca"
	if a.Has24h {
		trendText = fmt.Sprintf("tren 24 jam %+.1f%%", a.Change24hPercent)
	}
	a.Reason = fmt.Sprintf("%s; %s; volatilitas %.1f%%", posText, trendText, a.VolatilityPercent)
	return a
}

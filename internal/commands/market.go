package commands

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const MarketInterval = 30 * time.Minute

const (
	MarketBuySpreadPercent  = 5
	MarketSellSpreadPercent = 5
)

type MarketAsset struct {
	Code     string
	Name     string
	MinPrice int64
	MaxPrice int64
}

type AssetQuote struct {
	Asset     MarketAsset
	Bucket    int64
	Price     int64
	PrevPrice int64
}

// BuyPrice adalah harga beli setelah spread pasar.
func (q AssetQuote) BuyPrice() int64 {
	p := q.Price * (100 + MarketBuySpreadPercent) / 100
	if p < 1 {
		p = 1
	}
	return p
}

// SellPrice adalah harga jual setelah spread pasar.
func (q AssetQuote) SellPrice() int64 {
	p := q.Price * (100 - MarketSellSpreadPercent) / 100
	if p < 1 {
		p = 1
	}
	return p
}

var marketAssets = []MarketAsset{
	{Code: "ASH", Name: "Ashveil Coin", MinPrice: 50, MaxPrice: 180},
	{Code: "VEIL", Name: "Veil Tech", MinPrice: 120, MaxPrice: 450},
	{Code: "GOLD", Name: "Emas Virtual", MinPrice: 300, MaxPrice: 850},
	{Code: "SILV", Name: "Perak Virtual", MinPrice: 80, MaxPrice: 260},
	{Code: "OIL", Name: "Minyak Virtual", MinPrice: 180, MaxPrice: 650},
	{Code: "FOOD", Name: "Pangan Virtual", MinPrice: 40, MaxPrice: 140},
	{Code: "GEM", Name: "Permata Virtual", MinPrice: 500, MaxPrice: 1500},
}

// MarketBucket adalah indeks periode harga sekarang (tiap MarketInterval).
func MarketBucket(now time.Time) int64 {
	return now.Unix() / int64(MarketInterval.Seconds())
}

func FindMarketAsset(raw string) (MarketAsset, bool) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	for _, a := range marketAssets {
		if a.Code == code {
			return a, true
		}
	}
	return MarketAsset{}, false
}

// SeedFunc menyediakan seed acak tersimpan per (aset, bucket).
type SeedFunc func(asset string, bucket int64) int64

func assetPriceAtBucket(a MarketAsset, bucket int64, seed int64) int64 {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", a.Code, bucket)))
	n := binary.BigEndian.Uint64(sum[:8]) ^ uint64(seed)
	span := uint64(a.MaxPrice - a.MinPrice + 1)
	return a.MinPrice + int64(n%span)
}

func seedFor(seeds []SeedFunc, asset string, bucket int64) int64 {
	if len(seeds) > 0 && seeds[0] != nil {
		return seeds[0](asset, bucket)
	}
	return 0
}

func MarketQuotes(now time.Time, seeds ...SeedFunc) []AssetQuote {
	bucket := MarketBucket(now)
	out := make([]AssetQuote, 0, len(marketAssets))
	for _, a := range marketAssets {
		out = append(out, AssetQuote{
			Asset:     a,
			Bucket:    bucket,
			Price:     assetPriceAtBucket(a, bucket, seedFor(seeds, a.Code, bucket)),
			PrevPrice: assetPriceAtBucket(a, bucket-1, seedFor(seeds, a.Code, bucket-1)),
		})
	}
	return out
}

func QuoteForAsset(code string, now time.Time, seeds ...SeedFunc) (AssetQuote, bool) {
	a, ok := FindMarketAsset(code)
	if !ok {
		return AssetQuote{}, false
	}
	bucket := MarketBucket(now)
	return AssetQuote{
		Asset:     a,
		Bucket:    bucket,
		Price:     assetPriceAtBucket(a, bucket, seedFor(seeds, a.Code, bucket)),
		PrevPrice: assetPriceAtBucket(a, bucket-1, seedFor(seeds, a.Code, bucket-1)),
	}, true
}

func NextMarketUpdate(now time.Time) time.Duration {
	sec := int64(MarketInterval.Seconds())
	rem := sec - (now.Unix() % sec)
	return time.Duration(rem) * time.Second
}

// IsMarketOpen mengembalikan true jika pasar buka pada waktu WIB sekarang.
// Pasar buka Senin-Jumat 09:00-16:00 WIB, tutup hari Sabtu-Minggu.
func IsMarketOpen(now time.Time) bool {
	wib := time.FixedZone("WIB", 7*3600)
	t := now.In(wib)
	
	// Tutup hari Sabtu (6) dan Minggu (0)
	dow := t.Weekday()
	if dow == time.Saturday || dow == time.Sunday {
		return false
	}
	
	// Tutup sebelum jam 09:00 dan sesudah 16:00 WIB
	hour := t.Hour()
	return hour >= MarketHoursStart && hour < MarketHoursEnd
}

// ApplyTransactionFee menghitung biaya transaksi (buy atau sell).
func ApplyTransactionFee(amount int64, isBuy bool) (fee, net int64) {
	var percent int64
	if isBuy {
		percent = MarketBuyFeePercent
	} else {
		percent = MarketSellFeePercent
	}
	fee = amount * percent / 100
	if fee < 1 && amount > 0 {
		fee = 1
	}
	net = amount - fee
	return fee, net
}

// DividendForProfit menghitung bonus dividend untuk profit holding >7 hari.
func DividendForProfit(profit int64, boughtAtUnix int64) int64 {
	if profit <= 0 || boughtAtUnix <= 0 {
		return 0
	}
	bought := time.Unix(boughtAtUnix, 0)
	holdDays := int(time.Since(bought).Hours() / 24)
	if holdDays < MinHoldingDaysForDividend {
		return 0
	}
	return profit * DividendPercent / 100
}

package commands

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const MarketInterval = 30 * time.Minute

type MarketAsset struct {
	Code     string
	Name     string
	MinPrice int64
	MaxPrice int64
}

type AssetQuote struct {
	Asset     MarketAsset
	Price     int64
	PrevPrice int64
}

var marketAssets = []MarketAsset{
	{Code: "ASH", Name: "Ashveil Coin", MinPrice: 50, MaxPrice: 180},
	{Code: "VEIL", Name: "Veil Tech", MinPrice: 120, MaxPrice: 450},
	{Code: "GOLD", Name: "Emas Virtual", MinPrice: 300, MaxPrice: 850},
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

func assetPriceAtBucket(a MarketAsset, bucket int64) int64 {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", a.Code, bucket)))
	n := binary.BigEndian.Uint64(sum[:8])
	span := uint64(a.MaxPrice - a.MinPrice + 1)
	return a.MinPrice + int64(n%span)
}

func MarketQuotes(now time.Time) []AssetQuote {
	bucket := now.Unix() / int64(MarketInterval.Seconds())
	out := make([]AssetQuote, 0, len(marketAssets))
	for _, a := range marketAssets {
		out = append(out, AssetQuote{
			Asset:     a,
			Price:     assetPriceAtBucket(a, bucket),
			PrevPrice: assetPriceAtBucket(a, bucket-1),
		})
	}
	return out
}

func QuoteForAsset(code string, now time.Time) (AssetQuote, bool) {
	a, ok := FindMarketAsset(code)
	if !ok {
		return AssetQuote{}, false
	}
	bucket := now.Unix() / int64(MarketInterval.Seconds())
	return AssetQuote{
		Asset:     a,
		Price:     assetPriceAtBucket(a, bucket),
		PrevPrice: assetPriceAtBucket(a, bucket-1),
	}, true
}

func NextMarketUpdate(now time.Time) time.Duration {
	sec := int64(MarketInterval.Seconds())
	rem := sec - (now.Unix() % sec)
	return time.Duration(rem) * time.Second
}

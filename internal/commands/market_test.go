package commands

import (
	"testing"
	"time"
)

func TestMarketQuotesDeterministicAndInRange(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	q1 := MarketQuotes(now)
	q2 := MarketQuotes(now.Add(5 * time.Minute))
	if len(q1) != 3 {
		t.Fatalf("len(quotes) = %d, mau 3", len(q1))
	}
	for i := range q1 {
		if q1[i].Price < q1[i].Asset.MinPrice || q1[i].Price > q1[i].Asset.MaxPrice {
			t.Errorf("%s harga %d di luar rentang [%d, %d]", q1[i].Asset.Code, q1[i].Price, q1[i].Asset.MinPrice, q1[i].Asset.MaxPrice)
		}
		if q1[i].Price != q2[i].Price {
			t.Errorf("%s harga berubah di bucket yang sama: %d vs %d", q1[i].Asset.Code, q1[i].Price, q2[i].Price)
		}
	}
	if _, ok := FindMarketAsset("ash"); !ok {
		t.Error("FindMarketAsset('ash') seharusnya ketemu")
	}
	if _, ok := FindMarketAsset("TIDAKADA"); ok {
		t.Error("FindMarketAsset('TIDAKADA') seharusnya tidak ketemu")
	}
}

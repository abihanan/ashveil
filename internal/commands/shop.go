package commands

import (
	"strings"
	"time"
)

type ShopItem struct {
	Code        string
	Name        string
	Description string
	Price       int64
	Duration    time.Duration // 0 = permanen
}

var shopCatalog = []ShopItem{
	{Code: "PERISAI", Name: "🛡️ Perisai Anti-Rampok", Description: "Lindungi saldo dari .rampok selama 24 jam.", Price: 150, Duration: 24 * time.Hour},
	{Code: "VIP", Name: "🌟 VIP", Description: "Gelar permanen di .profile.", Price: 500, Duration: 0},
	{Code: "SULTAN", Name: "👑 Sultan", Description: "Gelar permanen di .profile.", Price: 2000, Duration: 0},
	{Code: "LEGENDA", Name: "🐉 Legenda", Description: "Gelar tertinggi permanen di .profile.", Price: 5000, Duration: 0},
}

func ShopItems() []ShopItem {
	out := make([]ShopItem, len(shopCatalog))
	copy(out, shopCatalog)
	return out
}

func FindShopItem(raw string) (ShopItem, bool) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	for _, it := range shopCatalog {
		if it.Code == code {
			return it, true
		}
	}
	return ShopItem{}, false
}

// HighestBadge mengembalikan nama gelar tertinggi yang dimiliki pengguna.
func HighestBadge(items map[string]int64) string {
	for _, code := range []string{"LEGENDA", "SULTAN", "VIP"} {
		if _, ok := items[code]; ok {
			if it, found := FindShopItem(code); found {
				return it.Name
			}
		}
	}
	return ""
}

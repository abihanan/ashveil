package commands

import "testing"

func TestShopCatalogAndBadge(t *testing.T) {
	if len(ShopItems()) != 4 {
		t.Fatalf("len(ShopItems) = %d, mau 4", len(ShopItems()))
	}
	if it, ok := FindShopItem("perisai"); !ok || it.Price != 150 || it.Duration == 0 {
		t.Errorf("FindShopItem('perisai') = %+v ok=%v", it, ok)
	}
	if _, ok := FindShopItem("TIDAKADA"); ok {
		t.Error("FindShopItem('TIDAKADA') seharusnya false")
	}

	if got := HighestBadge(map[string]int64{"VIP": 0, "SULTAN": 0}); got != "👑 Sultan" {
		t.Errorf("HighestBadge = %q, mau '👑 Sultan'", got)
	}
	if got := HighestBadge(map[string]int64{"PERISAI": 9999}); got != "" {
		t.Errorf("HighestBadge tanpa gelar = %q, mau kosong", got)
	}
}

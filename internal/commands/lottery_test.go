package commands

import "testing"

func TestLotteryLifecycle(t *testing.T) {
	m := NewLotteryManager()
	m.pick = func(n int) int { return n - 1 } // pilih tiket terakhir

	res := m.Open("g1", "u1", "Abi", 100)
	if !res.OK {
		t.Fatalf("Open gagal: %s", res.Text)
	}
	if price, ok := m.TicketPrice("g1"); !ok || price != 100 {
		t.Fatalf("TicketPrice = %d ok=%v", price, ok)
	}
	if res := m.Draw("g1", "u1"); res.OK {
		t.Error("Draw dengan 1 peserta seharusnya gagal")
	}

	res = m.Join("g1", "u2", "Budi", 2)
	if !res.OK {
		t.Fatalf("Join gagal: %s", res.Text)
	}
	if res := m.Draw("g1", "u2"); res.OK {
		t.Error("Draw bukan host seharusnya gagal")
	}

	res = m.Draw("g1", "u1")
	if !res.OK || res.HouseFee != 15 || len(res.Credits) != 1 || res.Credits[0].ID != "u2" || res.Credits[0].Amount != 285 {
		t.Fatalf("Draw = %+v", res)
	}
	if _, ok := m.Status("g1"); ok {
		t.Error("room harus sudah terhapus setelah Draw")
	}
}

func TestLotteryCancelRefund(t *testing.T) {
	m := NewLotteryManager()
	_ = m.Open("g1", "u1", "Abi", 50)
	_ = m.Join("g1", "u2", "Budi", 3)

	res := m.Cancel("g1", "u1")
	if !res.OK || len(res.Credits) != 2 {
		t.Fatalf("Cancel = %+v", res)
	}
	if res.Credits[0].Amount != 50 || res.Credits[1].Amount != 150 {
		t.Errorf("refunds = %+v, mau 50 dan 150", res.Credits)
	}
}

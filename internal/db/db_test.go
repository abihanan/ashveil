package db

import (
	"errors"
	"path/filepath"
	"testing"
)

func openTest(t *testing.T) *DB {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestReminders(t *testing.T) {
	d := openTest(t)

	if err := d.AddReminder("628111@s.whatsapp.net", 1000, "minum air"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddReminder("120@g.us", 5000, "rapat"); err != nil {
		t.Fatal(err)
	}
	due, err := d.DueReminders(2000)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].Message != "minum air" {
		t.Fatalf("due = %+v", due)
	}
	if err := d.DeleteReminder(due[0].ID); err != nil {
		t.Fatal(err)
	}
	due, err = d.DueReminders(2000)
	if err != nil || len(due) != 0 {
		t.Fatalf("setelah hapus due = %+v, err = %v", due, err)
	}
}

func TestAFK(t *testing.T) {
	d := openTest(t)
	if _, ok, err := d.GetAFK("u1"); err != nil || ok {
		t.Fatalf("awal: ok=%v err=%v", ok, err)
	}
	if err := d.SetAFK("u1", 100, "tidur"); err != nil {
		t.Fatal(err)
	}
	a, ok, err := d.GetAFK("u1")
	if err != nil || !ok || a.Reason != "tidur" || a.Since != 100 {
		t.Fatalf("afk = %+v ok=%v err=%v", a, ok, err)
	}
	if err := d.ClearAFK("u1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.GetAFK("u1"); ok {
		t.Fatal("harus terhapus")
	}
}

func TestMediaAndSettings(t *testing.T) {
	d := openTest(t)
	if err := d.AddMedia("menu", "image", "media/menu.jpg"); err != nil {
		t.Fatal(err)
	}
	m, ok, err := d.GetMedia("menu")
	if err != nil || !ok || m.Kind != "image" || m.Path != "media/menu.jpg" {
		t.Fatalf("media = %+v ok=%v err=%v", m, ok, err)
	}
	list, err := d.ListMedia()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if err := d.DeleteMedia("menu"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.GetMedia("menu"); ok {
		t.Fatal("media harus terhapus")
	}

	if err := d.SetGroupSetting("g1", "game", false); err != nil {
		t.Fatal(err)
	}
	on, err := d.IsGroupCategoryEnabled("g1", "game")
	if err != nil || on {
		t.Fatalf("game = %v err=%v, mau false", on, err)
	}
	on, err = d.IsGroupCategoryEnabled("g1", "media")
	if err != nil || !on {
		t.Fatalf("media default = %v err=%v, mau true", on, err)
	}
	if err := d.SetSetting("mode", "self"); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.GetSetting("mode"); v != "self" {
		t.Fatalf("mode = %q", v)
	}
}

func TestWalletDailyAndTransfer(t *testing.T) {
	d := openTest(t)
	ok, coins, err := d.DailyClaim("a", "2026-12-29", 100)
	if err != nil || !ok || coins != 100 {
		t.Fatalf("daily pertama = %v, %d, %v", ok, coins, err)
	}
	ok, coins, err = d.DailyClaim("a", "2026-12-29", 100)
	if err != nil || ok || coins != 100 {
		t.Fatalf("daily kedua = %v, %d, %v", ok, coins, err)
	}
	ok, coins, err = d.DailyClaim("a", "2026-12-30", 100)
	if err != nil || !ok || coins != 200 {
		t.Fatalf("daily besok = %v, %d, %v", ok, coins, err)
	}

	if err := d.TransferCoins("a", "b", 150); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Wallet("a"); got != 50 {
		t.Errorf("saldo a = %d", got)
	}
	if got, _ := d.Wallet("b"); got != 150 {
		t.Errorf("saldo b = %d", got)
	}
	if err := d.TransferCoins("a", "b", 100); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("transfer kurang = %v", err)
	}
	if got, _ := d.Wallet("a"); got != 50 {
		t.Errorf("saldo a berubah setelah gagal: %d", got)
	}
	if got, _ := d.Wallet("b"); got != 150 {
		t.Errorf("saldo b berubah setelah gagal: %d", got)
	}
	if err := d.TransferCoins("a", "a", 10); err == nil {
		t.Error("transfer ke diri sendiri harus ditolak")
	}
	if err := d.TransferCoins("a", "b", 0); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("jumlah 0 = %v", err)
	}
	if err := d.TransferCoins("a", "b", -5); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("jumlah negatif = %v", err)
	}

	if err := d.AddCoins("c", 300); err != nil {
		t.Fatal(err)
	}
	top, err := d.TopWallets(2)
	if err != nil || len(top) != 2 || top[0].UserID != "c" || top[1].UserID != "b" {
		t.Fatalf("top = %+v err=%v", top, err)
	}
}

func TestDebitCoins(t *testing.T) {
	d := openTest(t)
	if err := d.DebitCoins("a", 10); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("debit tanpa saldo = %v", err)
	}
	if err := d.AddCoins("a", 100); err != nil {
		t.Fatal(err)
	}
	if err := d.DebitCoins("a", 40); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Wallet("a"); got != 60 {
		t.Errorf("saldo setelah debit = %d, mau 60", got)
	}
	if err := d.DebitCoins("a", 61); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("debit melebihi saldo = %v", err)
	}
	if got, _ := d.Wallet("a"); got != 60 {
		t.Errorf("saldo berubah setelah debit gagal = %d", got)
	}
	if err := d.DebitCoins("a", 0); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("debit 0 = %v", err)
	}
	if err := d.DebitCoins("a", -5); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("debit negatif = %v", err)
	}
}

func TestUserStatsAndRank(t *testing.T) {
	d := openTest(t)
	if err := d.AddCoins("a", 50); err != nil {
		t.Fatal(err)
	}
	if err := d.AddCoins("b", 200); err != nil {
		t.Fatal(err)
	}
	if err := d.AddCoins("c", 100); err != nil {
		t.Fatal(err)
	}
	rank, total, err := d.WalletRank("c")
	if err != nil || rank != 2 || total != 3 {
		t.Fatalf("rank c = %d/%d err=%v, mau 2/3", rank, total, err)
	}
	rank, total, err = d.WalletRank("baru")
	if err != nil || rank != 4 || total != 3 {
		t.Fatalf("rank baru = %d/%d err=%v, mau 4/3", rank, total, err)
	}

	if err := d.RecordGameResult("a", true); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordGameResult("a", true); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordGameResult("a", false); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordBetResult("a", true); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordBetResult("a", false); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordBetResult("a", false); err != nil {
		t.Fatal(err)
	}
	s, err := d.GetUserStats("a")
	if err != nil {
		t.Fatal(err)
	}
	if s.GameWin != 2 || s.GameLoss != 1 || s.BetWin != 1 || s.BetLoss != 2 {
		t.Errorf("stats = %+v", s)
	}
	s, err = d.GetUserStats("kosong")
	if err != nil || s.GameWin != 0 || s.BetLoss != 0 {
		t.Errorf("stats kosong = %+v err=%v", s, err)
	}
}

func TestRedeemCode(t *testing.T) {
	d := openTest(t)
	if err := d.CreateRedeemCode("K", 0, 1, 1); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("koin 0 = %v", err)
	}
	if err := d.CreateRedeemCode("K", 100, 0, 1); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("max pakai 0 = %v", err)
	}
	if err := d.CreateRedeemCode("ASHVEIL-AAAA", 100, 2, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := d.RedeemCode("TIDAK-ADA", "a", 2000); !errors.Is(err, ErrRedeemNotFound) {
		t.Errorf("kode tak dikenal = %v", err)
	}
	coins, err := d.RedeemCode("ASHVEIL-AAAA", "a", 2000)
	if err != nil || coins != 100 {
		t.Fatalf("redeem a = %d err=%v", coins, err)
	}
	if got, _ := d.Wallet("a"); got != 100 {
		t.Errorf("saldo a = %d", got)
	}
	if _, err := d.RedeemCode("ASHVEIL-AAAA", "a", 2001); !errors.Is(err, ErrRedeemAlreadyUsed) {
		t.Errorf("redeem ulang pengguna sama = %v", err)
	}
	if _, err := d.RedeemCode("ASHVEIL-AAAA", "b", 2002); err != nil {
		t.Errorf("redeem b = %v", err)
	}
	if _, err := d.RedeemCode("ASHVEIL-AAAA", "c", 2003); !errors.Is(err, ErrRedeemExhausted) {
		t.Errorf("redeem c saat habis = %v", err)
	}
	if got, _ := d.Wallet("c"); got != 0 {
		t.Errorf("saldo c harus tetap 0, dapat %d", got)
	}

	list, err := d.ListRedeemCodes()
	if err != nil || len(list) != 1 || list[0].Code != "ASHVEIL-AAAA" || list[0].UsedCount != 2 || list[0].MaxUses != 2 {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	if ok, err := d.DeleteRedeemCode("TIDAK-ADA"); err != nil || ok {
		t.Errorf("hapus kode tak ada = %v err=%v", ok, err)
	}
	if ok, err := d.DeleteRedeemCode("ASHVEIL-AAAA"); err != nil || !ok {
		t.Errorf("hapus kode = %v err=%v", ok, err)
	}
	if list, _ := d.ListRedeemCodes(); len(list) != 0 {
		t.Errorf("list setelah hapus = %+v", list)
	}
	if _, err := d.RedeemCode("ASHVEIL-AAAA", "d", 2004); !errors.Is(err, ErrRedeemNotFound) {
		t.Errorf("redeem setelah hapus = %v", err)
	}
}

func TestAIProfile(t *testing.T) {
	d := openTest(t)
	if _, ok, err := d.GetAIProfile("a"); err != nil || ok {
		t.Fatalf("profil awal ok=%v err=%v", ok, err)
	}
	p := AIProfile{UserID: "a", Nickname: "Abi", Preferences: "suka kopi", Notes: "anak teknik", UpdatedAt: 123}
	if err := d.SaveAIProfile(p); err != nil {
		t.Fatal(err)
	}
	got, ok, err := d.GetAIProfile("a")
	if err != nil || !ok || got != p {
		t.Fatalf("profil = %+v ok=%v err=%v", got, ok, err)
	}
	p.Nickname = "Abi2"
	p.Notes = ""
	if err := d.SaveAIProfile(p); err != nil {
		t.Fatal(err)
	}
	got, _, _ = d.GetAIProfile("a")
	if got.Nickname != "Abi2" || got.Notes != "" || got.Preferences != "suka kopi" {
		t.Errorf("profil update = %+v", got)
	}
	if err := d.DeleteAIProfile("a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := d.GetAIProfile("a"); ok {
		t.Error("profil harus terhapus")
	}
}

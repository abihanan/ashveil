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

	// Mode isi grup tersimpan terpisah dari saklar kategori.
	if v, err := d.GetGroupMode("g1"); err != nil || v != "" {
		t.Fatalf("mode awal = %q err=%v, mau kosong", v, err)
	}
	if err := d.SetGroupMode("g1", "minecraft"); err != nil {
		t.Fatal(err)
	}
	if v, err := d.GetGroupMode("g1"); err != nil || v != "minecraft" {
		t.Fatalf("mode = %q err=%v, mau minecraft", v, err)
	}
	if on, err := d.IsGroupCategoryEnabled("g1", "game"); err != nil || on {
		t.Fatalf("mode tidak boleh mengubah saklar game: on=%v err=%v", on, err)
	}
	if err := d.SetGroupSetting("g1", "ai", false); err != nil {
		t.Fatal(err)
	}
	if v, err := d.GetGroupMode("g1"); err != nil || v != "minecraft" {
		t.Fatalf("saklar kategori tidak boleh menimpa mode: %q err=%v", v, err)
	}
	if err := d.SetGroupMode("g1", "universal"); err != nil {
		t.Fatal(err)
	}
	if v, err := d.GetGroupMode("g1"); err != nil || v != "universal" {
		t.Fatalf("mode ganti = %q err=%v", v, err)
	}
}

func TestDailyStreakBonusAndReset(t *testing.T) {
	d := openTest(t)
	res, err := d.DailyClaim("s", "2026-12-29", 75, 5, 2)
	if err != nil || !res.Claimed || res.Streak != 1 || res.Reward != 75 || res.Reset {
		t.Fatalf("hari 1 = %+v, %v", res, err)
	}
	res, err = d.DailyClaim("s", "2026-12-30", 75, 5, 2)
	if err != nil || !res.Claimed || res.Streak != 2 || res.Reward != 80 {
		t.Fatalf("hari 2 = %+v, %v", res, err)
	}
	res, err = d.DailyClaim("s", "2026-12-31", 75, 5, 2)
	if err != nil || !res.Claimed || res.Streak != 3 || res.Reward != 85 {
		t.Fatalf("hari 3 = %+v, %v", res, err)
	}
	res, err = d.DailyClaim("s", "2027-01-01", 75, 5, 2)
	if err != nil || !res.Claimed || res.Streak != 4 || res.Reward != 85 {
		t.Fatalf("hari 4 cap bonus = %+v, %v", res, err)
	}
	res, err = d.DailyClaim("s", "2027-01-03", 75, 5, 2)
	if err != nil || !res.Claimed || res.Streak != 1 || res.Reward != 75 || !res.Reset {
		t.Fatalf("setelah bolos = %+v, %v", res, err)
	}
}

func TestWalletDailyAndTransfer(t *testing.T) {
	d := openTest(t)
	res, err := d.DailyClaim("a", "2026-12-29", 100, 0, 0)
	if err != nil || !res.Claimed || res.Coins != 100 {
		t.Fatalf("daily pertama = %+v, %v", res, err)
	}
	res, err = d.DailyClaim("a", "2026-12-29", 100, 0, 0)
	if err != nil || res.Claimed || res.Coins != 100 {
		t.Fatalf("daily kedua = %+v, %v", res, err)
	}
	res, err = d.DailyClaim("a", "2026-12-30", 100, 0, 0)
	if err != nil || !res.Claimed || res.Coins != 200 {
		t.Fatalf("daily besok = %+v, %v", res, err)
	}

	if err := d.TransferCoins("a", "b", 150, 0); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Wallet("a"); got != 50 {
		t.Errorf("saldo a = %d", got)
	}
	if got, _ := d.Wallet("b"); got != 150 {
		t.Errorf("saldo b = %d", got)
	}
	if err := d.TransferCoins("a", "b", 100, 0); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("transfer kurang = %v", err)
	}
	if got, _ := d.Wallet("a"); got != 50 {
		t.Errorf("saldo a berubah setelah gagal: %d", got)
	}
	if got, _ := d.Wallet("b"); got != 150 {
		t.Errorf("saldo b berubah setelah gagal: %d", got)
	}
	if err := d.TransferCoins("a", "a", 10, 0); err == nil {
		t.Error("transfer ke diri sendiri harus ditolak")
	}
	if err := d.TransferCoins("a", "b", 0, 0); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("jumlah 0 = %v", err)
	}
	if err := d.TransferCoins("a", "b", -5, 0); !errors.Is(err, ErrInvalidAmount) {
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

func TestBotPoolAndLoan(t *testing.T) {
	d := openTest(t)
	if pool, err := d.BotPool(); err != nil || pool != 0 {
		t.Fatalf("pool awal = %d err=%v", pool, err)
	}
	if err := d.AddBotPool(0); !errors.Is(err, ErrInvalidAmount) {
		t.Errorf("AddBotPool 0 = %v", err)
	}
	if err := d.AddBotPool(500); err != nil {
		t.Fatal(err)
	}
	if pool, _ := d.BotPool(); pool != 500 {
		t.Fatalf("pool = %d, mau 500", pool)
	}

	if _, err := d.BorrowCoins("u1", 600, 660, 1000, 2000); !errors.Is(err, ErrPoolInsufficient) {
		t.Errorf("pinjam melebihi kas = %v", err)
	}
	bal, err := d.BorrowCoins("u1", 200, 220, 1000, 2000)
	if err != nil || bal != 200 {
		t.Fatalf("BorrowCoins = %d err=%v", bal, err)
	}
	if pool, _ := d.BotPool(); pool != 300 {
		t.Errorf("pool setelah pinjam = %d, mau 300", pool)
	}
	if _, err := d.BorrowCoins("u1", 50, 55, 1000, 2000); !errors.Is(err, ErrLoanActive) {
		t.Errorf("pinjam ganda = %v", err)
	}

	loan, ok, err := d.GetLoan("u1")
	if err != nil || !ok || loan.Principal != 200 || loan.TotalDue != 220 || loan.Paid != 0 || loan.DueAt != 2000 {
		t.Fatalf("GetLoan = %+v ok=%v err=%v", loan, ok, err)
	}

	// Cicil 100
	paidNow, rem, bal, err := d.RepayLoan("u1", 100)
	if err != nil || paidNow != 100 || rem != 120 || bal != 100 {
		t.Fatalf("RepayLoan cicil = paid=%d rem=%d bal=%d err=%v", paidNow, rem, bal, err)
	}
	if pool, _ := d.BotPool(); pool != 400 {
		t.Errorf("pool setelah cicil = %d, mau 400", pool)
	}

	// Coba lunas tapi saldo kurang (saldo 100, sisa 120)
	if _, _, _, err := d.RepayLoan("u1", 0); !errors.Is(err, ErrInsufficient) {
		t.Errorf("lunas saldo kurang = %v", err)
	}

	// Tambah saldo lalu lunasi penuh
	_ = d.AddCoins("u1", 50)
	paidNow, rem, bal, err = d.RepayLoan("u1", 0)
	if err != nil || paidNow != 120 || rem != 0 || bal != 30 {
		t.Fatalf("RepayLoan lunas = paid=%d rem=%d bal=%d err=%v", paidNow, rem, bal, err)
	}
	if pool, _ := d.BotPool(); pool != 520 {
		t.Errorf("pool setelah lunas = %d, mau 520", pool)
	}
	if _, ok, _ := d.GetLoan("u1"); ok {
		t.Error("pinjaman harus sudah terhapus setelah lunas")
	}
	if _, _, _, err := d.RepayLoan("u1", 10); !errors.Is(err, ErrLoanNotFound) {
		t.Errorf("bayar saat tidak ada pinjaman = %v", err)
	}
}

func TestInvestment(t *testing.T) {
	d := openTest(t)
	_ = d.AddCoins("u1", 500)

	bal, err := d.CreateInvestment("u1", 200, 14, 1000, 5000)
	if err != nil || bal != 300 {
		t.Fatalf("CreateInvestment = %d err=%v", bal, err)
	}
	if pool, _ := d.BotPool(); pool != 200 {
		t.Errorf("pool setelah invest = %d, mau 200", pool)
	}
	if _, err := d.CreateInvestment("u1", 50, 2, 1000, 5000); !errors.Is(err, ErrInvestActive) {
		t.Errorf("invest ganda = %v", err)
	}

	// Tarik sebelum jatuh tempo -> hanya pokok 200
	p, prof, bal, matured, err := d.WithdrawInvestment("u1", 2000)
	if err != nil || p != 200 || prof != 0 || bal != 500 || matured {
		t.Fatalf("Withdraw early = p=%d prof=%d bal=%d matured=%v err=%v", p, prof, bal, matured, err)
	}
	if pool, _ := d.BotPool(); pool != 0 {
		t.Errorf("pool setelah tarik awal = %d, mau 0", pool)
	}

	// Investasi kedua, kas bot ada profit 50 dari judi, lalu tarik saat jatuh tempo
	_ = d.AddBotPool(50)
	if _, err := d.CreateInvestment("u1", 200, 14, 1000, 5000); err != nil {
		t.Fatal(err)
	}
	p, prof, bal, matured, err = d.WithdrawInvestment("u1", 5000)
	if err != nil || p != 200 || prof != 14 || bal != 514 || !matured {
		t.Fatalf("Withdraw mature = p=%d prof=%d bal=%d matured=%v err=%v", p, prof, bal, matured, err)
	}
	if pool, _ := d.BotPool(); pool != 36 {
		t.Errorf("pool sisa = %d, mau 36", pool)
	}
	if _, _, _, _, err := d.WithdrawInvestment("u1", 6000); !errors.Is(err, ErrInvestNotFound) {
		t.Errorf("tarik tanpa investasi = %v", err)
	}
}

func TestMarketHoldings(t *testing.T) {
	d := openTest(t)
	_ = d.AddCoins("u1", 1000)

	if _, err := d.BuyAsset("u1", "ASH", 20, 2000); !errors.Is(err, ErrInsufficient) {
		t.Errorf("beli melebihi saldo = %v", err)
	}
	bal, err := d.BuyAsset("u1", "ASH", 5, 500)
	if err != nil || bal != 500 {
		t.Fatalf("BuyAsset 1 = %d err=%v", bal, err)
	}
	bal, err = d.BuyAsset("u1", "ASH", 5, 400)
	if err != nil || bal != 100 {
		t.Fatalf("BuyAsset 2 = %d err=%v", bal, err)
	}
	hs, err := d.GetHoldings("u1")
	if err != nil || len(hs) != 1 || hs[0].Units != 10 || hs[0].CostBasis != 900 {
		t.Fatalf("GetHoldings = %+v err=%v", hs, err)
	}

	if _, _, _, err := d.SellAsset("u1", "ASH", 11, 120, 0); !errors.Is(err, ErrInsufficientAsset) {
		t.Errorf("jual melebihi unit = %v", err)
	}
	proc, prof, bal, err := d.SellAsset("u1", "ASH", 4, 120, 0)
	if err != nil || proc != 480 || prof != 120 || bal != 580 {
		t.Fatalf("SellAsset sebagian = proc=%d prof=%d bal=%d err=%v", proc, prof, bal, err)
	}
	if _, _, _, err := d.SellAsset("u1", "ASH", 6, 100, 0); !errors.Is(err, ErrPoolInsufficient) {
		t.Errorf("jual saat kas kurang = %v", err)
	}
	if err := d.AddBotPool(500); err != nil {
		t.Fatal(err)
	}
	proc, prof, bal, err = d.SellAsset("u1", "ASH", 6, 100, 0)
	if err != nil || proc != 600 || prof != 60 || bal != 1180 {
		t.Fatalf("SellAsset semua = proc=%d prof=%d bal=%d err=%v", proc, prof, bal, err)
	}
	if hs, _ := d.GetHoldings("u1"); len(hs) != 0 {
		t.Errorf("holdings setelah jual semua = %+v", hs)
	}
}

func TestRobPenaltyToPool(t *testing.T) {
	d := openTest(t)
	_ = d.AddCoins("a", 100)
	if _, err := d.RobPenaltyToPool("a", 150); !errors.Is(err, ErrInsufficient) {
		t.Errorf("denda melebihi saldo = %v", err)
	}
	bal, err := d.RobPenaltyToPool("a", 40)
	if err != nil || bal != 60 {
		t.Fatalf("RobPenaltyToPool = %d err=%v", bal, err)
	}
	if pool, _ := d.BotPool(); pool != 40 {
		t.Errorf("pool setelah denda = %d, mau 40", pool)
	}
}

func TestDailyMissions(t *testing.T) {
	d := openTest(t)
	specs := map[string]MissionReward{
		"daily": {Target: 1, Reward: 30},
		"game":  {Target: 2, Reward: 50},
	}
	_ = d.IncrementMission("u1", "2026-12-29", "daily")
	_ = d.IncrementMission("u1", "2026-12-29", "game")

	m, err := d.GetMissions("u1", "2026-12-29")
	if err != nil || m["daily"].Progress != 1 || m["game"].Progress != 1 {
		t.Fatalf("GetMissions = %+v err=%v", m, err)
	}

	claimed, reward, bal, err := d.ClaimMissions("u1", "2026-12-29", specs)
	if err != nil || len(claimed) != 1 || claimed[0] != "daily" || reward != 30 || bal != 30 {
		t.Fatalf("ClaimMissions 1 = claimed=%v reward=%d bal=%d err=%v", claimed, reward, bal, err)
	}

	// Klaim ulang tidak memberi hadiah lagi
	claimed, reward, _, err = d.ClaimMissions("u1", "2026-12-29", specs)
	if err != nil || len(claimed) != 0 || reward != 0 {
		t.Fatalf("ClaimMissions ulang = claimed=%v reward=%d err=%v", claimed, reward, err)
	}

	// Selesaikan misi game
	_ = d.IncrementMission("u1", "2026-12-29", "game")
	claimed, reward, bal, err = d.ClaimMissions("u1", "2026-12-29", specs)
	if err != nil || len(claimed) != 1 || claimed[0] != "game" || reward != 50 || bal != 80 {
		t.Fatalf("ClaimMissions 2 = claimed=%v reward=%d bal=%d err=%v", claimed, reward, bal, err)
	}
}

func TestShopItems(t *testing.T) {
	d := openTest(t)
	_ = d.AddCoins("u1", 1000)

	bal, err := d.BuyShopItem("u1", "VIP", 500, 0, true)
	if err != nil || bal != 500 {
		t.Fatalf("BuyShopItem VIP = %d err=%v", bal, err)
	}
	if _, err := d.BuyShopItem("u1", "VIP", 500, 0, true); !errors.Is(err, ErrItemOwned) {
		t.Errorf("beli ulang VIP = %v", err)
	}
	bal, err = d.BuyShopItem("u1", "PERISAI", 150, 5000, false)
	if err != nil || bal != 350 {
		t.Fatalf("BuyShopItem PERISAI = %d err=%v", bal, err)
	}
	items, err := d.GetUserItems("u1", 1000)
	if err != nil || len(items) != 2 {
		t.Fatalf("GetUserItems aktif = %+v err=%v", items, err)
	}
	// Setelah PERISAI kedaluwarsa, hanya VIP yang aktif
	items, err = d.GetUserItems("u1", 6000)
	if err != nil || len(items) != 1 || items["VIP"] != 0 {
		t.Fatalf("GetUserItems expired = %+v err=%v", items, err)
	}
}

func TestOverdueLoanPenaltyCollectAndReminder(t *testing.T) {
	d := openTest(t)
	_ = d.AddBotPool(500)
	if _, err := d.BorrowCoins("u1", 200, 220, 1000, 2000); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLoanChatJID("u1", "123@g.us"); err != nil {
		t.Fatal(err)
	}

	day := int64(24 * 3600 * 1000)
	// Telat 1 hari penuh -> denda 5% dari 220 = 11 -> totalDue = 231
	loan, ok, added, err := d.ApplyLoanPenalty("u1", 2000+day)
	if err != nil || !ok || added != 11 || loan.TotalDue != 231 || loan.PenaltyDays != 1 {
		t.Fatalf("ApplyLoanPenalty = %+v ok=%v added=%d err=%v", loan, ok, added, err)
	}

	// DueLoans mengembalikan u1 sebelum ditandai
	due, err := d.DueLoans(2000 + day)
	if err != nil || len(due) != 1 || due[0].UserID != "u1" {
		t.Fatalf("DueLoans = %+v err=%v", due, err)
	}
	_ = d.MarkLoanReminded("u1", 2000+day)
	due, _ = d.DueLoans(2000 + day + 1000)
	if len(due) != 0 {
		t.Errorf("DueLoans setelah diingatkan seharusnya kosong, dapat %+v", due)
	}

	// Potong otomatis 100 dari dompet (saldo 200 -> sisa 100, tagihan 231 -> 131)
	col, rem, err := d.CollectOverdueLoan("u1", 100, 2000+day)
	if err != nil || col != 100 || rem != 131 {
		t.Fatalf("CollectOverdueLoan = col=%d rem=%d err=%v", col, rem, err)
	}
	if bal, _ := d.Wallet("u1"); bal != 100 {
		t.Errorf("saldo u1 = %d, mau 100", bal)
	}
}

func TestWealthTax(t *testing.T) {
	d := openTest(t)
	_ = d.AddCoins("u1", 90_000)
	taxed, bal, err := d.ApplyWealthTax("u1", "2027-01-02", 100_000, 5)
	if err != nil || taxed != 0 || bal != 90_000 {
		t.Fatalf("di bawah threshold = taxed=%d bal=%d err=%v", taxed, bal, err)
	}

	_ = d.AddCoins("u1", 30_000) // total 120.000 -> kelebihan 20.000 -> 5% = 1.000
	taxed, bal, err = d.ApplyWealthTax("u1", "2027-01-02", 100_000, 5)
	if err != nil || taxed != 1_000 || bal != 119_000 {
		t.Fatalf("kena pajak = taxed=%d bal=%d err=%v", taxed, bal, err)
	}
	// Hari yang sama tidak dipotong lagi
	taxed, bal, err = d.ApplyWealthTax("u1", "2027-01-02", 100_000, 5)
	if err != nil || taxed != 0 || bal != 119_000 {
		t.Fatalf("hari sama = taxed=%d bal=%d err=%v", taxed, bal, err)
	}
	// Hari berikutnya dipotong lagi: (119.000 - 100.000) * 5% = 950
	taxed, bal, err = d.ApplyWealthTax("u1", "2027-01-03", 100_000, 5)
	if err != nil || taxed != 950 || bal != 118_050 {
		t.Fatalf("hari berikut = taxed=%d bal=%d err=%v", taxed, bal, err)
	}
}

func TestBusinessDB(t *testing.T) {
	d := openTest(t)
	_ = d.AddCoins("u1", 5000)

	units, bal, err := d.BuyBusiness("u1", "warung", 1000, 2, 1000)
	if err != nil || units != 1 || bal != 4000 {
		t.Fatalf("BuyBusiness 1 = units=%d bal=%d err=%v", units, bal, err)
	}
	units, bal, err = d.BuyBusiness("u1", "warung", 1000, 2, 2000)
	if err != nil || units != 2 || bal != 3000 {
		t.Fatalf("BuyBusiness 2 = units=%d bal=%d err=%v", units, bal, err)
	}
	if _, _, err := d.BuyBusiness("u1", "warung", 1000, 2, 3000); !errors.Is(err, ErrBusinessMaxed) {
		t.Errorf("BuyBusiness over max = %v", err)
	}

	// Lewat 3 jam -> 2 unit * 25/jam * 3 jam = 150 koin
	earned, bal, details, err := d.ClaimBusinesses("u1", 1000+3*3600*1000, map[string]int64{"warung": 25}, 24)
	if err != nil || earned != 150 || bal != 3150 || len(details) != 1 {
		t.Fatalf("ClaimBusinesses = earned=%d bal=%d details=%+v err=%v", earned, bal, details, err)
	}
}

func TestEconomyPoolAndLedger(t *testing.T) {
	d := openTest(t)
	_ = d.MintCoins("u1", 100, "addkoin")
	_ = d.AddBotPool(50)

	if err := d.StakeToPool("u1", 20, 100, "slot"); !errors.Is(err, ErrPoolInsufficient) {
		t.Errorf("taruhan saat kas kurang = %v", err)
	}
	if err := d.StakeToPool("u1", 20, 40, "slot"); err != nil {
		t.Fatal(err)
	}
	if bal, _ := d.Wallet("u1"); bal != 80 {
		t.Errorf("saldo setelah taruhan = %d, mau 80", bal)
	}
	if pool, _ := d.BotPool(); pool != 70 {
		t.Errorf("pool setelah taruhan = %d, mau 70", pool)
	}

	granted, err := d.CreditFromPool("u1", 40, "judi")
	if err != nil || granted != 40 {
		t.Fatalf("CreditFromPool = %d err=%v", granted, err)
	}
	if bal, _ := d.Wallet("u1"); bal != 120 {
		t.Errorf("saldo setelah payout = %d, mau 120", bal)
	}

	g1, err := d.ClaimFreeGameReward("u1", "2026-12-31", 30, 50)
	if err != nil || g1 != 30 {
		t.Fatalf("ClaimFreeGameReward 1 = %d err=%v", g1, err)
	}
	g2, err := d.ClaimFreeGameReward("u1", "2026-12-31", 30, 50)
	if err != nil || g2 != 20 {
		t.Fatalf("ClaimFreeGameReward 2 = %d err=%v", g2, err)
	}
	g3, err := d.ClaimFreeGameReward("u1", "2026-12-31", 30, 50)
	if err != nil || g3 != 0 {
		t.Fatalf("ClaimFreeGameReward 3 = %d err=%v", g3, err)
	}

	stats, err := d.EconomyStats(0, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	if stats.WalletTotal != 170 || stats.PoolTotal != 30 || stats.Minted != 150 || stats.Released != 40 || stats.Withdrawn != 20 {
		t.Errorf("EconomyStats = %+v", stats)
	}
}

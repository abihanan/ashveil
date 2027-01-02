package db

import (
	"errors"
	"testing"
	"time"
)

func TestBankDepositWithdrawAtomic(t *testing.T) {
	d := openTest(t)
	if err := d.AddCoins("a", 100); err != nil {
		t.Fatal(err)
	}
	coins, bank, err := d.DepositBank("a", 40)
	if err != nil || coins != 60 || bank != 40 {
		t.Fatalf("setor: coins=%d bank=%d err=%v", coins, bank, err)
	}
	if _, _, err := d.DepositBank("a", 61); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("setor melebihi saldo harus gagal: %v", err)
	}
	coins, bank, err = d.WithdrawBank("a", 15)
	if err != nil || coins != 75 || bank != 25 {
		t.Fatalf("tarik: coins=%d bank=%d err=%v", coins, bank, err)
	}
	if _, _, err := d.WithdrawBank("a", 26); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("tarik melebihi tabungan harus gagal: %v", err)
	}
	// saldo bank masuk total EconomyStats, mutasi bank tidak dihitung cetak/tarik
	now := time.Now().UnixMilli()
	stats, err := d.EconomyStats(now-1000, now+1000)
	if err != nil {
		t.Fatal(err)
	}
	if stats.BankTotal != 25 || stats.WalletTotal != 75 {
		t.Fatalf("stats bank: %+v", stats)
	}
	if stats.Minted != 100 || stats.Withdrawn != 0 || stats.TaxTotal != 0 {
		t.Fatalf("mutasi bank harus internal: %+v", stats)
	}
}

func TestLedgerOrderAndLimit(t *testing.T) {
	d := openTest(t)
	for _, amt := range []int64{10, 20, 30} {
		if err := d.MintCoins("a", amt, "lain"); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := d.Ledger("a", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Amount != 30 || entries[1].Amount != 20 {
		t.Fatalf("ledger harus terbaru dulu dibatasi: %+v", entries)
	}
}

func TestWithdrawCoinsAndAdjustPool(t *testing.T) {
	d := openTest(t)
	if err := d.AddCoins("a", 50); err != nil {
		t.Fatal(err)
	}
	bal, err := d.WithdrawCoins("a", 20)
	if err != nil || bal != 30 {
		t.Fatalf("tarikoin: bal=%d err=%v", bal, err)
	}
	if _, err := d.WithdrawCoins("a", 31); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("tarikoin melebihi saldo harus gagal: %v", err)
	}
	pool, err := d.AdjustPool(100, "kasbot_tambah")
	if err != nil || pool != 100 {
		t.Fatalf("tambah kas: pool=%d err=%v", pool, err)
	}
	pool, err = d.AdjustPool(-40, "kasbot_kurangi")
	if err != nil || pool != 60 {
		t.Fatalf("kurangi kas: pool=%d err=%v", pool, err)
	}
	if _, err := d.AdjustPool(-61, "kasbot_kurangi"); !errors.Is(err, ErrPoolInsufficient) {
		t.Fatalf("kurangi kas melebihi isi harus gagal: %v", err)
	}
	now := time.Now().UnixMilli()
	stats, err := d.EconomyStats(now-1000, now+1000)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Minted != 150 || stats.Withdrawn != 60 {
		t.Fatalf("stats kasbot/tarikoin: %+v", stats)
	}
}

func TestTransferWithTax(t *testing.T) {
	d := openTest(t)
	if err := d.AddCoins("a", 200); err != nil {
		t.Fatal(err)
	}
	if err := d.TransferCoins("a", "b", 100, 10); err != nil {
		t.Fatal(err)
	}
	if bal, _ := d.Wallet("a"); bal != 100 {
		t.Fatalf("pengirim: %d", bal)
	}
	if bal, _ := d.Wallet("b"); bal != 90 {
		t.Fatalf("penerima harus terima bersih 90: %d", bal)
	}
	if pool, _ := d.BotPool(); pool != 10 {
		t.Fatalf("pajak harus masuk kas bot: %d", pool)
	}
	now := time.Now().UnixMilli()
	stats, err := d.EconomyStats(now-1000, now+1000)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TaxTotal != 10 || stats.Minted != 200 || stats.Withdrawn != 0 {
		t.Fatalf("stats pajak: %+v", stats)
	}
	entries, err := d.Ledger("b", 10)
	if err != nil || len(entries) != 1 || entries[0].Source != "transfer_terima" || entries[0].Amount != 90 {
		t.Fatalf("mutasi penerima: %+v err=%v", entries, err)
	}
}

func TestSellAssetWithTax(t *testing.T) {
	d := openTest(t)
	if err := d.AddCoins("u1", 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := d.BuyAsset("u1", "ASH", 4, 400); err != nil {
		t.Fatal(err)
	}
	proc, _, _, err := d.SellAsset("u1", "ASH", 4, 100, 40)
	if err != nil {
		t.Fatal(err)
	}
	// Balance starts 1000, buy 400 → 600, sell net 360 → 960
	bal, err := d.Wallet("u1")
	if err != nil || proc != 360 || bal != 960 {
		t.Fatalf("jual bersih: proc=%d bal=%d err=%v", proc, bal, err)
	}
	if pool, _ := d.BotPool(); pool != 40 {
		t.Fatalf("kas harus berkurang hanya sebesar bersih, pajak 40 tertinggal: %d", pool)
	}
	now := time.Now().UnixMilli()
	stats, err := d.EconomyStats(now-1000, now+1000)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TaxTotal != 40 {
		t.Fatalf("pajak jual harus tercatat: %+v", stats)
	}
}

package commands

import (
	"testing"
	"time"
)

func TestCalculateLoan(t *testing.T) {
	cases := []struct {
		amount   int64
		interest int64
		total    int64
	}{
		{0, 0, 0},
		{5, 1, 6},
		{10, 1, 11},
		{100, 10, 110},
		{255, 26, 281},
	}
	for _, tc := range cases {
		gotInt, gotTotal := CalculateLoan(tc.amount)
		if gotInt != tc.interest || gotTotal != tc.total {
			t.Errorf("CalculateLoan(%d) = (%d, %d), mau (%d, %d)", tc.amount, gotInt, gotTotal, tc.interest, tc.total)
		}
	}
}

func TestParseLoanTenor(t *testing.T) {
	if d, label, ok := ParseLoanTenor(""); !ok || d != 24*time.Hour || label != "1 hari" {
		t.Errorf("default = (%v, %q, %v)", d, label, ok)
	}
	if d, label, ok := ParseLoanTenor("12j"); !ok || d != 12*time.Hour || label != "12 jam" {
		t.Errorf("12j = (%v, %q, %v)", d, label, ok)
	}
	if d, label, ok := ParseLoanTenor("3h"); !ok || d != 72*time.Hour || label != "3 hari" {
		t.Errorf("3h = (%v, %q, %v)", d, label, ok)
	}
	if d, label, ok := ParseLoanTenor("7d"); !ok || d != 7*24*time.Hour || label != "7 hari" {
		t.Errorf("7d = (%v, %q, %v)", d, label, ok)
	}
	for _, bad := range []string{"0j", "8h", "200j", "abc", "-1h"} {
		if _, _, ok := ParseLoanTenor(bad); ok {
			t.Errorf("ParseLoanTenor(%q) seharusnya gagal", bad)
		}
	}
}

func TestInvestmentHelpers(t *testing.T) {
	if got := MaxInvestAmount(1000); got != 700 {
		t.Errorf("MaxInvestAmount(1000) = %d, mau 700", got)
	}
	if got := MaxInvestAmount(0); got != 0 {
		t.Errorf("MaxInvestAmount(0) = %d, mau 0", got)
	}
	cases := []struct {
		amount int64
		tenor  time.Duration
		rate   int64
		profit int64
	}{
		{10, 12 * time.Hour, 2, 1},
		{100, 12 * time.Hour, 2, 2},
		{100, 24 * time.Hour, 4, 4},
		{100, 72 * time.Hour, 7, 7},
		{100, 7 * 24 * time.Hour, 10, 10},
	}
	for _, tc := range cases {
		rate, prof := CalculateInvestment(tc.amount, tc.tenor)
		if rate != tc.rate || prof != tc.profit {
			t.Errorf("CalculateInvestment(%d, %v) = (%d%%, %d), mau (%d%%, %d)", tc.amount, tc.tenor, rate, prof, tc.rate, tc.profit)
		}
	}
}

func TestLoanVerifyManager(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	m := NewLoanVerifyManager()
	m.now = func() time.Time { return now }
	m.genCode = func() string { return "123456" }

	p := m.CreatePending("u1", 100, 110, 24*time.Hour, "1 hari")
	if p.Code != "123456" {
		t.Fatalf("Code = %q, mau 123456", p.Code)
	}

	// Salah 1x lalu benar
	if _, msg, ok := m.VerifyPending("u1", "000000"); ok || msg == "" {
		t.Errorf("seharusnya gagal saat kode salah")
	}
	got, _, ok := m.VerifyPending("u1", "123456")
	if !ok || got.Amount != 100 || got.TotalDue != 110 {
		t.Fatalf("VerifyPending = %+v ok=%v", got, ok)
	}

	// Salah 3x -> batal otomatis
	_ = m.CreatePending("u1", 200, 220, 24*time.Hour, "1 hari")
	for i := 0; i < 3; i++ {
		_, _, ok := m.VerifyPending("u1", "999999")
		if ok {
			t.Fatal("seharusnya gagal")
		}
	}
	if _, _, ok := m.VerifyPending("u1", "123456"); ok {
		t.Error("pengajuan seharusnya sudah hangus setelah 3x salah")
	}

	// Kedaluwarsa
	_ = m.CreatePending("u1", 100, 110, 24*time.Hour, "1 hari")
	now = now.Add(3 * time.Minute)
	if _, _, ok := m.VerifyPending("u1", "123456"); ok {
		t.Error("pengajuan seharusnya sudah kedaluwarsa")
	}
}

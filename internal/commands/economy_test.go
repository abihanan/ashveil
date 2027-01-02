package commands

import "testing"

func TestTaxAmount(t *testing.T) {
	cases := []struct{ amount, pct, want int64 }{
		{100, 10, 10},
		{99, 10, 9},
		{100, 0, 0},
		{100, -5, 0},
		{-100, 10, 0},
		{100, 80, 50},
		{1, 50, 0},
	}
	for _, c := range cases {
		if got := TaxAmount(c.amount, c.pct); got != c.want {
			t.Errorf("TaxAmount(%d,%d)=%d want %d", c.amount, c.pct, got, c.want)
		}
	}
}

func TestParseEkonomiDays(t *testing.T) {
	if n, ok := ParseEkonomiDays(""); !ok || n != 1 {
		t.Fatalf("kosong: %d %v", n, ok)
	}
	for _, s := range []string{"1", "7", "30"} {
		if _, ok := ParseEkonomiDays(s); !ok {
			t.Errorf("%s harus valid", s)
		}
	}
	for _, s := range []string{"2", "0", "31", "abc"} {
		if _, ok := ParseEkonomiDays(s); ok {
			t.Errorf("%s harus ditolak", s)
		}
	}
}

func TestParseMutasiLimit(t *testing.T) {
	if n, ok := ParseMutasiLimit(""); !ok || n != 10 {
		t.Fatalf("kosong: %d %v", n, ok)
	}
	if n, ok := ParseMutasiLimit("5"); !ok || n != 5 {
		t.Fatalf("5: %d %v", n, ok)
	}
	if n, ok := ParseMutasiLimit("99"); !ok || n != 20 {
		t.Fatalf("99 harus dibatasi 20: %d %v", n, ok)
	}
	if _, ok := ParseMutasiLimit("0"); ok {
		t.Fatal("0 harus ditolak")
	}
	if _, ok := ParseMutasiLimit("abc"); ok {
		t.Fatal("abc harus ditolak")
	}
}

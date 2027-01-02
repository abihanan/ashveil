package bot

import (
	"strings"
	"testing"
)

func TestNormalizeRedeemCode(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"   ":               "",
		"ashveil-abcd2345":  "ASHVEIL-ABCD2345",
		"  abcd2345  ":      "ASHVEIL-ABCD2345",
		"ASHVEIL-ABCD 2345": "ASHVEIL-ABCD2345",
		"kode-lain":         "KODE-LAIN",
	}
	for in, want := range cases {
		if got := normalizeRedeemCode(in); got != want {
			t.Errorf("normalize(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestParseRedeemCreate(t *testing.T) {
	coins, maxUses, ok := parseRedeemCreate("500")
	if !ok || coins != 500 || maxUses != 1 {
		t.Errorf("default = %d %d %v", coins, maxUses, ok)
	}
	coins, maxUses, ok = parseRedeemCreate(" 100  10 ")
	if !ok || coins != 100 || maxUses != 10 {
		t.Errorf("dua arg = %d %d %v", coins, maxUses, ok)
	}
	for _, in := range []string{"", "0", "-5", "abc", "100 0", "100 -1", "100 x", "100 2 3"} {
		if _, _, ok := parseRedeemCreate(in); ok {
			t.Errorf("parse(%q) harus gagal", in)
		}
	}
}

func TestRandomRedeemCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		code, err := randomRedeemCode()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(code, "ASHVEIL-") || len(code) != len("ASHVEIL-")+8 {
			t.Fatalf("format kode = %q", code)
		}
		for _, ch := range code[len("ASHVEIL-"):] {
			if !strings.ContainsRune(redeemAlphabet, ch) {
				t.Fatalf("karakter tidak valid di %q", code)
			}
		}
		if seen[code] {
			t.Fatalf("kode duplikat: %q", code)
		}
		seen[code] = true
	}
}

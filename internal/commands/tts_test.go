package commands

import (
	"strings"
	"testing"
)

func TestPrepareTTSText(t *testing.T) {
	if got, err := PrepareTTSText("halo dunia", "kutipan"); err != nil || got != "halo dunia" {
		t.Errorf("argumen = (%q, %v)", got, err)
	}
	if got, err := PrepareTTSText("  ", "  pesan reply "); err != nil || got != "pesan reply" {
		t.Errorf("reply = (%q, %v)", got, err)
	}
	if _, err := PrepareTTSText("", ""); err == nil {
		t.Error("teks kosong harus error")
	}
	if _, err := PrepareTTSText(strings.Repeat("a", MaxTTSTextRunes+1), ""); err == nil {
		t.Error("teks kepanjangan harus error")
	}
	if _, err := PrepareTTSText(strings.Repeat("a", MaxTTSTextRunes), ""); err != nil {
		t.Errorf("teks tepat batas harus lolos: %v", err)
	}
}

func TestStripTTSMarkdown(t *testing.T) {
	got := StripTTSMarkdown("*tebal* dan _miring_ ~coret~ `kode`")
	if got != "tebal dan miring coret kode" {
		t.Errorf("StripTTSMarkdown = %q", got)
	}
}

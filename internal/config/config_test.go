package config

import "testing"

func TestParseEnv(t *testing.T) {
	got := parseEnv("# komentar\r\nGEMINI_MODEL=gemini-uji\r\nOWNER_NUMBER = \"628111\"\r\n\r\nTANPA_SAMA_DENGAN\r\nKOSONG=\r\n")
	if got["GEMINI_MODEL"] != "gemini-uji" {
		t.Errorf("GEMINI_MODEL = %q", got["GEMINI_MODEL"])
	}
	if got["OWNER_NUMBER"] != "628111" {
		t.Errorf("OWNER_NUMBER = %q", got["OWNER_NUMBER"])
	}
	if v, ok := got["KOSONG"]; !ok || v != "" {
		t.Errorf("KOSONG = %q, %v", v, ok)
	}
	if _, ok := got["TANPA_SAMA_DENGAN"]; ok {
		t.Error("baris tanpa = harus diabaikan")
	}
	if _, ok := got["# komentar"]; ok {
		t.Error("komentar harus diabaikan")
	}
}

func TestLoadNamaBot(t *testing.T) {
	t.Setenv("NAMABOT", "")
	if got := Load("tidak-ada.env").NamaBot; got != DefaultNamaBot {
		t.Errorf("default NamaBot = %q, mau %q", got, DefaultNamaBot)
	}

	t.Setenv("NAMABOT", "  Ashveil  ")
	if got := Load("tidak-ada.env").NamaBot; got != "Ashveil" {
		t.Errorf("NamaBot = %q, mau Ashveil", got)
	}
}

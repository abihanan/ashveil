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

func TestParseTTSTempo(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"", 1.0},
		{"1", 1.0},
		{"0.8", 0.8},
		{" 1.25 ", 1.25},
		{"0.1", 0.5},
		{"3", 2.0},
		{"abc", 1.0},
	}
	for _, c := range cases {
		if got := parseTTSTempo(c.in); got != c.want {
			t.Errorf("parseTTSTempo(%q) = %v, mau %v", c.in, got, c.want)
		}
	}
	t.Setenv("TTS_TEMPO", "0.75")
	if got := Load("tidak-ada.env").TTSTempo; got != 0.75 {
		t.Errorf("Load TTS_TEMPO = %v, mau 0.75", got)
	}
}

func TestLoadSearxURL(t *testing.T) {
	t.Setenv("SEARXNG_URL", "  http://127.0.0.1:8080  ")
	if got := Load("tidak-ada.env").SearxURL; got != "http://127.0.0.1:8080" {
		t.Errorf("SearxURL = %q", got)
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

package commands

import (
	"strings"
	"testing"
)

func TestMenuText(t *testing.T) {
	menu := MenuText()
	for _, cmd := range []string{".ping", ".menu", ".help", ".reset", ".tanya", ".sticker", ".stiker", ".s", ".ingatkan", ".kick", ".add"} {
		if !strings.Contains(menu, cmd) {
			t.Errorf("menu tidak memuat %s", cmd)
		}
	}
	if !strings.Contains(menu, "Gemini") {
		t.Error("menu harus memuat catatan privasi Gemini")
	}
	if strings.Contains(menu, ".pemilik") {
		t.Error("perintah pemilik tidak boleh tampil di menu")
	}
}

func TestHelpText(t *testing.T) {
	for _, name := range []string{"stiker", "sticker", ".s", ".PING", " menu "} {
		if _, ok := HelpText(name); !ok {
			t.Errorf("HelpText(%q) harus ditemukan", name)
		}
	}
	if _, ok := HelpText("tidakada"); ok {
		t.Error("perintah tak dikenal tidak boleh ditemukan")
	}
	if _, ok := HelpText(""); ok {
		t.Error("nama kosong tidak boleh ditemukan")
	}
	help, _ := HelpText("sticker")
	if !strings.Contains(help, "Alias") || !strings.Contains(help, ".stiker") {
		t.Errorf("bantuan stiker harus menyebut alias: %q", help)
	}
}

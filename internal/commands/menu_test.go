package commands

import (
	"strings"
	"testing"
)

// testCommandList adalah data contoh untuk menguji perenderan menu;
// registry perintah yang sebenarnya ada di internal/bot.
func testCommandList() []CommandInfo {
	return []CommandInfo{
		{Name: "ping", Category: "AI & Info", Usage: ".ping", Help: "cek bot nyala.", Main: true},
		{Name: "menu", Category: "AI & Info", Usage: ".menu [lengkap]", Help: "tampilkan daftar perintah.", Main: true},
		{Name: "help", Category: "AI & Info", Usage: ".help [command]", Help: "bantuan singkat.", Main: true},
		{Name: "reset", Category: "AI & Info", Usage: ".reset", Help: "hapus riwayat chat.", Main: true},
		{Name: "tanya", Category: "AI & Info", Usage: ".tanya <pertanyaan>", Help: "tanya AI.", Main: true},
		{Name: "saran", Category: "AI & Info", Usage: ".saran <saran>", Help: "kirim saran.", Main: false},
		{Name: "stiker", Aliases: []string{"sticker", "s"}, Category: "Stiker & Konversi", Menu: ".sticker/.stiker/.s", Usage: ".sticker / .stiker / .s", Help: "jadikan gambar stiker.", Main: true},
		{Name: "setexif", Category: "Stiker & Konversi", Usage: ".setexif packname|author", Help: "atur watermark stiker.", Main: false},
		{Name: "ingatkan", Category: "Utilitas", Usage: ".ingatkan <waktu> <pesan>", Help: "atur pengingat.", Main: true},
		{Name: "redeem", Category: "Ekonomi", Usage: ".redeem <kode>", Help: "tukar kode.", Main: true},
		{Name: "tebakangka", Category: "Game", Usage: ".tebakangka", Help: "tebak angka.", Main: true},
		{Name: "tebakemoji", Category: "Game", Usage: ".tebakemoji", Help: "tebak emoji.", Main: false},
		{Name: "blackjack", Category: "Judi", Usage: ".bj <taruhan>", Help: "blackjack.", Main: true},
		{Name: "download", Category: "Media & Download", Usage: ".download <link>", Help: "unduh media.", Main: true},
		{Name: "kick", Category: "Admin Grup", Usage: ".kick @member", Help: "keluarkan member.", Main: true},
		{Name: "add", Category: "Admin Grup", Usage: ".add @member", Help: "tambah member.", Main: true},
		{Name: "profile", Category: "Ekonomi", Usage: ".profile", Help: "lihat profil.", Main: true},
		{Name: "hapusredeem", Category: "Owner", Usage: ".hapusredeem <kode>", Help: "hapus kode redeem.", Main: false},
	}
}

func TestMenuText(t *testing.T) {
	list := testCommandList()
	menu := MenuText(list)
	for _, cmd := range []string{".ping", ".menu", ".help", ".reset", ".tanya", ".sticker", ".stiker", ".s", ".ingatkan", ".kick", ".add", ".redeem", ".profile", ".blackjack", ".download"} {
		if !strings.Contains(menu, cmd) {
			t.Errorf("menu tidak memuat %s", cmd)
		}
	}
	if !strings.Contains(menu, "Gemini") {
		t.Error("menu harus memuat catatan privasi Gemini")
	}
	if !strings.Contains(menu, ".menu lengkap") {
		t.Error("menu ringkas harus menunjuk ke .menu lengkap")
	}
	if !strings.Contains(menu, ".tebakangka 50 sulit") || !strings.Contains(menu, "5/10/25") {
		t.Error("menu ringkas harus memberi tahu level difficulty game")
	}
	if strings.Contains(menu, ".tebakemoji") || strings.Contains(menu, ".hapusredeem") {
		t.Error("menu ringkas tidak boleh memuat perintah sekunder")
	}
	if strings.Contains(menu, ".pemilik") {
		t.Error("perintah pemilik tidak boleh tampil di menu")
	}
}

func TestMenuTextVersion(t *testing.T) {
	list := testCommandList()
	if strings.Contains(MenuText(list), "Versi:") {
		t.Error("menu tanpa versi tidak perlu baris versi")
	}
	menu := MenuTextVersion(list, "v1.2.3")
	if !strings.Contains(menu, "Versi: v1.2.3") {
		t.Errorf("menu ringkas tidak memuat versi: %q", menu)
	}
	full := MenuTextVersion(list, "v1.2.3", "lengkap")
	if !strings.Contains(full, "Versi: v1.2.3") || !strings.Contains(full, "Semua perintah") {
		t.Errorf("menu lengkap tidak memuat versi: %q", full)
	}
}

func TestFullMenuText(t *testing.T) {
	full := MenuText(testCommandList(), "lengkap")
	for _, cmd := range []string{".ping", ".tebakemoji", ".hapusredeem", ".setexif"} {
		if !strings.Contains(full, cmd) {
			t.Errorf("menu lengkap tidak memuat %s", cmd)
		}
	}
	if !strings.Contains(MenuText(testCommandList(), "FULL"), "Semua perintah") {
		t.Error("argumen full harus menampilkan menu lengkap")
	}
}

func TestHelpText(t *testing.T) {
	list := testCommandList()
	for _, name := range []string{"stiker", "sticker", ".s", ".PING", " menu "} {
		if _, ok := HelpText(list, name); !ok {
			t.Errorf("HelpText(%q) harus ditemukan", name)
		}
	}
	if _, ok := HelpText(list, "tidakada"); ok {
		t.Error("perintah tak dikenal tidak boleh ditemukan")
	}
	if _, ok := HelpText(list, ""); ok {
		t.Error("nama kosong tidak boleh ditemukan")
	}
	help, _ := HelpText(list, "sticker")
	if !strings.Contains(help, "Alias") || !strings.Contains(help, ".stiker") {
		t.Errorf("bantuan stiker harus menyebut alias: %q", help)
	}
}

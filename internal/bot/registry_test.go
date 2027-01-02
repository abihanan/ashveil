package bot

import (
	"strings"
	"testing"

	"ashveil/internal/commands"
)

func TestCommandRegistryHasNoDuplicateTokens(t *testing.T) {
	seen := map[string]string{}
	for _, e := range commandRegistry {
		if e.Handler == nil {
			t.Fatalf("perintah %q belum punya handler", e.Info.Name)
		}
		if e.Info.Name == "" || e.Info.Category == "" || e.Info.Usage == "" || e.Info.Help == "" {
			t.Errorf("metadata perintah %q belum lengkap", e.Info.Name)
		}
		for _, tok := range append([]string{e.Info.Name}, e.Info.Aliases...) {
			if tok != strings.ToLower(tok) {
				t.Errorf("token %q harus huruf kecil", tok)
			}
			if prev, ok := seen[tok]; ok {
				t.Errorf("token %q dipakai dua kali oleh %q dan %q", tok, prev, e.Info.Name)
			}
			seen[tok] = e.Info.Name
		}
	}
	if len(commandLookup) != len(seen) {
		t.Errorf("lookup punya %d token, registry seharusnya %d", len(commandLookup), len(seen))
	}
}

func TestCommandRegistryCoversEveryMenuToken(t *testing.T) {
	// Setiap perintah yang muncul di .menu lengkap harus bisa dijalankan
	// lewat registry, jadi keduanya tidak mungkin berbeda.
	infos := commandInfos()
	if len(infos) != len(commandRegistry) {
		t.Fatalf("commandInfos() = %d, registry = %d", len(infos), len(commandRegistry))
	}
	full := commands.MenuText(infos, "lengkap")
	for _, info := range infos {
		entry, ok := commandLookup[info.Name]
		if !ok || entry.Info.Name != info.Name {
			t.Errorf("perintah %q tidak ada di lookup", info.Name)
		}
		for _, alias := range info.Aliases {
			if entry, ok := commandLookup[alias]; !ok || entry.Info.Name != info.Name {
				t.Errorf("alias %q tidak mengarah ke %q", alias, info.Name)
			}
		}
		token := info.Menu
		if token == "" {
			token = "." + info.Name
		}
		if !strings.Contains(full, token) {
			t.Errorf("menu lengkap tidak memuat %s", token)
		}
	}
}

func TestMainMenuOnlyShowsMainCommands(t *testing.T) {
	infos := commandInfos()
	menu := commands.MenuText(infos)
	// Bandingkan per token (bukan substring) supaya ".add" tidak cocok
	// dengan ".addkoin" dan sejenisnya.
	present := map[string]bool{}
	for _, line := range strings.Split(menu, "\n") {
		// Baris petunjuk di bawah menu menyebut contoh game (.tebakangka,
		// .katla) yang tidak selalu masuk menu ringkas; abaikan.
		if strings.Contains(line, "Game teks bisa pakai taruhan") {
			continue
		}
		for _, f := range strings.Fields(line) {
			present[f] = true
		}
	}
	for _, info := range infos {
		if info.Main {
			continue
		}
		token := info.Menu
		if token == "" {
			token = "." + info.Name
		}
		if present[token] {
			t.Errorf("perintah sekunder %s tidak boleh tampil di menu ringkas", token)
		}
	}
}

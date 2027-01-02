package bot

import (
	"path/filepath"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/db"
)

func TestNormalizeProfileText(t *testing.T) {
	if got := normalizeProfileText("  Abi   suka\tkopi \n"); got != "Abi suka kopi" {
		t.Errorf("normalize = %q", got)
	}
	if got := profileValue("  "); got != "-" {
		t.Errorf("profileValue kosong = %q", got)
	}
	if got := profileValue("Abi"); got != "Abi" {
		t.Errorf("profileValue = %q", got)
	}
}

func TestFormatAIProfile(t *testing.T) {
	got := formatAIProfile(db.AIProfile{Nickname: "Abi", Preferences: "suka kopi"})
	for _, want := range []string{"Nama panggilan: Abi", "Preferensi: suka kopi", "Catatan: -"} {
		if !strings.Contains(got, want) {
			t.Errorf("format tidak memuat %q: %q", want, got)
		}
	}
}

func TestAIProfileFor(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	s := newAISettings(configForTest(), store, store)
	info := types.MessageInfo{Sender: types.NewJID("628111", types.DefaultUserServer)}
	if got := s.profileFor(walletID(info)); got != "" {
		t.Errorf("profil kosong = %q", got)
	}
	if err := store.SaveAIProfile(db.AIProfile{
		UserID:      walletID(info),
		Nickname:    "Abi",
		Preferences: "suka kopi",
		Notes:       "anak teknik",
	}); err != nil {
		t.Fatal(err)
	}
	got := s.profileFor(walletID(info))
	for _, want := range []string{"Nama panggilan: Abi", "Preferensi: suka kopi", "Catatan: anak teknik"} {
		if !strings.Contains(got, want) {
			t.Errorf("profil AI tidak memuat %q: %q", want, got)
		}
	}
}

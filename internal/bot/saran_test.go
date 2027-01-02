package bot

import (
	"strings"
	"testing"

	"ashveil/internal/config"
	"ashveil/internal/db"
)

func TestFormatSuggestionDigest(t *testing.T) {
	got := formatSuggestionDigest([]db.Suggestion{
		{ID: 1, DisplayName: "Abi", Text: "tambah fitur X"},
		{ID: 2, DisplayName: "", Text: "menuu kurang jelas"},
	})
	for _, want := range []string{"📬 *Saran pengguna (2)*", "1. Abi: tambah fitur X", "2. Tanpa nama: menuu kurang jelas"} {
		if !strings.Contains(got, want) {
			t.Errorf("digest tidak memuat %q: %q", want, got)
		}
	}
}

func TestOwnerChatJID(t *testing.T) {
	b := &bot{cfg: config.Config{OwnerNumber: "+62 812-111"}}
	jid, ok := b.ownerChatJID()
	if !ok || jid.User != "62812111" {
		t.Errorf("ownerChatJID = (%q, %v)", jid.String(), ok)
	}
	if _, ok := (&bot{}).ownerChatJID(); ok {
		t.Error("tanpa OWNER_NUMBER harus false")
	}
}

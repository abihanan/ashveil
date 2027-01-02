package bot

import (
	"os/exec"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestChangelogFromGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git tidak tersedia")
	}
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".changelog 3", chat)); err != nil {
		t.Fatal(err)
	}
	got := lastSentText(t, wa)
	if !strings.Contains(got, "Update terbaru Ashveil") || !strings.Contains(got, "Versi:") || !strings.Contains(got, "• ") {
		t.Errorf("balasan changelog = %q", got)
	}
	if strings.Count(got, "• ") > 3 {
		t.Errorf("changelog melebihi 3 commit: %q", got)
	}

	if err := b.processMessage(messageEvent(".changelog abc", chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Pakai: .changelog") {
		t.Errorf("argumen salah = %q", got)
	}
}

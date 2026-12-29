package bot

import (
	"strings"
	"testing"
)

func TestFormatAnnouncement(t *testing.T) {
	if got := formatAnnouncement("   \n "); got != "" {
		t.Errorf("teks kosong = %q", got)
	}
	got := formatAnnouncement("  Bot maintenance jam 10 malam ya  ")
	want := "📢 *PENGUMUMAN*\n\nBot maintenance jam 10 malam ya"
	if got != want {
		t.Errorf("format = %q, mau %q", got, want)
	}
	if !strings.HasPrefix(got, announcementPrefix) {
		t.Errorf("tanpa prefix pengumuman: %q", got)
	}
}

func TestBroadcastSummary(t *testing.T) {
	if got := broadcastSummary("Selesai", 3, 0); got != "Selesai: 3 berhasil" {
		t.Errorf("summary = %q", got)
	}
	if got := broadcastSummary("Selesai", 3, 2); got != "Selesai: 3 berhasil, 2 gagal" {
		t.Errorf("summary gagal = %q", got)
	}
}

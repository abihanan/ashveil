package commands

import (
	"strings"
	"testing"
)

func TestParseGitLog(t *testing.T) {
	out := "abc1234|2026-12-31|Feat: tambah changelog\n\nxyz9876|2026-12-30|Fix: perbaiki bug\nbaris rusak\n"
	entries := ParseGitLog(out)
	if len(entries) != 2 {
		t.Fatalf("jumlah entri = %d, mau 2: %+v", len(entries), entries)
	}
	if entries[0].Hash != "abc1234" || entries[0].Date != "2026-12-31" || entries[0].Subject != "Feat: tambah changelog" {
		t.Errorf("entri pertama = %+v", entries[0])
	}
}

func TestFormatChangelog(t *testing.T) {
	entries := []ChangelogEntry{{Hash: "abc1234", Date: "2026-12-31", Subject: "Feat: tambah changelog"}}
	got := FormatChangelog(entries, "v1.0")
	for _, want := range []string{"Update terbaru Ashveil", "1 commit", "Versi: v1.0", "abc1234", "2026-12-31", "Feat: tambah changelog"} {
		if !strings.Contains(got, want) {
			t.Errorf("changelog tidak memuat %q: %q", want, got)
		}
	}
	empty := FormatChangelog(nil, "")
	if !strings.Contains(empty, "Belum ada commit") || strings.Contains(empty, "Versi:") {
		t.Errorf("changelog kosong = %q", empty)
	}
}

package bot

import (
	"testing"
	"time"
)

func TestDownloadKindAndMime(t *testing.T) {
	cases := map[string]string{
		"video.mp4":  "video",
		"clip.WEBM":  "video",
		"song.mp3":   "audio",
		"foto.jpeg":  "image",
		"doc.pdf":    "document",
		"archive.7z": "document",
	}
	for path, want := range cases {
		if got := downloadKind(path); got != want {
			t.Errorf("downloadKind(%q) = %q, mau %q", path, got, want)
		}
	}
	for ext, want := range map[string]string{
		"a.mp4":  "video/mp4",
		"a.mkv":  "video/x-matroska",
		"a.opus": "audio/ogg",
		"a.zip":  "application/zip",
		"a.bin":  "application/octet-stream",
	} {
		if got := mimeForExt(ext); got != want {
			t.Errorf("mimeForExt(%q) = %q, mau %q", ext, got, want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0 detik"},
		{45 * time.Second, "45 detik"},
		{2*time.Minute + 5*time.Second, "2 menit 5 detik"},
		{3*time.Hour + 4*time.Minute, "3 jam 4 menit"},
		{25 * time.Hour, "1 hari 1 jam"},
	}
	for _, c := range cases {
		if got := formatDuration(c.d); got != c.want {
			t.Errorf("formatDuration(%v) = %q, mau %q", c.d, got, c.want)
		}
	}
}

func TestRoleLabels(t *testing.T) {
	if roleLabel("werewolf") == roleLabel("warga") {
		t.Error("label werewolf dan warga harus beda")
	}
	if roleHelp("werewolf") == roleHelp("warga") {
		t.Error("bantuan peran harus beda")
	}
}

func TestStripGroupFlag(t *testing.T) {
	cases := []struct {
		in    string
		want  string
		multi bool
	}{
		{"", "", false},
		{"50 merah", "50 merah", false},
		{"lobi", "", true},
		{"MEJA 50", "50", true},
		{"50 grup merah", "50 merah", true},
		{"sulit multi", "sulit", true},
	}
	for _, tc := range cases {
		got, multi := stripGroupFlag(tc.in)
		if got != tc.want || multi != tc.multi {
			t.Errorf("stripGroupFlag(%q) = (%q, %v), mau (%q, %v)", tc.in, got, multi, tc.want, tc.multi)
		}
	}
}

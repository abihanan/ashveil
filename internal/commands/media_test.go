package commands

import "testing"

func TestNormalizeMediaName(t *testing.T) {
	for in, want := range map[string]string{
		"Menu":    "menu",
		" halo_1": "halo_1",
		"a-b":     "a-b",
	} {
		got, ok := NormalizeMediaName(in)
		if !ok || got != want {
			t.Errorf("NormalizeMediaName(%q) = %q, %v; mau %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "../etc", "a/b", "nama dengan spasi", "nama.panjang", "a\\b", "toolongtoolongtoolongtoolongtoolongname"} {
		if _, ok := NormalizeMediaName(in); ok {
			t.Errorf("NormalizeMediaName(%q) harus ditolak", in)
		}
	}
}

func TestMediaExtAndPath(t *testing.T) {
	cases := map[string]string{
		"image/jpeg":        "jpg",
		"image/png; x=y":    "png",
		"video/mp4":         "mp4",
		"audio/mpeg":        "mp3",
		"application/x-foo": "foo",
		"":                  "bin",
	}
	for mime, want := range cases {
		if got := MediaExt(mime); got != want {
			t.Errorf("MediaExt(%q) = %q, mau %q", mime, got, want)
		}
	}
	if got := MediaPath("menu", "jpg"); got != "media\\menu.jpg" && got != "media/menu.jpg" {
		t.Errorf("MediaPath = %q", got)
	}
}

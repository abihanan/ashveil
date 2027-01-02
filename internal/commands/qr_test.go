package commands

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"
)

func TestMakeQR(t *testing.T) {
	out, err := MakeQR("https://example.com/halo")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("hasil bukan PNG valid: %v", err)
	}
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() != img.Bounds().Dx() {
		t.Errorf("ukuran QR = %v", img.Bounds())
	}
	for _, in := range []string{"", "   ", strings.Repeat("a", MaxQRText+1)} {
		if _, err := MakeQR(in); !errors.Is(err, ErrQRText) {
			t.Errorf("MakeQR(panjang %d) = %v, mau ErrQRText", len(in), err)
		}
	}
}

package commands

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"golang.org/x/image/webp"
)

func TestMakeSticker(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 100; x++ {
			src.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var in bytes.Buffer
	if err := png.Encode(&in, src); err != nil {
		t.Fatal(err)
	}

	out, err := MakeSticker(in.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 12 || string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
		t.Fatal("hasil bukan WebP")
	}
	img, err := webp.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 512 {
		t.Errorf("ukuran stiker = %dx%d, mau 512x512", b.Dx(), b.Dy())
	}
}

func TestMakeStickerInvalid(t *testing.T) {
	if _, err := MakeSticker([]byte("bukan gambar")); err == nil {
		t.Error("input bukan gambar harus error")
	}
}

package commands

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestApplyExif(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			src.Set(x, y, color.RGBA{uint8(x * 30), uint8(y * 30), 100, 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	sticker, err := MakeSticker(pngBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	out, err := ApplyExif(sticker, "Ashveil", "Owner")
	if err != nil {
		t.Fatal(err)
	}
	if string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
		t.Fatalf("header bukan webp: % x", out[:12])
	}
	if int(binary.LittleEndian.Uint32(out[4:8])) != len(out)-8 {
		t.Errorf("ukuran riff = %d, mau %d", binary.LittleEndian.Uint32(out[4:8]), len(out)-8)
	}
	if !bytes.Contains(out, []byte("EXIF")) || !bytes.Contains(out, []byte("Ashveil")) || !bytes.Contains(out, []byte("Owner")) {
		t.Error("exif tidak berisi packname/author")
	}
	// Decode ulang tetap valid sebagai WebP.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatalf("config = %+v, err = %v", cfg, err)
	}
	if same, err := ApplyExif(sticker, "", ""); err != nil || !bytes.Equal(same, sticker) {
		t.Errorf("tanpa metadata harus dikembalikan apa adanya")
	}
	if _, err := ApplyExif([]byte("bukan webp"), "a", "b"); err == nil {
		t.Error("data bukan webp harus error")
	}
}

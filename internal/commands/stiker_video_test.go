package commands

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// fakeWebP meniru output ffmpeg: header RIFF valid tapi ukurannya 0.
func fakeWebP(size int) []byte {
	b := make([]byte, max(size, 12))
	copy(b[0:4], "RIFF")
	copy(b[8:12], "WEBP")
	return b
}

func TestVideoStickerArgs(t *testing.T) {
	args := strings.Join(VideoStickerArgs(75, "in.mp4", "out.webp"), " ")
	for _, want := range []string{"fps=15", "scale=512:512", "pad=512:512", "-t 10", "-an", "libwebp", "-loop 0", "-quality 75", "-i in.mp4", "out.webp"} {
		if !strings.Contains(args, want) {
			t.Errorf("argumen ffmpeg tidak memuat %q: %s", want, args)
		}
	}
	if strings.Contains(args, "pipe:") {
		t.Errorf("argumen ffmpeg masih memakai pipe: %s", args)
	}
}

func TestMakeVideoStickerRetriesLowerQuality(t *testing.T) {
	var qualities []int
	run := func(ctx context.Context, name string, video []byte, quality int) ([]byte, error) {
		qualities = append(qualities, quality)
		if len(qualities) == 1 {
			return fakeWebP(MaxStickerSize + 1), nil
		}
		return fakeWebP(64), nil
	}
	out, err := makeVideoSticker(context.Background(), "ffmpeg", []byte("video"), run)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 64 || string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
		t.Errorf("hasil tidak valid: %d byte", len(out))
	}
	if len(qualities) != 2 || qualities[0] != 75 || qualities[1] != 35 {
		t.Errorf("kualitas = %v, mau [75 35]", qualities)
	}
}

func TestMakeVideoStickerFixesRIFFSize(t *testing.T) {
	run := func(ctx context.Context, name string, video []byte, quality int) ([]byte, error) {
		return fakeWebP(100), nil
	}
	out, err := makeVideoSticker(context.Background(), "ffmpeg", []byte("video"), run)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint32(out[4:8]); got != uint32(len(out)-8) {
		t.Errorf("ukuran RIFF = %d, mau %d", got, len(out)-8)
	}
}

func TestMakeVideoStickerRejectsInvalidOutput(t *testing.T) {
	run := func(ctx context.Context, name string, video []byte, quality int) ([]byte, error) {
		return []byte("bukan webp"), nil
	}
	if _, err := makeVideoSticker(context.Background(), "ffmpeg", []byte("video"), run); err == nil {
		t.Fatal("output bukan webp harus error")
	}
}

func TestMakeVideoStickerTooBig(t *testing.T) {
	calls := 0
	run := func(ctx context.Context, name string, video []byte, quality int) ([]byte, error) {
		calls++
		return fakeWebP(MaxStickerSize + 1), nil
	}
	_, err := makeVideoSticker(context.Background(), "ffmpeg", []byte("video"), run)
	if !errors.Is(err, ErrStickerTooBig) {
		t.Fatalf("err = %v, mau ErrStickerTooBig", err)
	}
	if calls != 2 {
		t.Errorf("panggilan = %d, mau 2", calls)
	}
}

func TestMakeVideoStickerInputTooBig(t *testing.T) {
	_, err := makeVideoSticker(context.Background(), "ffmpeg", make([]byte, MaxVideoStickerInput+1),
		func(ctx context.Context, name string, video []byte, quality int) ([]byte, error) {
			t.Fatal("ffmpeg tidak boleh dipanggil")
			return nil, nil
		})
	if !errors.Is(err, ErrVideoTooBig) {
		t.Fatalf("err = %v, mau ErrVideoTooBig", err)
	}
}

func TestMakeVideoStickerRealFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg tidak ada di PATH")
	}
	gen := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=15:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-movflags", "frag_keyframe+empty_moov",
		"-f", "mp4", "pipe:1")
	video, err := gen.Output()
	if err != nil {
		t.Skipf("gagal membuat video uji: %v", err)
	}
	out, err := MakeVideoSticker(context.Background(), ffmpeg, video)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 12 || string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
		t.Fatal("hasil bukan WebP")
	}
	if !bytes.Contains(out, []byte("ANIM")) {
		t.Error("hasil bukan WebP animasi")
	}
	if got := binary.LittleEndian.Uint32(out[4:8]); got != uint32(len(out)-8) {
		t.Errorf("ukuran RIFF = %d, mau %d", got, len(out)-8)
	}
	if len(out) > MaxStickerSize {
		t.Errorf("ukuran hasil = %d, mau <= %d", len(out), MaxStickerSize)
	}
}

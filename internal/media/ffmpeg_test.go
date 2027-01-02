package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestNormalizeTTSTempo(t *testing.T) {
	cases := map[float64]float64{0: 1, 1: 1, 0.25: 0.5, 0.8: 0.8, 2: 2, 3: 2}
	for in, want := range cases {
		if got := NormalizeTTSTempo(in); got != want {
			t.Errorf("NormalizeTTSTempo(%v) = %v, mau %v", in, got, want)
		}
	}
}

func TestVoiceNoteArgsTempo(t *testing.T) {
	if args := strings.Join(VoiceNoteArgsTempo("in.wav", "out.ogg", 1.0), " "); strings.Contains(args, "atempo") {
		t.Errorf("tempo normal tidak boleh memakai atempo: %s", args)
	}
	if args := strings.Join(VoiceNoteArgsTempo("in.wav", "out.ogg", 0.8), " "); !strings.Contains(args, "atempo=0.8") {
		t.Errorf("tempo 0.8 tidak ada di args: %s", args)
	}
	if args := strings.Join(VoiceNoteArgsTempo("in.wav", "out.ogg", 3), " "); !strings.Contains(args, "atempo=2") {
		t.Errorf("tempo 3 harus dibatasi ke 2: %s", args)
	}
	if got := NormalizeTTSTempo(0); got != 1.0 {
		t.Errorf("NormalizeTTSTempo(0) = %v, mau 1", got)
	}
}

func TestVoiceNoteArgs(t *testing.T) {
	args := strings.Join(VoiceNoteArgs("in.wav", "out.ogg"), " ")
	for _, want := range []string{"-i in.wav", "-ar 48000", "-ac 1", "-c:a libopus", "out.ogg"} {
		if !strings.Contains(args, want) {
			t.Errorf("VoiceNoteArgs tidak memuat %q: %s", want, args)
		}
	}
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

func TestStickerAudioArgs(t *testing.T) {
	args := strings.Join(StickerAudioArgs("in.mp4", "out.ogg"), " ")
	for _, want := range []string{"-i in.mp4", "-vn", "-t 10", "-ar 48000", "-ac 1", "-c:a libopus", "-f ogg", "out.ogg"} {
		if !strings.Contains(args, want) {
			t.Errorf("argumen ffmpeg tidak memuat %q: %s", want, args)
		}
	}
}

// fakeWebP meniru output ffmpeg: header RIFF valid tapi ukurannya 0.
func fakeWebP(size int) []byte {
	b := make([]byte, max(size, 12))
	copy(b[0:4], "RIFF")
	copy(b[8:12], "WEBP")
	return b
}

func TestMakeVideoStickerRetriesLowerQuality(t *testing.T) {
	var qualities []int
	run := func(ctx context.Context, video []byte, quality int) ([]byte, error) {
		qualities = append(qualities, quality)
		if len(qualities) == 1 {
			return fakeWebP(MaxStickerSize + 1), nil
		}
		return fakeWebP(64), nil
	}
	out, err := makeVideoSticker(context.Background(), []byte("video"), run)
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
	run := func(ctx context.Context, video []byte, quality int) ([]byte, error) {
		return fakeWebP(100), nil
	}
	out, err := makeVideoSticker(context.Background(), []byte("video"), run)
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint32(out[4:8]); got != uint32(len(out)-8) {
		t.Errorf("ukuran RIFF = %d, mau %d", got, len(out)-8)
	}
}

func TestMakeVideoStickerRejectsInvalidOutput(t *testing.T) {
	run := func(ctx context.Context, video []byte, quality int) ([]byte, error) {
		return []byte("bukan webp"), nil
	}
	if _, err := makeVideoSticker(context.Background(), []byte("video"), run); err == nil {
		t.Fatal("output bukan webp harus error")
	}
}

func TestMakeVideoStickerTooBig(t *testing.T) {
	calls := 0
	run := func(ctx context.Context, video []byte, quality int) ([]byte, error) {
		calls++
		return fakeWebP(MaxStickerSize + 1), nil
	}
	_, err := makeVideoSticker(context.Background(), []byte("video"), run)
	if !errors.Is(err, ErrStickerTooBig) {
		t.Fatalf("err = %v, mau ErrStickerTooBig", err)
	}
	if calls != 2 {
		t.Errorf("panggilan = %d, mau 2", calls)
	}
}

func TestMakeVideoStickerInputTooBig(t *testing.T) {
	_, err := makeVideoSticker(context.Background(), make([]byte, MaxVideoStickerInput+1),
		func(ctx context.Context, video []byte, quality int) ([]byte, error) {
			t.Fatal("ffmpeg tidak boleh dipanggil")
			return nil, nil
		})
	if !errors.Is(err, ErrVideoTooBig) {
		t.Fatalf("err = %v, mau ErrVideoTooBig", err)
	}
}

func TestFFmpegCheckMissing(t *testing.T) {
	f := &FFmpeg{find: func() (string, error) { return "", errors.New("tidak ada") }}
	if err := f.Check(); !errors.Is(err, ErrFFmpegNotFound) {
		t.Errorf("err = %v, mau ErrFFmpegNotFound", err)
	}
}

// fakeOutputs membuat FFmpeg dengan runner palsu: setiap panggilan menulis
// output[k] ke file output ffmpeg (argumen terakhir), lalu memeriksa argumen.
func fakeOutputs(outputs ...[]byte) *FFmpeg {
	call := 0
	return &FFmpeg{
		find: func() (string, error) { return "ffmpeg", nil },
		run: func(ctx context.Context, name string, args []string, stderr io.Writer) error {
			if name != "ffmpeg" {
				return errors.New("binary salah: " + name)
			}
			if call >= len(outputs) {
				return errors.New("panggilan ffmpeg berlebih")
			}
			out := outputs[call]
			call++
			if out == nil {
				return errors.New("exit status 1: Output file does not contain any stream")
			}
			return os.WriteFile(args[len(args)-1], out, 0o600)
		},
	}
}

func TestFFmpegVoiceNoteUsesTempFilesAndReturnsOutput(t *testing.T) {
	f := fakeOutputs([]byte("OggS-voice"))
	data, err := f.VoiceNote(context.Background(), []byte("mp3"), 1.5)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "OggS-voice" {
		t.Errorf("hasil = %q", data)
	}
}

func TestFFmpegVoiceNoteEmptyOutputErrors(t *testing.T) {
	f := fakeOutputs([]byte{})
	if _, err := f.VoiceNote(context.Background(), []byte("mp3"), 1); err == nil {
		t.Fatal("output kosong harus error")
	}
}

func TestFFmpegVideoToStickerAudio(t *testing.T) {
	f := fakeOutputs([]byte("OggS-audio"))
	data, err := f.VideoToStickerAudio(context.Background(), []byte("video"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "OggS-audio" {
		t.Errorf("hasil = %q", data)
	}
}

func TestFFmpegVideoToStickerAudioTooBig(t *testing.T) {
	f := fakeOutputs(make([]byte, MaxStickerAudioBytes+1))
	if _, err := f.VideoToStickerAudio(context.Background(), []byte("video")); !errors.Is(err, ErrStickerAudioTooBig) {
		t.Fatalf("err = %v, mau ErrStickerAudioTooBig", err)
	}
}

func TestFFmpegVideoToStickerAudioNoAudio(t *testing.T) {
	f := fakeOutputs(nil)
	if _, err := f.VideoToStickerAudio(context.Background(), []byte("video")); err == nil || !strings.Contains(err.Error(), "Output file does not contain any stream") {
		t.Fatalf("err = %v, mau error tanpa stream", err)
	}
}

func TestFFmpegVideoToSticker(t *testing.T) {
	f := fakeOutputs(fakeWebP(64))
	out, err := f.VideoToSticker(context.Background(), []byte("video"))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 64 || string(out[0:4]) != "RIFF" {
		t.Errorf("hasil tidak valid: %d byte", len(out))
	}
}

func TestFFmpegAvailable(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg tidak ada di PATH")
	}
	f := NewFFmpeg()
	if err := f.Check(); err != nil {
		t.Fatalf("Check: %v (ffmpeg di %s)", err, ffmpeg)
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
	out, err := f.VideoToSticker(context.Background(), video)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 12 || string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
		t.Fatal("hasil bukan WebP")
	}
	if !bytes.Contains(out, []byte("ANIM")) {
		t.Error("hasil bukan WebP animasi")
	}
	if len(out) > MaxStickerSize {
		t.Errorf("ukuran hasil = %d, mau <= %d", len(out), MaxStickerSize)
	}
}

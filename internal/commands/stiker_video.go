package commands

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	MaxVideoStickerSeconds = 10
	MaxVideoStickerInput   = 16 << 20
	MaxStickerSize         = 1 << 20
	videoStickerSide       = 512
	videoStickerFPS        = 15
)

var (
	ErrVideoTooBig   = errors.New("video terlalu besar")
	ErrStickerTooBig = errors.New("hasil stiker melebihi 1 MB")
)

// VideoStickerArgs membuat argumen ffmpeg untuk mengubah video jadi
// WebP animasi 512x512 fps 15 tanpa suara.
func VideoStickerArgs(quality int, input, output string) []string {
	filter := fmt.Sprintf(
		"fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=white@0.0",
		videoStickerFPS, videoStickerSide, videoStickerSide, videoStickerSide, videoStickerSide,
	)
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-i", input,
		"-t", strconv.Itoa(MaxVideoStickerSeconds),
		"-vf", filter,
		"-an",
		"-vcodec", "libwebp",
		"-loop", "0",
		"-preset", "default",
		"-quality", strconv.Itoa(quality),
		"-f", "webp",
		output,
	}
}

type ffmpegRunner func(ctx context.Context, name string, video []byte, quality int) ([]byte, error)

// runFFmpeg memakai file temp untuk input dan output. Pipe tidak dipakai
// karena output WebP ke pipe membuat ukuran RIFF di header tidak terisi, dan
// input video besar lewat stdin bisa membuat ffmpeg crash di Windows.
func runFFmpeg(ctx context.Context, name string, video []byte, quality int) ([]byte, error) {
	dir, err := os.MkdirTemp("", "ashveil-sticker-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	in := filepath.Join(dir, "in")
	out := filepath.Join(dir, "out.webp")
	if err := os.WriteFile(in, video, 0o600); err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, name, VideoStickerArgs(quality, in, out)...)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg gagal: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("ffmpeg gagal: %w", err)
	}
	return os.ReadFile(out)
}

// MakeVideoSticker mengubah video jadi stiker WebP animasi.
// Kalau hasil pertama melebihi 1 MB, kualitas diturunkan sekali; tetap besar = ErrStickerTooBig.
func MakeVideoSticker(ctx context.Context, ffmpeg string, video []byte) ([]byte, error) {
	return makeVideoSticker(ctx, ffmpeg, video, runFFmpeg)
}

func makeVideoSticker(ctx context.Context, ffmpeg string, video []byte, run ffmpegRunner) ([]byte, error) {
	if len(video) > MaxVideoStickerInput {
		return nil, ErrVideoTooBig
	}
	for _, quality := range []int{75, 35} {
		out, err := run(ctx, ffmpeg, video, quality)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 {
			return nil, errors.New("ffmpeg menghasilkan file kosong")
		}
		if len(out) < 12 || string(out[0:4]) != "RIFF" || string(out[8:12]) != "WEBP" {
			return nil, errors.New("ffmpeg menghasilkan webp tidak valid")
		}
		// Pastikan ukuran RIFF selalu benar meski output ffmpeg tidak final.
		binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
		if len(out) <= MaxStickerSize {
			return out, nil
		}
	}
	return nil, ErrStickerTooBig
}

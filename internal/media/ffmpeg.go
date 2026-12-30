// Package media menjalankan konversi media dengan ffmpeg: mencari binary,
// membuat folder sementara, menjalankan proses, dan menyusun pesan error.
// Pemanggil cukup meminta hasil jadi, mis. VideoToSticker atau VoiceNote.
package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ashveil/internal/tools"
)

const (
	MaxVideoStickerSeconds = 10
	MaxVideoStickerInput   = 16 << 20
	MaxStickerSize         = 1 << 20
	videoStickerSide       = 512
	videoStickerFPS        = 15

	// Batas audio stiker bersuara dari WhatsApp Web: klip Ogg Opus mono
	// maks. 1 MB dan maks. 30 detik.
	MaxStickerAudioBytes   = 1 << 20
	MaxStickerAudioSeconds = 30
	stickerAudioBitrate    = "32k"

	// Format audio stiker bersuara wajib Ogg Opus (WhatsApp Web menolak format lain).
	StickerAudioMime = "audio/ogg; codecs=opus"
	// VoiceNoteMime adalah format voice note Ogg Opus hasil konversi TTS.
	VoiceNoteMime = "audio/ogg; codecs=opus"
)

var (
	ErrFFmpegNotFound     = errors.New("ffmpeg tidak ditemukan")
	ErrVideoTooBig        = errors.New("video terlalu besar")
	ErrStickerTooBig      = errors.New("hasil stiker melebihi 1 MB")
	ErrStickerAudioTooBig = errors.New("audio stiker melebihi 1 MB")
)

const emptyOutputError = "ffmpeg menghasilkan file kosong"

// FFmpeg adalah modul media: satu-satunya tempat yang tahu cara mencari
// binary ffmpeg, membuat file sementara, dan menjalankan proses ffmpeg.
type FFmpeg struct {
	find func() (string, error)
	run  func(ctx context.Context, name string, args []string, stderr io.Writer) error
}

func NewFFmpeg() *FFmpeg {
	return &FFmpeg{find: tools.FindFFmpeg, run: runCommand}
}

func runCommand(ctx context.Context, name string, args []string, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = stderr
	return cmd.Run()
}

func (f *FFmpeg) findBinary() (string, error) {
	find := tools.FindFFmpeg
	if f != nil && f.find != nil {
		find = f.find
	}
	bin, err := find()
	if err != nil || bin == "" {
		return "", ErrFFmpegNotFound
	}
	return bin, nil
}

func (f *FFmpeg) runner() func(ctx context.Context, name string, args []string, stderr io.Writer) error {
	if f != nil && f.run != nil {
		return f.run
	}
	return runCommand
}

// Check memastikan binary ffmpeg bisa ditemukan tanpa menjalankan apa pun.
func (f *FFmpeg) Check() error {
	_, err := f.findBinary()
	return err
}

// convert menulis input ke folder sementara, menjalankan ffmpeg, lalu membaca
// file output. Folder sementara selalu dihapus sesudahnya.
func (f *FFmpeg) convert(ctx context.Context, bin, prefix, outExt string, input []byte, argsFor func(in, out string) []string) ([]byte, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	in := filepath.Join(dir, "in")
	out := filepath.Join(dir, "out"+outExt)
	if err := os.WriteFile(in, input, 0o600); err != nil {
		return nil, err
	}
	var errBuf bytes.Buffer
	if err := f.runner()(ctx, bin, argsFor(in, out), &errBuf); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg gagal: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("ffmpeg gagal: %w", err)
	}
	return os.ReadFile(out)
}

// VoiceNote mengubah audio TTS menjadi voice note Ogg Opus siap kirim.
func (f *FFmpeg) VoiceNote(ctx context.Context, audio []byte, tempo float64) ([]byte, error) {
	bin, err := f.findBinary()
	if err != nil {
		return nil, err
	}
	data, err := f.convert(ctx, bin, "ashveil-tts-*", ".ogg", audio, func(in, out string) []string {
		return VoiceNoteArgsTempo(in, out, tempo)
	})
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New(emptyOutputError)
	}
	return data, nil
}

// VideoToStickerAudio mengambil suara di dalam video lalu mengubahnya jadi
// Ogg Opus siap dipakai sebagai audio stiker bersuara. Video tanpa suara
// menghasilkan error.
func (f *FFmpeg) VideoToStickerAudio(ctx context.Context, video []byte) ([]byte, error) {
	bin, err := f.findBinary()
	if err != nil {
		return nil, err
	}
	data, err := f.convert(ctx, bin, "ashveil-sticker-audio-*", ".ogg", video, StickerAudioArgs)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New(emptyOutputError)
	}
	if len(data) > MaxStickerAudioBytes {
		return nil, ErrStickerAudioTooBig
	}
	return data, nil
}

// VideoToSticker mengubah video jadi stiker WebP animasi.
func (f *FFmpeg) VideoToSticker(ctx context.Context, video []byte) ([]byte, error) {
	if len(video) > MaxVideoStickerInput {
		return nil, ErrVideoTooBig
	}
	bin, err := f.findBinary()
	if err != nil {
		return nil, err
	}
	return makeVideoSticker(ctx, video, func(ctx context.Context, video []byte, quality int) ([]byte, error) {
		return f.convert(ctx, bin, "ashveil-sticker-*", ".webp", video, func(in, out string) []string {
			return VideoStickerArgs(quality, in, out)
		})
	})
}

type videoStickerRunner func(ctx context.Context, video []byte, quality int) ([]byte, error)

// makeVideoSticker mengubah video jadi stiker WebP animasi.
// Kalau hasil pertama melebihi 1 MB, kualitas diturunkan sekali; tetap besar = ErrStickerTooBig.
func makeVideoSticker(ctx context.Context, video []byte, run videoStickerRunner) ([]byte, error) {
	if len(video) > MaxVideoStickerInput {
		return nil, ErrVideoTooBig
	}
	for _, quality := range []int{75, 35} {
		out, err := run(ctx, video, quality)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 {
			return nil, errors.New(emptyOutputError)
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

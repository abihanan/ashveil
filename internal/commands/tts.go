package commands

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxTTSTextRunes = 500

// PrepareTTSText memilih teks yang dibacakan: argumen perintah, atau pesan
// yang di-reply kalau argumen kosong.
func PrepareTTSText(args, quoted string) (string, error) {
	text := strings.TrimSpace(args)
	if text == "" {
		text = strings.TrimSpace(quoted)
	}
	if text == "" {
		return "", errors.New("Pakai: .tts <teks> atau reply pesan yang mau dibacakan.")
	}
	if utf8.RuneCountInString(text) > MaxTTSTextRunes {
		return "", fmt.Errorf("Teks maksimal %d karakter.", MaxTTSTextRunes)
	}
	return text, nil
}

// StripTTSMarkdown membuang penanda format WhatsApp dari teks jawaban AI
// supaya tidak ikut dibacakan.
func StripTTSMarkdown(s string) string {
	r := strings.NewReplacer("*", "", "_", "", "~", "", "`", "")
	return strings.TrimSpace(r.Replace(s))
}

// NormalizeTTSTempo membatasi tempo ke rentang ffmpeg atempo (0.5-2.0);
// nilai 0/NaN/Inf dianggap normal (1).
func NormalizeTTSTempo(tempo float64) float64 {
	if tempo == 0 || math.IsNaN(tempo) || math.IsInf(tempo, 0) {
		return 1.0
	}
	if tempo < 0.5 {
		return 0.5
	}
	if tempo > 2.0 {
		return 2.0
	}
	return tempo
}

// VoiceNoteArgs membuat argumen ffmpeg untuk mengubah audio TTS menjadi voice note
// OGG/Opus mono 48 kHz dengan tempo normal.
func VoiceNoteArgs(input, output string) []string {
	return VoiceNoteArgsTempo(input, output, 1.0)
}

// VoiceNoteArgsTempo seperti VoiceNoteArgs, dengan tempo bicara (atempo)
// selain 1 ditambahkan sebagai filter audio.
func VoiceNoteArgsTempo(input, output string, tempo float64) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-i", input,
		"-vn",
		"-ar", "48000",
		"-ac", "1",
	}
	if t := NormalizeTTSTempo(tempo); t != 1.0 {
		args = append(args, "-filter:a", "atempo="+strconv.FormatFloat(t, 'f', -1, 64))
	}
	return append(args,
		"-c:a", "libopus",
		"-b:a", "32k",
		"-f", "ogg",
		output,
	)
}

// ConvertVoiceNote mengubah audio TTS menjadi OGG/Opus siap kirim sebagai pesan suara.
func ConvertVoiceNote(ctx context.Context, ffmpeg string, audio []byte) ([]byte, error) {
	return ConvertVoiceNoteTempo(ctx, ffmpeg, audio, 1.0)
}

// ConvertVoiceNoteTempo seperti ConvertVoiceNote, dengan tempo bicara
// (1 = normal, <1 lebih lambat, >1 lebih cepat; pitch tetap).
func ConvertVoiceNoteTempo(ctx context.Context, ffmpeg string, audio []byte, tempo float64) ([]byte, error) {
	dir, err := os.MkdirTemp("", "ashveil-tts-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	in := filepath.Join(dir, "in")
	out := filepath.Join(dir, "out.ogg")
	if err := os.WriteFile(in, audio, 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, ffmpeg, VoiceNoteArgsTempo(in, out, tempo)...)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg gagal: %w: %s", err, msg)
		}
		return nil, fmt.Errorf("ffmpeg gagal: %w", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("ffmpeg menghasilkan file kosong")
	}
	return data, nil
}

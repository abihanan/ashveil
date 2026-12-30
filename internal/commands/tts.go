package commands

import (
	"errors"
	"fmt"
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

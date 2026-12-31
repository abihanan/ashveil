package bot

import (
	"fmt"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/proto/waE2E"

	"ashveil/internal/ai"
)

const (
	maxInputTextRunes    = 4000
	maxInputCaptionRunes = 1024
	maxImagesPerRequest  = 1
	maxImageBytes        = ai.MaxImageBytes
)

// messageCaption mengambil caption media dari pesan; ok false untuk pesan teks.
func messageCaption(m *waE2E.Message) (string, bool) {
	if m == nil {
		return "", false
	}
	if x := m.GetImageMessage(); x != nil {
		return x.GetCaption(), true
	}
	if x := m.GetVideoMessage(); x != nil {
		return x.GetCaption(), true
	}
	if x := m.GetDocumentMessage(); x != nil {
		return x.GetCaption(), true
	}
	if x := m.GetAudioMessage(); x != nil {
		return x.GetCaption(), true
	}
	return "", false
}

// inputLimitError mengembalikan pesan penolakan kalau teks atau caption
// melebihi batas karakter.
func inputLimitError(m *waE2E.Message) string {
	if caption, ok := messageCaption(m); ok {
		if utf8.RuneCountInString(caption) > maxInputCaptionRunes {
			return fmt.Sprintf("Caption terlalu panjang (maksimal %d karakter).", maxInputCaptionRunes)
		}
		return ""
	}
	if utf8.RuneCountInString(messageText(m)) > maxInputTextRunes {
		return fmt.Sprintf("Pesan terlalu panjang (maksimal %d karakter).", maxInputTextRunes)
	}
	return ""
}

func imageTooBigText() string {
	return fmt.Sprintf("Gambar terlalu besar (maksimal %d MB).", maxImageBytes>>20)
}

func imageCountText() string {
	return fmt.Sprintf("Maksimal %d gambar per permintaan.", maxImagesPerRequest)
}

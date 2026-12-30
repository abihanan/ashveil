package commands

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/media"
)

// Batas audio stiker bersuara dari WhatsApp Web: klip Ogg Opus mono
// maks. 1 MB dan maks. 30 detik.
const (
	MaxStickerAudioBytes   = media.MaxStickerAudioBytes
	MaxStickerAudioSeconds = media.MaxStickerAudioSeconds

	// Format audio stiker bersuara wajib Ogg Opus (WhatsApp Web menolak format lain).
	StickerAudioMime = media.StickerAudioMime
)

var ErrStickerAudioTooBig = media.ErrStickerAudioTooBig

// OggOpusSeconds membaca durasi (detik, dibulatkan ke atas) dari granule
// position halaman Ogg terakhir; 0 kalau data tidak tampak seperti Ogg.
func OggOpusSeconds(data []byte) uint32 {
	idx := -1
	for i := len(data) - 4; i >= 0; i-- {
		if data[i] == 'O' && data[i+1] == 'g' && data[i+2] == 'g' && data[i+3] == 'S' {
			idx = i
			break
		}
	}
	if idx < 0 || idx+14 > len(data) {
		return 0
	}
	granule := int64(binary.LittleEndian.Uint64(data[idx+6 : idx+14]))
	if granule <= 0 {
		return 0
	}
	// Opus selalu memakai laju 48000 sampel per detik di granule Ogg.
	return uint32(math.Ceil(float64(granule) / 48000))
}

// ParseStickerChoice menormalkan jawaban pilihan: "1"/"gif"/"biasa" = stiker
// biasa (GIF animasi), "2"/"suara"/"sound" = stiker bersuara.
func ParseStickerChoice(text string) (sound bool, ok bool) {
	switch text {
	case "1", "gif", "stiker", "sticker", "biasa":
		return false, true
	case "2", "suara", "sound", "audio", "bersuara":
		return true, true
	}
	return false, false
}

// StickerChoicePrompt adalah teks pilihan ketika video bersuara dikirim
// untuk dijadikan stiker.
func StickerChoicePrompt() string {
	return "Video ini punya suara. Mau dijadikan apa?\n1. Stiker biasa (GIF)\n2. Stiker bersuara (suara diambil dari video)\nBalas 1 atau 2 (berlaku 2 menit)."
}

// SoundStickerMessage membungkus StickerMessage + AudioMessage menjadi pesan
// stiker bersuara WhatsApp: AudioStickerMessage -> StickerMessage yang
// AudioMessage-nya terisi, ditambah MessageSecret acak seperti WA Web.
func SoundStickerMessage(st *waE2E.StickerMessage, audio *waE2E.AudioMessage, animated bool) (*waE2E.Message, error) {
	if st == nil || audio == nil {
		return nil, errors.New("stiker atau audio kosong")
	}
	if audio.GetFileLength() > MaxStickerAudioBytes {
		return nil, ErrStickerAudioTooBig
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	if animated {
		st.IsAnimated = proto.Bool(true)
	}
	audio.Mimetype = proto.String(StickerAudioMime)
	st.Audio = &waE2E.StickerMessage_AudioMessage{AudioMessage: audio}
	return &waE2E.Message{
		AudioStickerMessage: &waE2E.FutureProofMessage{Message: &waE2E.Message{StickerMessage: st}},
		MessageContextInfo:  &waE2E.MessageContextInfo{MessageSecret: secret},
	}, nil
}

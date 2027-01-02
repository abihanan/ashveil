package commands

import (
	"bytes"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestParseStickerChoice(t *testing.T) {
	cases := map[string]struct {
		sound bool
		ok    bool
	}{
		"1":         {false, true},
		"gif":       {false, true},
		"2":         {true, true},
		"SUARA":     {false, false},
		"suara":     {true, true},
		"batal":     {false, false},
		"":          {false, false},
		"teks lain": {false, false},
	}
	for in, want := range cases {
		sound, ok := ParseStickerChoice(in)
		if sound != want.sound || ok != want.ok {
			t.Errorf("ParseStickerChoice(%q) = (%v, %v), mau (%v, %v)", in, sound, ok, want.sound, want.ok)
		}
	}
}

func TestSoundStickerMessage(t *testing.T) {
	st := &waE2E.StickerMessage{
		URL:        proto.String("https://mmg.whatsapp.net/sticker"),
		DirectPath: proto.String("/v/sticker"),
		Mimetype:   proto.String("image/webp"),
	}
	aud := &waE2E.AudioMessage{
		URL:        proto.String("https://mmg.whatsapp.net/audio"),
		DirectPath: proto.String("/v/audio"),
		FileLength: proto.Uint64(1234),
		Seconds:    proto.Uint32(3),
	}
	msg, err := SoundStickerMessage(st, aud, true)
	if err != nil {
		t.Fatal(err)
	}
	if msg.GetAudioStickerMessage() == nil {
		t.Fatal("pesan harus dibungkus AudioStickerMessage")
	}
	inner := msg.GetAudioStickerMessage().GetMessage().GetStickerMessage()
	if inner == nil || inner.GetAudioMessage() == nil {
		t.Fatal("StickerMessage di dalamnya harus punya AudioMessage")
	}
	if inner.GetDirectPath() != "/v/sticker" {
		t.Errorf("directPath stiker = %q", inner.GetDirectPath())
	}
	if inner.GetAudioMessage().GetMimetype() != StickerAudioMime {
		t.Errorf("mimetype audio = %q, mau %q", inner.GetAudioMessage().GetMimetype(), StickerAudioMime)
	}
	if !inner.GetIsAnimated() {
		t.Error("stiker animasi harus IsAnimated=true")
	}
	if inner.GetAudioMessage().GetSeconds() != 3 {
		t.Errorf("seconds = %d", inner.GetAudioMessage().GetSeconds())
	}
	if len(msg.GetMessageContextInfo().GetMessageSecret()) != 32 {
		t.Error("MessageSecret harus 32 byte")
	}
	if bytes.Equal(msg.GetMessageContextInfo().GetMessageSecret(), inner.GetAudioMessage().GetMediaKey()) {
		t.Error("MessageSecret tidak boleh sama dengan media key")
	}
}

func TestSoundStickerMessageTooBig(t *testing.T) {
	st := &waE2E.StickerMessage{}
	aud := &waE2E.AudioMessage{FileLength: proto.Uint64(MaxStickerAudioBytes + 1)}
	if _, err := SoundStickerMessage(st, aud, false); err != ErrStickerAudioTooBig {
		t.Errorf("err = %v, mau ErrStickerAudioTooBig", err)
	}
}

func TestSoundStickerMessageNil(t *testing.T) {
	if _, err := SoundStickerMessage(nil, nil, false); err == nil {
		t.Error("stiker/audio kosong harus error")
	}
}

func TestOggOpusSeconds(t *testing.T) {
	// Halaman Ogg minimal: "OggS" + 2 byte + granule 8 byte (little endian) ...
	page := func(granule uint64) []byte {
		b := make([]byte, 27)
		copy(b[0:4], "OggS")
		for i := 0; i < 8; i++ {
			b[6+i] = byte(granule >> (8 * i))
		}
		return b
	}
	if got := OggOpusSeconds(append(append([]byte{}, page(0)...), page(48000)...)); got != 1 {
		t.Errorf("OggOpusSeconds = %d, mau 1", got)
	}
	if got := OggOpusSeconds(append(append([]byte{}, page(0)...), page(103679)...)); got != 3 {
		t.Errorf("OggOpusSeconds = %d, mau 3", got)
	}
	if got := OggOpusSeconds([]byte("bukan ogg")); got != 0 {
		t.Errorf("OggOpusSeconds(non-ogg) = %d, mau 0", got)
	}
}

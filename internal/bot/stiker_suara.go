package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/commands"
	"ashveil/internal/media"
)

const (
	stickerPendingLimit    = 20
	stickerPendingMaxBytes = 64 << 20
	stickerChoiceTimeout   = 2 * time.Minute
)

type stickerChoiceAction int

const (
	stickerChoiceInvalid stickerChoiceAction = iota
	stickerChoiceGif
	stickerChoiceSound
	stickerChoiceCancel
)

// stickerPending menyimpan video yang menunggu dipilih mau dijadikan stiker
// biasa (GIF) atau stiker bersuara. Video disimpan di memori sementara
// (maks. 2 menit) supaya tidak perlu diunduh ulang.
type stickerPending struct {
	video   []byte
	expires time.Time
}

func stickerPendingKey(info types.MessageInfo) string {
	return walletID(info) + "|" + info.Chat.ToNonAD().String()
}

func (b *bot) cleanupStickerPendingLocked(now time.Time) {
	for key, p := range b.stickerPending {
		if !now.Before(p.expires) {
			delete(b.stickerPending, key)
		}
	}
}

func (b *bot) stickerPendingBytesLocked() int {
	total := 0
	for _, p := range b.stickerPending {
		total += len(p.video)
	}
	return total
}

func (b *bot) setStickerPending(info types.MessageInfo, video []byte) {
	b.stickerMu.Lock()
	defer b.stickerMu.Unlock()
	if b.stickerPending == nil {
		b.stickerPending = map[string]*stickerPending{}
	}
	now := time.Now()
	b.cleanupStickerPendingLocked(now)
	b.stickerPending[stickerPendingKey(info)] = &stickerPending{
		video:   video,
		expires: now.Add(stickerChoiceTimeout),
	}
	// Batasi jumlah dan total memori yang tertahan.
	for len(b.stickerPending) > 1 &&
		(len(b.stickerPending) > stickerPendingLimit ||
			b.stickerPendingBytesLocked() > stickerPendingMaxBytes) {
		var oldestKey string
		var oldest time.Time
		for key, p := range b.stickerPending {
			if oldestKey == "" || p.expires.Before(oldest) {
				oldestKey, oldest = key, p.expires
			}
		}
		delete(b.stickerPending, oldestKey)
	}
}

// consumeStickerChoice mengambil video tertunda kalau teks adalah pilihan
// yang valid (1/gif, 2/suara, atau batal). Teks lain dibiarkan jatuh ke
// pemrosesan biasa dan pilihannya tetap menunggu sampai kedaluwarsa.
func (b *bot) consumeStickerChoice(info types.MessageInfo, text string) (video []byte, action stickerChoiceAction, ok bool) {
	b.stickerMu.Lock()
	defer b.stickerMu.Unlock()
	key := stickerPendingKey(info)
	p, exists := b.stickerPending[key]
	if !exists {
		return nil, stickerChoiceInvalid, false
	}
	if !time.Now().Before(p.expires) {
		delete(b.stickerPending, key)
		return nil, stickerChoiceInvalid, false
	}
	choice := strings.ToLower(strings.TrimSpace(text))
	switch choice {
	case "batal", "cancel", "0", "tidak":
		delete(b.stickerPending, key)
		return nil, stickerChoiceCancel, true
	}
	sound, valid := commands.ParseStickerChoice(choice)
	if !valid {
		return nil, stickerChoiceInvalid, false
	}
	delete(b.stickerPending, key)
	if sound {
		return p.video, stickerChoiceSound, true
	}
	return p.video, stickerChoiceGif, true
}

// stickerAudioErrorText menerjemahkan error audio stiker ke pesan pengguna.
func stickerAudioErrorText(err error) string {
	switch {
	case errors.Is(err, media.ErrStickerAudioTooBig):
		return "ukuran suara melebihi 1 MB. Kirim .sticker gif untuk stiker biasa."
	case err != nil && strings.Contains(err.Error(), "Output file does not contain any stream"):
		return "video ini tidak punya suara. Kirim .sticker gif untuk stiker biasa."
	}
	return "suara video tidak bisa diambil. Kirim .sticker gif untuk stiker biasa."
}

// handleStickerChoice menangani balasan "1" (GIF) / "2" (bersuara) / "batal"
// untuk video yang sudah dikirim ke .sticker.
func (b *bot) handleStickerChoice(ctx context.Context, evt *events.Message, chat types.JID, text string, info types.MessageInfo) (bool, error) {
	video, action, ok := b.consumeStickerChoice(info, text)
	if !ok {
		return false, nil
	}
	if action == stickerChoiceCancel {
		return true, b.replyText(ctx, chat, evt, "Pilihan stiker dibatalkan.")
	}
	if err := b.media.Check(); err != nil {
		return true, errors.New("ffmpeg tidak ditemukan")
	}
	sctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	var audio []byte
	if action == stickerChoiceSound {
		var err error
		audio, err = b.media.VideoToStickerAudio(sctx, video)
		if err != nil {
			fmt.Println("[error] ambil suara video stiker:", err)
			return true, b.replyText(sctx, chat, evt, "Suara video tidak bisa diambil: "+stickerAudioErrorText(err))
		}
	}
	return true, b.finishVideoSticker(sctx, chat, evt, video, audio)
}

// finishVideoSticker membuat stiker WebP dari video, lalu mengirimnya sebagai
// stiker bersuara kalau audio (Ogg Opus) disertakan.
func (b *bot) finishVideoSticker(ctx context.Context, chat types.JID, evt *events.Message, video, audio []byte) error {
	sticker, err := b.media.VideoToSticker(ctx, video)
	if err != nil {
		switch {
		case errors.Is(err, media.ErrVideoTooBig):
			return b.replyText(ctx, chat, evt, "Video terlalu besar (maksimal 16 MB).")
		case errors.Is(err, media.ErrStickerTooBig):
			return b.replyText(ctx, chat, evt, "Stiker video terlalu besar (maksimal 1 MB). Coba video yang lebih pendek.")
		}
		return err
	}
	sticker = b.stickerExif(sticker)
	if len(audio) > 0 {
		return b.sendSoundSticker(ctx, chat, evt, sticker, audio, true)
	}
	return b.sendSticker(ctx, chat, evt, sticker, true)
}

// sendSoundSticker mengunggah stiker dan audio Ogg Opus terpisah, lalu
// mengirimkannya sebagai pesan AudioStickerMessage.
func (b *bot) sendSoundSticker(ctx context.Context, chat types.JID, evt *events.Message, sticker, audio []byte, animated bool) error {
	if len(audio) > media.MaxStickerAudioBytes {
		return b.replyText(ctx, chat, evt, "Suara video terlalu besar untuk stiker bersuara (maksimal 1 MB). Kirim .sticker gif untuk stiker biasa.")
	}
	sresp, err := b.wa.Upload(ctx, sticker, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	aresp, err := b.wa.Upload(ctx, audio, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	st := &waE2E.StickerMessage{
		URL:           proto.String(sresp.URL),
		DirectPath:    proto.String(sresp.DirectPath),
		MediaKey:      sresp.MediaKey,
		FileSHA256:    sresp.FileSHA256,
		FileEncSHA256: sresp.FileEncSHA256,
		FileLength:    proto.Uint64(sresp.FileLength),
		Mimetype:      proto.String("image/webp"),
		Width:         proto.Uint32(512),
		Height:        proto.Uint32(512),
		ContextInfo:   quoteContext(evt),
	}
	aud := &waE2E.AudioMessage{
		URL:           proto.String(aresp.URL),
		DirectPath:    proto.String(aresp.DirectPath),
		MediaKey:      aresp.MediaKey,
		FileSHA256:    aresp.FileSHA256,
		FileEncSHA256: aresp.FileEncSHA256,
		FileLength:    proto.Uint64(aresp.FileLength),
		Seconds:       proto.Uint32(commands.OggOpusSeconds(audio)),
	}
	msg, err := commands.SoundStickerMessage(st, aud, animated)
	if err != nil {
		return err
	}
	err = b.wa.SendMessage(ctx, chat, msg)
	return err
}

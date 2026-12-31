package bot

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	_ "golang.org/x/image/webp"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/commands"
	"ashveil/internal/logx"
)

const maxMediaBytes = 50 << 20

type mediaSrc struct {
	media whatsmeow.DownloadableMessage
	mime  string
	kind  string
}

func findMedia(m *waE2E.Message) (mediaSrc, bool) {
	m = unwrap(m)
	if m == nil {
		return mediaSrc{}, false
	}
	if img := m.GetImageMessage(); img != nil {
		mime := img.GetMimetype()
		if mime == "" {
			mime = "image/jpeg"
		}
		return mediaSrc{media: img, mime: mime, kind: "image"}, true
	}
	if v := m.GetVideoMessage(); v != nil {
		mime := v.GetMimetype()
		if mime == "" {
			mime = "video/mp4"
		}
		return mediaSrc{media: v, mime: mime, kind: "video"}, true
	}
	if a := m.GetAudioMessage(); a != nil {
		mime := a.GetMimetype()
		if mime == "" {
			mime = "audio/mp4"
		}
		return mediaSrc{media: a, mime: mime, kind: "audio"}, true
	}
	if d := m.GetDocumentMessage(); d != nil {
		mime := d.GetMimetype()
		if mime == "" {
			mime = "application/octet-stream"
		}
		return mediaSrc{media: d, mime: mime, kind: "document"}, true
	}
	if st := m.GetStickerMessage(); st != nil {
		return mediaSrc{media: st, mime: "image/webp", kind: "sticker"}, true
	}
	return mediaSrc{}, false
}

// mediaSource: media dari pesan ini sendiri (caption) atau dari pesan yang di-reply.
func mediaSource(m *waE2E.Message) (mediaSrc, bool) {
	if src, ok := findMedia(m); ok {
		return src, true
	}
	if ci := contextInfo(m); ci != nil {
		if src, ok := findMedia(ci.GetQuotedMessage()); ok {
			return src, true
		}
	}
	return mediaSrc{}, false
}

func safeMediaPath(p string) bool {
	clean := filepath.Clean(p)
	if clean == "media" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return false
	}
	prefix := "media" + string(filepath.Separator)
	return strings.HasPrefix(clean, prefix)
}

func mimeForExt(path string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")) {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "webp":
		return "image/webp"
	case "gif":
		return "image/gif"
	case "mp4":
		return "video/mp4"
	case "webm":
		return "video/webm"
	case "mkv":
		return "video/x-matroska"
	case "mov":
		return "video/quicktime"
	case "3gp":
		return "video/3gpp"
	case "flv":
		return "video/x-flv"
	case "mp3":
		return "audio/mpeg"
	case "ogg":
		return "audio/ogg"
	case "opus":
		return "audio/ogg"
	case "m4a":
		return "audio/mp4"
	case "wav":
		return "audio/wav"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	case "pdf":
		return "application/pdf"
	case "zip":
		return "application/zip"
	}
	return "application/octet-stream"
}

func wrapViewOnce(msg *waE2E.Message) *waE2E.Message {
	return &waE2E.Message{
		ViewOnceMessageV2: &waE2E.FutureProofMessage{Message: msg},
	}
}

func (b *bot) sendImage(ctx context.Context, chat types.JID, evt *events.Message, data []byte, mime, caption string, viewOnce bool) error {
	if mime == "" {
		mime = "image/jpeg"
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	resp, err := b.wa.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	img := &waE2E.ImageMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileSHA256:    resp.FileSHA256,
		FileEncSHA256: resp.FileEncSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Mimetype:      proto.String(mime),
		Caption:       proto.String(caption),
		ContextInfo:   quoteContext(evt),
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		img.Width = proto.Uint32(uint32(cfg.Width))
		img.Height = proto.Uint32(uint32(cfg.Height))
	}
	msg := &waE2E.Message{ImageMessage: img}
	if viewOnce {
		img.ViewOnce = proto.Bool(true)
		msg = wrapViewOnce(msg)
	}
	err = b.wa.SendMessage(ctx, chat, msg)
	return err
}

func (b *bot) sendVideo(ctx context.Context, chat types.JID, evt *events.Message, data []byte, mime string, seconds uint32, caption string, viewOnce bool) error {
	if mime == "" {
		mime = "video/mp4"
	}
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	resp, err := b.wa.Upload(ctx, data, whatsmeow.MediaVideo)
	if err != nil {
		return err
	}
	vid := &waE2E.VideoMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileSHA256:    resp.FileSHA256,
		FileEncSHA256: resp.FileEncSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Mimetype:      proto.String(mime),
		Caption:       proto.String(caption),
		ContextInfo:   quoteContext(evt),
	}
	if seconds > 0 {
		vid.Seconds = proto.Uint32(seconds)
	}
	msg := &waE2E.Message{VideoMessage: vid}
	if viewOnce {
		vid.ViewOnce = proto.Bool(true)
		msg = wrapViewOnce(msg)
	}
	err = b.wa.SendMessage(ctx, chat, msg)
	return err
}

func (b *bot) sendAudio(ctx context.Context, chat types.JID, evt *events.Message, data []byte, mime string) error {
	return b.sendAudioPTT(ctx, chat, evt, data, mime, false)
}

func (b *bot) sendAudioPTT(ctx context.Context, chat types.JID, evt *events.Message, data []byte, mime string, ptt bool) error {
	if mime == "" {
		mime = "audio/mp4"
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	resp, err := b.wa.Upload(ctx, data, whatsmeow.MediaAudio)
	if err != nil {
		return err
	}
	aud := &waE2E.AudioMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileSHA256:    resp.FileSHA256,
		FileEncSHA256: resp.FileEncSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Mimetype:      proto.String(mime),
		PTT:           proto.Bool(ptt),
		ContextInfo:   quoteContext(evt),
	}
	err = b.wa.SendMessage(ctx, chat, &waE2E.Message{AudioMessage: aud})
	return err
}

func (b *bot) sendDocument(ctx context.Context, chat types.JID, evt *events.Message, data []byte, mime, filename, caption string) error {
	if mime == "" {
		mime = "application/octet-stream"
	}
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	resp, err := b.wa.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return fmt.Errorf("upload dokumen: %w", err)
	}
	doc := &waE2E.DocumentMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		FileSHA256:    resp.FileSHA256,
		FileEncSHA256: resp.FileEncSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Mimetype:      proto.String(mime),
		FileName:      proto.String(filename),
		Title:         proto.String(filename),
		Caption:       proto.String(caption),
		ContextInfo:   quoteContext(evt),
	}
	err = b.wa.SendMessage(ctx, chat, &waE2E.Message{DocumentMessage: doc})
	if err != nil {
		return fmt.Errorf("kirim dokumen: %w", err)
	}
	return nil
}

func (b *bot) handleAddMedia(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	name, ok := commands.NormalizeMediaName(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .addmedia <nama> (huruf kecil, angka, - atau _, maks. 32 karakter).")
	}
	if _, exists, err := b.mediaStore.GetMedia(name); err != nil {
		return err
	} else if exists {
		return b.replyText(ctx, chat, evt, "Nama media sudah ada. Hapus dulu dengan .delmedia "+name)
	}
	src, ok := mediaSource(evt.Message)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kirim media dengan caption .addmedia <nama>, atau reply media dengan .addmedia <nama>.")
	}
	dctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	buf, err := b.wa.Download(dctx, src.media)
	if err != nil {
		return err
	}
	if len(buf) > maxMediaBytes {
		return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
	}
	ext := commands.MediaExt(src.mime)
	path := commands.MediaPath(name, ext)
	if err := os.MkdirAll("media", 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		return err
	}
	if err := b.mediaStore.AddMedia(name, src.kind, path); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Media %s disimpan. Ketik nama medianya untuk mengirim ulang.", name))
}

func (b *bot) handleDelMedia(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	name, ok := commands.NormalizeMediaName(args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .delmedia <nama>")
	}
	m, found, err := b.mediaStore.GetMedia(name)
	if err != nil {
		return err
	}
	if !found {
		return b.replyText(ctx, chat, evt, "Media tidak ditemukan.")
	}
	if safeMediaPath(m.Path) {
		if err := os.Remove(m.Path); err != nil && !os.IsNotExist(err) {
			logx.Errorf("hapus file media: %v", err)
		}
	}
	if err := b.mediaStore.DeleteMedia(name); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "Media "+name+" sudah dihapus.")
}

func (b *bot) handleListMedia(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	list, err := b.mediaStore.ListMedia()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada media.")
	}
	var sb strings.Builder
	sb.WriteString("Daftar media:\n")
	for _, m := range list {
		sb.WriteString(fmt.Sprintf("• %s (%s)\n", m.Name, m.Kind))
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

// trySendMediaName mengirim media kalau teks sama persis dengan nama media.
func (b *bot) trySendMediaName(ctx context.Context, evt *events.Message, chat types.JID, text string) (bool, error) {
	name, ok := commands.NormalizeMediaName(text)
	if !ok {
		return false, nil
	}
	m, found, err := b.mediaStore.GetMedia(name)
	if err != nil || !found {
		return false, err
	}
	if !safeMediaPath(m.Path) {
		return true, b.replyText(ctx, chat, evt, "File media tidak ditemukan.")
	}
	data, err := os.ReadFile(m.Path)
	if err != nil {
		return true, b.replyText(ctx, chat, evt, "File media tidak ditemukan.")
	}
	mime := mimeForExt(m.Path)
	switch m.Kind {
	case "image":
		err = b.sendImage(ctx, chat, evt, data, mime, "", false)
	case "video":
		err = b.sendVideo(ctx, chat, evt, data, mime, 0, "", false)
	case "audio":
		err = b.sendAudio(ctx, chat, evt, data, mime)
	case "sticker":
		err = b.sendSticker(ctx, chat, evt, data, bytes.Contains(data, []byte("ANIM")))
	default:
		err = b.sendDocument(ctx, chat, evt, data, mime, filepath.Base(m.Path), "")
	}
	if err == nil {
		logx.Successf("media %s dikirim chat=%s %s", name, chatKind(chat.Server == types.GroupServer, chat), senderInfo(evt.Info))
	}
	return true, err
}

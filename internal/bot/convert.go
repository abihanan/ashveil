package bot

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
)

func (b *bot) stickerExif(sticker []byte) []byte {
	pack, _ := b.db.GetSetting(settingPackname)
	author, _ := b.db.GetSetting(settingAuthor)
	if pack == "" && author == "" {
		return sticker
	}
	out, err := commands.ApplyExif(sticker, pack, author)
	if err != nil {
		fmt.Println("[error] pasang exif stiker:", err)
		return sticker
	}
	return out
}

func (b *bot) handleSetExif(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	if !b.isOwner(evt.Info) {
		return nil
	}
	text := strings.TrimSpace(args)
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .setexif packname|author")
	}
	parts := strings.SplitN(text, "|", 2)
	pack := strings.TrimSpace(parts[0])
	author := ""
	if len(parts) > 1 {
		author = strings.TrimSpace(parts[1])
	}
	if pack == "" && author == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .setexif packname|author")
	}
	if utf8.RuneCountInString(pack) > 128 || utf8.RuneCountInString(author) > 128 {
		return b.replyText(ctx, chat, evt, "Packname/author maksimal 128 karakter.")
	}
	if err := b.db.SetSetting(settingPackname, pack); err != nil {
		return err
	}
	if err := b.db.SetSetting(settingAuthor, author); err != nil {
		return err
	}
	showAuthor := author
	if showAuthor == "" {
		showAuthor = "-"
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Exif stiker diubah.\nPackname: %s\nAuthor: %s", pack, showAuthor))
}

func (b *bot) handleToOnce(ctx context.Context, evt *events.Message, chat types.JID) error {
	if vs, ok := videoSource(evt.Message); ok {
		dctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.client.Download(dctx, vs.media)
		if err != nil {
			return err
		}
		if len(buf) > maxMediaBytes {
			return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
		}
		return b.sendVideo(dctx, chat, evt, buf, "video/mp4", vs.seconds, "Here you go!", true)
	}
	if src, ok := imageSource(evt.Message); ok && src.mime != "image/webp" {
		dctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.client.Download(dctx, src.media)
		if err != nil {
			return err
		}
		if len(buf) > maxMediaBytes {
			return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
		}
		return b.sendImage(dctx, chat, evt, buf, src.mime, "Here you go!", true)
	}
	return b.replyText(ctx, chat, evt, "Kirim gambar/video dengan caption .toonce, atau reply gambar/video dengan .toonce.")
}

func (b *bot) handleToQR(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	text := strings.TrimSpace(args)
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .toqr <teks atau link>")
	}
	png, err := commands.MakeQR(text)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Teks terlalu panjang atau tidak bisa dijadikan QR (maks. 1500 karakter).")
	}
	return b.sendImage(ctx, chat, evt, png, "image/png", "Here you go!", false)
}

// handleSetPP mengganti foto profil bot lewat IQ mentah karena whatsmeow
// versi ini belum menyediakan fungsi publik untuk foto profil sendiri.
func (b *bot) handleSetPP(ctx context.Context, evt *events.Message, chat types.JID) error {
	if !b.isOwner(evt.Info) {
		return nil
	}
	src, ok := imageSource(evt.Message)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kirim gambar dengan caption .setpp atau reply gambar dengan .setpp.")
	}
	dctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	buf, err := b.client.Download(dctx, src.media)
	if err != nil {
		return err
	}
	jpeg, err := commands.ToJPEG(buf)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Gambar tidak bisa dipakai sebagai foto profil.")
	}
	if err := b.setProfilePhotoRaw(dctx, jpeg); err != nil {
		fmt.Println("[error] ganti foto profil:", err)
		return b.replyText(ctx, chat, evt, "Gagal mengganti foto profil bot.")
	}
	return b.replyText(ctx, chat, evt, "Foto profil bot sudah diganti.")
}

func (b *bot) setProfilePhotoRaw(ctx context.Context, jpeg []byte) error {
	di := b.client.DangerousInternals()
	id := b.client.GenerateMessageID()
	ch := di.WaitResponse(id)
	attrs := binary.Attrs{
		"id":    id,
		"to":    types.ServerJID.String(),
		"type":  "set",
		"xmlns": "w:profile:picture",
	}
	if own := b.client.Store.GetJID(); !own.IsEmpty() {
		attrs["target"] = own.ToNonAD().String()
	}
	node := binary.Node{
		Tag:   "iq",
		Attrs: attrs,
		Content: []binary.Node{{
			Tag:     "picture",
			Attrs:   binary.Attrs{"type": "image"},
			Content: jpeg,
		}},
	}
	if err := di.SendNode(ctx, node); err != nil {
		di.CancelResponse(id, ch)
		return err
	}
	select {
	case resp := <-ch:
		if resp == nil {
			return fmt.Errorf("respons kosong")
		}
		if typ, _ := resp.Attrs["type"].(string); typ == "error" {
			return fmt.Errorf("IQ error")
		}
		return nil
	case <-ctx.Done():
		di.CancelResponse(id, ch)
		return ctx.Err()
	}
}

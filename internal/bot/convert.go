package bot

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"ashveil/internal/commands"
)

const (
	settingPackname = "packname"
	settingAuthor   = "author"
)

func (b *bot) stickerExif(sticker []byte) []byte {
	pack, _ := b.settings.GetSetting(settingPackname)
	author, _ := b.settings.GetSetting(settingAuthor)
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

func (b *bot) handleSetExif(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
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
	if err := b.settings.SetSetting(settingPackname, pack); err != nil {
		return err
	}
	if err := b.settings.SetSetting(settingAuthor, author); err != nil {
		return err
	}
	showAuthor := author
	if showAuthor == "" {
		showAuthor = "-"
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Exif stiker diubah.\nPackname: %s\nAuthor: %s", pack, showAuthor))
}

func (b *bot) handleToOnce(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if vs, ok := videoSource(evt.Message); ok {
		dctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		buf, err := b.wa.Download(dctx, vs.media)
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
		buf, err := b.wa.Download(dctx, src.media)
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

func (b *bot) handleToQR(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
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
func (b *bot) handleSetPP(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.isOwner(evt.Info) {
		return nil
	}
	src, ok := imageSource(evt.Message)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kirim gambar dengan caption .setpp atau reply gambar dengan .setpp.")
	}
	dctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	buf, err := b.wa.Download(dctx, src.media)
	if err != nil {
		return err
	}
	jpeg, err := commands.ToJPEG(buf)
	if err != nil {
		return b.replyText(ctx, chat, evt, "Gambar tidak bisa dipakai sebagai foto profil.")
	}
	if err := b.setProfilePhoto(dctx, jpeg); err != nil {
		fmt.Println("[error] ganti foto profil:", err)
		return b.replyText(ctx, chat, evt, "Gagal mengganti foto profil bot.")
	}
	return b.replyText(ctx, chat, evt, "Foto profil bot sudah diganti.")
}

func (b *bot) setProfilePhoto(ctx context.Context, jpeg []byte) error {
	if b.wa == nil {
		return fmt.Errorf("koneksi WhatsApp belum siap")
	}
	return b.wa.SetProfilePhoto(ctx, jpeg)
}

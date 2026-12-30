package bot

import (
	"fmt"
	"strings"

	"ashveil/internal/commands"
)

const settingSaweriaURL = "saweria_url"

func (b *bot) saweriaURL() string {
	if b.settings != nil {
		if v, err := b.settings.GetSetting(settingSaweriaURL); err == nil && strings.TrimSpace(v) != "" {
			if u, nerr := commands.NormalizeSaweriaURL(v); nerr == nil {
				return u
			}
		}
	}
	if strings.TrimSpace(b.cfg.SaweriaURL) != "" {
		if u, err := commands.NormalizeSaweriaURL(b.cfg.SaweriaURL); err == nil {
			return u
		}
	}
	return ""
}

func (b *bot) handleDonasi(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	url := b.saweriaURL()
	if url == "" {
		msg := "Link donasi Saweria belum diatur oleh owner."
		if b.isOwner(evt.Info) {
			msg += "\nAtur dengan: .setsaweria <link_atau_username>"
		}
		return b.replyText(ctx, chat, evt, msg)
	}
	caption := fmt.Sprintf("☕ *Dukung Bot %s via Saweria*\nTerima kasih buat kamu yang mau bantu biaya server & pengembangan bot!\n\n🔗 %s\n(Scan QR di atas atau klik link di bawahnya)", b.aiSettings.defaultAIName(), url)
	png, err := commands.MakeQR(url)
	if err != nil {
		return b.replyText(ctx, chat, evt, caption)
	}
	return b.sendImage(ctx, chat, evt, png, "image/png", caption, false)
}

func (b *bot) handleSetSaweria(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.isOwner(evt.Info) {
		return nil
	}
	raw := strings.TrimSpace(args)
	if raw == "" {
		cur := b.saweriaURL()
		if cur == "" {
			cur = "(belum diatur)"
		}
		return b.replyText(ctx, chat, evt, "Link Saweria sekarang: "+cur+"\nPakai: .setsaweria <https://saweria.co/username | username> atau .setsaweria reset")
	}
	if strings.EqualFold(raw, "reset") || strings.EqualFold(raw, "hapus") {
		if err := b.settings.SetSetting(settingSaweriaURL, ""); err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "Link Saweria di database dihapus.")
	}
	u, err := commands.NormalizeSaweriaURL(raw)
	if err != nil {
		return b.replyText(ctx, chat, evt, err.Error())
	}
	if err := b.settings.SetSetting(settingSaweriaURL, u); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "Link Saweria disimpan: "+u)
}

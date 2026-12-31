package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func afkKeysForInfo(info types.MessageInfo) []string {
	keys := []string{walletID(info)}
	for _, j := range []types.JID{info.Sender, info.SenderAlt} {
		if j.IsEmpty() {
			continue
		}
		keys = append(keys, j.ToNonAD().String(), guard.UserPart(j.String()))
	}
	return dedupeStrings(keys)
}

func afkJIDKeys(raw string) []string {
	return dedupeStrings([]string{raw, guard.UserPart(raw)})
}

func (b *bot) findAFK(keys []string) (reason string, since int64, ok bool) {
	for _, k := range keys {
		a, found, err := b.afk.GetAFK(k)
		if err != nil {
			logx.Errorf("baca AFK: %v", err)
			continue
		}
		if found {
			return a.Reason, a.Since, true
		}
	}
	return "", 0, false
}

func (b *bot) handleAFK(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	keys := afkKeysForInfo(evt.Info)
	if _, _, ok := b.findAFK(keys); ok {
		return b.replyText(ctx, chat, evt, "Kamu sudah AFK sebelumnya.")
	}
	reason := strings.TrimSpace(args)
	if reason == "" {
		reason = "Tidak ada alasan."
	}
	now := time.Now().UnixMilli()
	for _, k := range keys {
		if err := b.afk.SetAFK(k, now, reason); err != nil {
			return err
		}
	}
	logx.Infof("AFK diatur chat=%s %s", chatKind(r.isGroup, chat), senderInfo(evt.Info))
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu sekarang AFK.\nAlasan: %s", reason))
}

// clearAFKIfSet menghapus status AFK pengirim saat dia mengirim pesan lagi.
func (b *bot) clearAFKIfSet(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) {
	keys := afkKeysForInfo(info)
	reason, since, ok := b.findAFK(keys)
	if !ok {
		return
	}
	for _, k := range keys {
		if err := b.afk.ClearAFK(k); err != nil {
			logx.Errorf("hapus AFK: %v", err)
		}
	}
	dur := time.Duration(time.Now().UnixMilli()-since) * time.Millisecond
	logx.Infof("AFK selesai setelah %s chat=%s %s", formatDuration(dur), chatKind(chat.Server == types.GroupServer, chat), senderInfo(info))
	text := fmt.Sprintf("Kamu kembali dari AFK setelah %s.", formatDuration(dur))
	if strings.TrimSpace(reason) != "" {
		text += "\nAlasan sebelumnya: " + reason
	}
	if err := b.replyText(ctx, chat, evt, text); err != nil {
		logx.Errorf("balas AFK kembali: %v", err)
	}
}

// afkMentionNotice membalas peringatan kalau member yang di-tag/di-reply
// sedang AFK. Mengembalikan true kalau pesan sudah dibalas.
func (b *bot) afkMentionNotice(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) bool {
	ci := contextInfo(evt.Message)
	if ci == nil {
		return false
	}
	senderKeys := map[string]bool{}
	for _, k := range afkKeysForInfo(info) {
		senderKeys[k] = true
	}
	botUsers := b.botUserParts()
	isBot := func(raw string) bool {
		u := guard.UserPart(raw)
		for _, b := range botUsers {
			if u != "" && u == b {
				return true
			}
		}
		return false
	}

	var targets []string
	targets = append(targets, ci.GetMentionedJID()...)
	if p := strings.TrimSpace(ci.GetParticipant()); p != "" {
		targets = append(targets, p)
	}
	seen := map[string]bool{}
	for _, raw := range targets {
		if raw == "" || seen[raw] || isBot(raw) {
			continue
		}
		seen[raw] = true
		keys := afkJIDKeys(raw)
		skip := false
		for _, k := range keys {
			if senderKeys[k] {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		if reason, _, ok := b.findAFK(keys); ok {
			logx.Infof("notifikasi AFK mention chat=%s", chatKind(chat.Server == types.GroupServer, chat))
			text := "Jangan tag, dia sedang AFK."
			if strings.TrimSpace(reason) != "" {
				text += "\nAlasan: " + reason
			}
			if err := b.replyText(ctx, chat, evt, text); err != nil {
				logx.Errorf("balas AFK mention: %v", err)
			}
			return true
		}
	}
	return false
}

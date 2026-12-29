package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

const announcementPrefix = "📢 *PENGUMUMAN*\n\n"

// jeda antar grup supaya pengiriman massal tidak dianggap spam.
const announcementDelay = 1500 * time.Millisecond

func formatAnnouncement(args string) string {
	text := strings.TrimSpace(args)
	if text == "" {
		return ""
	}
	return announcementPrefix + text
}

func (b *bot) joinedGroupJIDs(ctx context.Context) ([]types.JID, error) {
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	groups, err := b.client.GetJoinedGroups(gctx)
	if err != nil {
		return nil, err
	}
	targets := make([]types.JID, 0, len(groups))
	for _, g := range groups {
		if g != nil && !g.JID.IsEmpty() {
			targets = append(targets, g.JID)
		}
	}
	return targets, nil
}

func (b *bot) broadcastToGroups(ctx context.Context, targets []types.JID, text string) (sent, failed int) {
sendLoop:
	for i, jid := range targets {
		if err := b.sendText(ctx, jid, text); err != nil {
			failed++
			fmt.Println("[error] kirim pengumuman:", err)
		} else {
			sent++
		}
		if i == len(targets)-1 {
			break
		}
		select {
		case <-ctx.Done():
			failed += len(targets) - i - 1
			break sendLoop
		case <-time.After(announcementDelay):
		}
	}
	return sent, failed
}

func broadcastSummary(prefix string, sent, failed int) string {
	msg := fmt.Sprintf("%s: %d berhasil", prefix, sent)
	if failed > 0 {
		msg += fmt.Sprintf(", %d gagal", failed)
	}
	return msg
}

func (b *bot) handleAnnounce(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	if !b.isOwner(evt.Info) {
		return nil
	}
	text := formatAnnouncement(args)
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .announce <teks pengumuman>")
	}
	targets, err := b.joinedGroupJIDs(ctx)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return b.replyText(ctx, chat, evt, "Bot belum tergabung di grup mana pun.")
	}
	if err := b.replyText(ctx, chat, evt, fmt.Sprintf("Mengirim pengumuman ke %d grup...", len(targets))); err != nil {
		return err
	}
	sent, failed := b.broadcastToGroups(ctx, targets, text)
	return b.sendText(ctx, chat, broadcastSummary("Pengumuman selesai dikirim", sent, failed))
}

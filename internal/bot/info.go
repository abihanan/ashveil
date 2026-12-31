package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ashveil/internal/logx"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func wibLocation() *time.Location {
	return time.FixedZone("WIB", 7*3600)
}

func (b *bot) markRead(ctx context.Context, info types.MessageInfo) {
	mctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sender := info.Sender.ToNonAD()
	if !info.IsGroup && info.Chat.Server != types.GroupServer {
		sender = types.EmptyJID
	}
	if err := b.wa.MarkRead(mctx, []types.MessageID{info.ID}, info.Timestamp, info.Chat.ToNonAD(), sender); err != nil {
		logx.Errorf("tandai dibaca: %v", err)
	}
}

func (b *bot) groupCategoryOn(chat types.JID, isGroup bool, category string) bool {
	if !isGroup {
		return true
	}
	on, err := b.settings.IsGroupCategoryEnabled(chat.ToNonAD().String(), category)
	if err != nil {
		logx.Errorf("baca groupsettings: %v", err)
		return true
	}
	return on
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	days := int(d / (24 * time.Hour))
	d -= time.Duration(days) * 24 * time.Hour
	hours := int(d / time.Hour)
	d -= time.Duration(hours) * time.Hour
	mins := int(d / time.Minute)
	secs := int((d - time.Duration(mins)*time.Minute) / time.Second)
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d jam", hours))
	}
	if mins > 0 {
		parts = append(parts, fmt.Sprintf("%d menit", mins))
	}
	if secs > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d detik", secs))
	}
	return strings.Join(parts, " ")
}

func (b *bot) sendText(ctx context.Context, jid types.JID, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := b.wa.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	return err
}

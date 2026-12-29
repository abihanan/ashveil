package bot

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/guard"
)

const (
	settingMode     = "mode"
	settingAutoread = "autoread"
	settingAIChat   = "aichat"
	settingPackname = "packname"
	settingAuthor   = "author"
)

func wibLocation() *time.Location {
	return time.FixedZone("WIB", 7*3600)
}

func (b *bot) isOwner(info types.MessageInfo) bool {
	return guard.IsOwner(senderUserParts(info), b.cfg.OwnerNumber)
}

func (b *bot) selfModeEnabled() bool {
	v, err := b.db.GetSetting(settingMode)
	return err == nil && v == "self"
}

func (b *bot) autoReadEnabled() bool {
	v, err := b.db.GetSetting(settingAutoread)
	return err == nil && v == "on"
}

// aiChatEnabled default-nya on; hanya setting "off" yang mematikan chat AI.
func (b *bot) aiChatEnabled() bool {
	v, err := b.db.GetSetting(settingAIChat)
	if err != nil {
		fmt.Println("[error] baca setting aichat:", err)
		return true
	}
	return v != "off"
}

// aiChatAllowed menggabungkan saklar owner dan pengaturan grup "ai".
func (b *bot) aiChatAllowed(chat types.JID, isGroup bool) bool {
	return b.aiChatEnabled() && b.groupCategoryOn(chat, isGroup, "ai")
}

func (b *bot) markRead(ctx context.Context, info types.MessageInfo) {
	mctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sender := info.Sender.ToNonAD()
	if !info.IsGroup && info.Chat.Server != types.GroupServer {
		sender = types.EmptyJID
	}
	if err := b.client.MarkRead(mctx, []types.MessageID{info.ID}, info.Timestamp, info.Chat.ToNonAD(), sender); err != nil {
		fmt.Println("[error] tandai dibaca:", err)
	}
}

func (b *bot) groupCategoryOn(chat types.JID, isGroup bool, category string) bool {
	if !isGroup {
		return true
	}
	on, err := b.db.IsGroupCategoryEnabled(chat.ToNonAD().String(), category)
	if err != nil {
		fmt.Println("[error] baca groupsettings:", err)
		return true
	}
	return on
}

// walletID memakai nomor telepon sebagai ID dompet supaya stabil walau
// pengirim muncul sebagai @lid di sebagian chat.
func walletID(info types.MessageInfo) string {
	for _, j := range []types.JID{info.Sender, info.SenderAlt} {
		if j.Server == types.DefaultUserServer {
			if u := guard.UserPart(j.String()); u != "" {
				return u
			}
		}
	}
	if !info.Sender.IsEmpty() {
		return info.Sender.ToNonAD().String()
	}
	return "unknown"
}

func walletIDFromJID(raw string) string {
	j, err := types.ParseJID(raw)
	if err == nil && j.Server == types.DefaultUserServer {
		return guard.UserPart(raw)
	}
	if !strings.Contains(raw, "@") {
		if u := guard.UserPart(raw); u != "" {
			return u
		}
	}
	return raw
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
	_, err := b.client.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	return err
}

func (b *bot) updatePresence(evt *events.Presence) {
	b.presenceMu.Lock()
	defer b.presenceMu.Unlock()
	if b.presence == nil {
		b.presence = map[string]bool{}
	}
	online := !evt.Unavailable
	keys := []string{evt.From.String(), evt.From.ToNonAD().String(), guard.UserPart(evt.From.String())}
	for _, k := range keys {
		if k != "" {
			b.presence[k] = online
		}
	}
}

func (b *bot) memberOnlineLocked(m guard.Member) bool {
	for _, raw := range []string{m.JID, m.PhoneNumber, m.LID} {
		if raw == "" {
			continue
		}
		if b.presence[raw] || b.presence[guard.UserPart(raw)] {
			return true
		}
	}
	return false
}

func (b *bot) handleRuntime(ctx context.Context, evt *events.Message, chat types.JID) error {
	text := fmt.Sprintf("Bot telah berjalan selama %s.", formatDuration(time.Since(b.startedAt)))
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleOwnerContact(ctx context.Context, evt *events.Message, chat types.JID) error {
	num := guard.UserPart(b.cfg.OwnerNumber)
	if num == "" {
		return b.replyText(ctx, chat, evt, "Nomor pemilik belum diatur di OWNER_NUMBER.")
	}
	name := "Owner " + b.cfg.NamaBot
	vcard := "BEGIN:VCARD\nVERSION:3.0\n" +
		"N:" + name + "\nFN:" + name + "\n" +
		"item1.TEL;waid=" + num + ":" + num + "\n" +
		"item1.X-ABLabel:Ponsel\nEND:VCARD"
	_, err := b.client.SendMessage(ctx, chat, &waE2E.Message{
		ContactMessage: &waE2E.ContactMessage{
			DisplayName: proto.String(name),
			Vcard:       proto.String(vcard),
			ContextInfo: quoteContext(evt),
		},
	})
	return err
}

func startRestartedProcess() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if wd, err := os.Getwd(); err == nil {
		cmd.Dir = wd
	}
	return cmd.Start()
}

func (b *bot) handleRingkas(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	text := strings.TrimSpace(args)
	if text == "" {
		text = strings.TrimSpace(quotedText(contextInfo(evt.Message)))
	}
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .ringkas <teks> atau reply pesan yang mau diringkas.")
	}
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	answer, err := b.ai.Summarize(sctx, text)
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, answer)
}

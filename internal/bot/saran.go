package bot

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/db"
	"ashveil/internal/guard"
)

// Saran pengguna dikumpulkan sepanjang hari, lalu dirangkum ke owner mulai
// jam ini (WIB); yang terlewat saat bot mati dikirim pada kesempatan pertama.
const suggestionDigestHour = 21
const maxSuggestionRunes = 500
const maxSuggestionsInDigest = 20

func (b *bot) handleSaran(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	if isGroup {
		return b.replyText(ctx, chat, evt, "Kirim saran lewat chat pribadi bot ya, biar tidak terlihat orang lain.")
	}
	text := strings.TrimSpace(args)
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .saran <saran kamu untuk pemilik bot>")
	}
	if utf8.RuneCountInString(text) > maxSuggestionRunes {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Saran maksimal %d karakter.", maxSuggestionRunes))
	}
	name := strings.TrimSpace(info.PushName)
	if name == "" {
		name = "Tanpa nama"
	}
	if err := b.db.AddSuggestion(walletID(info), name, text, time.Now().UnixMilli()); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Makasih! Saranmu sudah dicatat dan akan disampaikan ke pemilik bot mulai jam %02d:00 WIB.", suggestionDigestHour))
}

func (b *bot) ownerChatJID() (types.JID, bool) {
	num := guard.UserPart(b.cfg.OwnerNumber)
	if num == "" {
		return types.EmptyJID, false
	}
	return types.NewJID(num, types.DefaultUserServer), true
}

func formatSuggestionDigest(list []db.Suggestion) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "📬 *Saran pengguna (%d)*", len(list))
	shown := min(len(list), maxSuggestionsInDigest)
	for i := 0; i < shown; i++ {
		name := strings.TrimSpace(list[i].DisplayName)
		if name == "" {
			name = "Tanpa nama"
		}
		fmt.Fprintf(&sb, "\n%d. %s: %s", i+1, name, truncateRunesEllipsis(list[i].Text, 300))
	}
	if len(list) > shown {
		fmt.Fprintf(&sb, "\n…dan %d saran lainnya.", len(list)-shown)
	}
	return sb.String()
}

// flushSuggestions mengirim saran yang belum terkirim ke owner mulai jam
// suggestionDigestHour WIB; hanya jumlahnya yang dicatat ke log, bukan isinya.
func (b *bot) flushSuggestions() {
	if !b.client.IsConnected() {
		return
	}
	now := time.Now().In(wibLocation())
	if now.Hour() < suggestionDigestHour {
		return
	}
	ownerJID, ok := b.ownerChatJID()
	if !ok {
		return
	}
	pending, err := b.db.PendingSuggestions()
	if err != nil {
		fmt.Println("[error] ambil saran:", err)
		return
	}
	if len(pending) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := b.sendText(ctx, ownerJID, formatSuggestionDigest(pending)); err != nil {
		fmt.Println("[error] kirim digest saran ke owner:", err)
		return
	}
	ids := make([]int64, 0, len(pending))
	for _, s := range pending {
		ids = append(ids, s.ID)
	}
	if err := b.db.MarkSuggestionsDelivered(ids, now.UnixMilli()); err != nil {
		fmt.Println("[error] tandai saran terkirim:", err)
		return
	}
	fmt.Println("[info] saran: digest terkirim ke owner:", len(ids), "saran")
}

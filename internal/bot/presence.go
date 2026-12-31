package bot

import (
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/guard"
)

const maxPresenceEntries = 5000

func (b *bot) updatePresence(evt *events.Presence) {
	b.presenceMu.Lock()
	defer b.presenceMu.Unlock()
	if b.presence == nil || len(b.presence) >= maxPresenceEntries {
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

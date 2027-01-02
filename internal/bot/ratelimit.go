package bot

import (
	"time"

	"go.mau.fi/whatsmeow/types"
)

const (
	aiUserLimit   = 30
	aiChatLimit   = 90
	aiLimitWindow = 10 * time.Minute
)

const aiLimitText = "Batas AI tercapai (maks. 30 permintaan per 10 menit per pengguna, 90 per chat grup). Coba lagi nanti ya."

// allowAIRequest mencatat satu permintaan AI dan mengembalikan false bila
// pengirim atau chat grup sudah menyentuh batas jendela geser. Owner bebas.
func (b *bot) allowAIRequest(info types.MessageInfo, chat types.JID, isGroup bool) bool {
	if b.isOwnerWallet(walletID(info)) {
		return true
	}
	now := time.Now()
	cutoff := now.Add(-aiLimitWindow)

	b.aiRateMu.Lock()
	defer b.aiRateMu.Unlock()
	if b.aiUserHits == nil {
		b.aiUserHits = map[string][]time.Time{}
	}
	if b.aiChatHits == nil {
		b.aiChatHits = map[string][]time.Time{}
	}

	userKey := walletID(info)
	userHits := pruneHits(b.aiUserHits[userKey], cutoff)
	if len(userHits) >= aiUserLimit {
		b.aiUserHits[userKey] = userHits
		return false
	}

	chatKey := ""
	var chatHits []time.Time
	if isGroup {
		chatKey = chat.ToNonAD().String()
		chatHits = pruneHits(b.aiChatHits[chatKey], cutoff)
		if len(chatHits) >= aiChatLimit {
			b.aiChatHits[chatKey] = chatHits
			b.aiUserHits[userKey] = userHits
			return false
		}
	}

	b.aiUserHits[userKey] = append(userHits, now)
	if isGroup {
		b.aiChatHits[chatKey] = append(chatHits, now)
	}
	return true
}

func pruneHits(hits []time.Time, cutoff time.Time) []time.Time {
	out := hits[:0]
	for _, t := range hits {
		if !t.Before(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

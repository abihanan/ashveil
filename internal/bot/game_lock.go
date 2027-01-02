package bot

import (
	"go.mau.fi/whatsmeow/types"
)

// groupGameActive true kalau grup punya game multiplayer yang belum selesai.
func (b *bot) groupGameActive(chatKey string) bool {
	if b.games != nil {
		if _, _, ok := b.games.GroupLobbyPhase(chatKey); ok {
			return true
		}
		if _, _, ok := b.games.CasinoTableStatus(chatKey); ok {
			return true
		}
		if _, ok := b.games.SuitGroupStatus(chatKey); ok {
			return true
		}
		if _, ok := b.games.TttDuelStatus(chatKey); ok {
			return true
		}
		if _, ok := b.games.BlackjackTableStatus(chatKey); ok {
			return true
		}
		if b.games.PvpActive(chatKey) {
			return true
		}
	}
	if b.ww != nil && b.ww.Active(chatKey) {
		return true
	}
	if b.lottery != nil {
		if _, ok := b.lottery.Status(chatKey); ok {
			return true
		}
	}
	return false
}

// gameAILocked true kalau AI tidak boleh menjawab untuk pengirim ini: game
// solo miliknya masih berjalan, atau grup sedang punya game aktif (termasuk
// game solo member lain supaya jawaban tidak bocor lewat reply ke pesan game).
func (b *bot) gameAILocked(chat types.JID, info types.MessageInfo, isGroup bool) bool {
	if b.games == nil {
		return false
	}
	if isGroup {
		chatKey := chat.ToNonAD().String()
		if b.groupGameActive(chatKey) || b.games.ChatHasActive(chatKey) {
			return true
		}
	}
	return b.games.Active(historyKey(info))
}

func isAICommand(cmd string) bool {
	switch cmd {
	case "cari", "search", "tanya", "ringkas":
		return true
	}
	return false
}

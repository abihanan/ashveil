package bot

import "ashveil/internal/db"

// attachStore memasang adapter database ke semua seam domain bot.
func attachStore(b *bot, store *db.DB) {
	b.wallet = store
	b.settings = store
	b.reminders = store
	b.afk = store
	b.mediaStore = store
	b.stats = store
	b.profiles = store
	b.redeemStore = store
	b.loans = store
	b.investments = store
	b.market = store
	b.missions = store
	b.shop = store
	b.suggestions = store
	b.moderation = store
}

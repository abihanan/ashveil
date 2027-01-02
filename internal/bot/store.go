package bot

import (
	"ashveil/internal/db"
	"ashveil/internal/logx"
)

// initialBotPool adalah modal awal kas bot supaya taruhan yang menang tetap
// bisa dibayar tanpa mencetak koin baru.
const initialBotPool int64 = 10000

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
	b.finance = store
	b.priceAlerts = store
	b.priceHistory = store
	b.missions = store
	b.shop = store
	b.businesses = store
	b.suggestions = store
	b.moderation = store
	seeded, err := store.GetSetting("bot_pool_seeded")
	if err == nil && seeded == "" {
		if err := store.AddBotPool(initialBotPool); err != nil {
			logx.Errorf("isi kas bot awal: %v", err)
		} else if err := store.SetSetting("bot_pool_seeded", "1"); err != nil {
			logx.Errorf("tandai kas bot awal: %v", err)
		}
	}
}

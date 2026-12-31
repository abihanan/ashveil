package bot

import (
	"fmt"

	"ashveil/internal/db"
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
	b.missions = store
	b.shop = store
	b.suggestions = store
	b.moderation = store
	seeded, err := store.GetSetting("bot_pool_seeded")
	if err == nil && seeded == "" {
		if err := store.AddBotPool(initialBotPool); err != nil {
			fmt.Println("[error] isi kas bot awal:", err)
		} else if err := store.SetSetting("bot_pool_seeded", "1"); err != nil {
			fmt.Println("[error] tandai kas bot awal:", err)
		}
	}
}

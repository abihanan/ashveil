package bot

import (
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestCleanupStatePrunesExpiredMaps(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	now := time.Now()
	b.cooldownLast = map[string]time.Time{
		"lama": now.Add(-time.Hour),
		"baru": now,
	}
	b.robLast = map[string]time.Time{"lama": now.Add(-time.Hour), "baru": now}
	b.robTargetLast = map[string]time.Time{"lama": now.Add(-time.Hour)}
	b.stickerPending = map[string]*stickerPending{
		"lama": {expires: now.Add(-time.Minute)},
		"baru": {expires: now.Add(time.Minute)},
	}
	b.cleanupState(now)
	if _, ok := b.cooldownLast["lama"]; ok {
		t.Error("cooldown lama tidak dibersihkan")
	}
	if _, ok := b.cooldownLast["baru"]; !ok {
		t.Error("cooldown baru ikut terhapus")
	}
	if len(b.robLast) != 1 || len(b.robTargetLast) != 0 {
		t.Errorf("map rampok = %d/%d, mau 1/0", len(b.robLast), len(b.robTargetLast))
	}
	if len(b.stickerPending) != 1 {
		t.Errorf("stiker tertunda = %d, mau 1", len(b.stickerPending))
	}
}

func TestDailyStreakReply(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".daily", chat)); err != nil {
		t.Fatal(err)
	}
	first := lastSentText(t, wa)
	if !strings.Contains(first, "Daily +75 koin!") || !strings.Contains(first, "Streak: 1 hari") {
		t.Errorf("balasan daily pertama = %q", first)
	}
	if err := b.processMessage(messageEvent(".daily", chat)); err != nil {
		t.Fatal(err)
	}
	second := lastSentText(t, wa)
	if !strings.Contains(second, "sudah klaim daily") || !strings.Contains(second, "Streak: 1 hari") {
		t.Errorf("balasan daily kedua = %q", second)
	}
}

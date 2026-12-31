package bot

import "time"

const (
	stateTimeCutoff = 10 * time.Minute
	maxTimeEntries  = 2000
)

// pruneTimeMap membuang entri yang lebih tua dari cutoff lalu memangkas sisa
// entri tertua supaya map cooldown tidak tumbuh tanpa batas.
func pruneTimeMap(m map[string]time.Time, cutoff time.Time, max int) {
	for k, t := range m {
		if t.Before(cutoff) {
			delete(m, k)
		}
	}
	for len(m) > max {
		var oldestKey string
		var oldest time.Time
		for k, t := range m {
			if oldestKey == "" || t.Before(oldest) {
				oldestKey, oldest = k, t
			}
		}
		if oldestKey == "" {
			break
		}
		delete(m, oldestKey)
	}
}

// cleanupState membersihkan state memori yang kedaluwarsa: cooldown, rampok,
// stiker tertunda, dan state game di semua manager.
func (b *bot) cleanupState(now time.Time) {
	cutoff := now.Add(-stateTimeCutoff)
	b.cooldownMu.Lock()
	pruneTimeMap(b.cooldownLast, cutoff, maxTimeEntries)
	b.cooldownMu.Unlock()

	b.robMu.Lock()
	pruneTimeMap(b.robLast, cutoff, maxTimeEntries)
	pruneTimeMap(b.robTargetLast, cutoff, maxTimeEntries)
	b.robMu.Unlock()

	b.stickerMu.Lock()
	b.cleanupStickerPendingLocked(now)
	b.stickerMu.Unlock()

	if b.games != nil {
		b.games.Cleanup()
	}
	if b.ww != nil {
		b.ww.Cleanup()
	}
	if b.lottery != nil {
		b.lottery.Cleanup()
	}
	if b.loanVerify != nil {
		b.loanVerify.Cleanup()
	}
}

package bot

import (
	"fmt"
	"time"
)

// heavyCooldowns mengatur jeda per pengguna untuk perintah yang memakan CPU,
// jaringan, atau kuota. Jeda bisa diubah per perintah di satu tempat ini.
var heavyCooldowns = map[string]struct {
	delay time.Duration
	label string
}{
	"download":      {delay: 20 * time.Second, label: "download"},
	"sticker_video": {delay: 15 * time.Second, label: "membuat stiker video"},
	"tts":           {delay: 10 * time.Second, label: "memakai .tts"},
	"cari":          {delay: 10 * time.Second, label: "memakai .cari"},
}

func (b *bot) allowHeavy(userID, action string) (time.Duration, bool) {
	cfg, ok := heavyCooldowns[action]
	if !ok {
		return 0, true
	}
	b.cooldownMu.Lock()
	defer b.cooldownMu.Unlock()
	if b.cooldownLast == nil {
		b.cooldownLast = map[string]time.Time{}
	}
	now := time.Now()
	key := userID + "|" + action
	if last, ok := b.cooldownLast[key]; ok {
		if wait := cfg.delay - now.Sub(last); wait > 0 {
			return wait, false
		}
	}
	b.cooldownLast[key] = now
	if len(b.cooldownLast) > 1000 {
		limit := 10 * time.Minute
		for k, t := range b.cooldownLast {
			if now.Sub(t) > limit {
				delete(b.cooldownLast, k)
			}
		}
	}
	return 0, true
}

func cooldownText(action string, wait time.Duration) string {
	secs := int((wait + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	label := action
	if cfg, ok := heavyCooldowns[action]; ok && cfg.label != "" {
		label = cfg.label
	}
	return fmt.Sprintf("Tunggu %d detik sebelum %s lagi.", secs, label)
}

package commands

import (
	"testing"
	"time"
)

func TestParseTimeoutDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"30s":  30 * time.Second,
		"10m":  10 * time.Minute,
		"2h":   2 * time.Hour,
		"7d":   7 * 24 * time.Hour,
		"30D":  30 * 24 * time.Hour,
		" 5M ": 5 * time.Minute,
	}
	for raw, want := range cases {
		got, err := ParseTimeoutDuration(raw)
		if err != nil || got != want {
			t.Errorf("ParseTimeoutDuration(%q) = %v, %v; mau %v", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "10", "0m", "-5m", "10x", "31d", "m", "abc"} {
		if _, err := ParseTimeoutDuration(raw); err == nil {
			t.Errorf("ParseTimeoutDuration(%q) harus error", raw)
		}
	}
}

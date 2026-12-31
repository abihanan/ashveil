package commands

import (
	"strconv"
	"strings"
	"time"
)

const MaxSanctionTimeout = 30 * 24 * time.Hour

// ParseTimeoutDuration membaca durasi timeout singkat seperti 30s, 10m, 2h,
// atau 7d.
func ParseTimeoutDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) < 2 {
		return 0, ErrInvalidDuration
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n <= 0 {
		return 0, ErrInvalidDuration
	}
	var unit time.Duration
	switch s[len(s)-1] {
	case 's':
		unit = time.Second
	case 'm':
		unit = time.Minute
	case 'h':
		unit = time.Hour
	case 'd':
		unit = 24 * time.Hour
	default:
		return 0, ErrInvalidDuration
	}
	d := time.Duration(n) * unit
	if d <= 0 || d > MaxSanctionTimeout {
		return 0, ErrInvalidDuration
	}
	return d, nil
}

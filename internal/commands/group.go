package commands

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const MaxGroupTimer = 30 * 24 * time.Hour

var ErrInvalidDuration = errors.New("durasi tidak valid")

// ParseDurationID membaca durasi berbahasa Indonesia seperti "10 detik",
// "5 menit", "2 jam", atau "1 hari".
func ParseDurationID(args string) (time.Duration, error) {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(args)))
	if len(fields) != 2 {
		return 0, ErrInvalidDuration
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil || n <= 0 {
		return 0, ErrInvalidDuration
	}
	var unit time.Duration
	switch fields[1] {
	case "detik":
		unit = time.Second
	case "menit":
		unit = time.Minute
	case "jam":
		unit = time.Hour
	case "hari":
		unit = 24 * time.Hour
	default:
		return 0, ErrInvalidDuration
	}
	d := time.Duration(n) * unit
	if d <= 0 || d > MaxGroupTimer {
		return 0, ErrInvalidDuration
	}
	return d, nil
}

// DateWIB mengembalikan tanggal WIB (YYYY-MM-DD) untuk klaim harian.
func DateWIB(t time.Time) string {
	return t.In(wib).Format("2006-01-02")
}

// FormatDurationID membuat teks durasi singkat untuk balasan.
func FormatDurationID(d time.Duration) string {
	switch {
	case d%time.Hour == 0 && d >= 24*time.Hour:
		return fmt.Sprintf("%d hari", int(d/(24*time.Hour)))
	case d%time.Hour == 0:
		return fmt.Sprintf("%d jam", int(d/time.Hour))
	case d%time.Minute == 0:
		return fmt.Sprintf("%d menit", int(d/time.Minute))
	default:
		return fmt.Sprintf("%d detik", int(d/time.Second))
	}
}

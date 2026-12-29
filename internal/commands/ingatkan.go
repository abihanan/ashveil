package commands

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ReminderUsage adalah petunjuk format yang ditampilkan kalau input salah.
const ReminderUsage = "Pakai: .ingatkan 14:30 rapat sore\n" +
	"atau .ingatkan 10m minum air\n" +
	"atau .ingatkan 2j cek kompor"

// Indonesia tidak punya DST, jadi WIB selalu UTC+7.
var wib = time.FixedZone("WIB", 7*3600)

var (
	clockRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)
	minsRe  = regexp.MustCompile(`^(\d+)m$`)
	hoursRe = regexp.MustCompile(`^(\d+)j$`)
)

func nextHalfDayWIB(now time.Time, hh, mm int) time.Time {
	w := now.In(wib)
	candidate := time.Date(w.Year(), w.Month(), w.Day(), hh, mm, 0, 0, wib)
	if !candidate.After(now) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate
}

func positiveDuration(num string, unit time.Duration) (time.Duration, bool) {
	n, err := strconv.ParseInt(num, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	if n > int64((1<<63-1))/int64(unit) {
		return 0, false
	}
	return time.Duration(n) * unit, true
}

// ParseReminder membaca ".ingatkan <waktu> <pesan>".
// Waktu: HH:MM WIB (yang sudah lewat = besok), <angka>m, atau <angka>j.
func ParseReminder(text string, now time.Time) (time.Time, string, error) {
	text = strings.TrimSpace(text)
	i := strings.IndexFunc(text, unicode.IsSpace)
	if i < 0 {
		return time.Time{}, "", errors.New(ReminderUsage)
	}
	spec := text[:i]
	message := strings.TrimSpace(text[i:])
	if message == "" {
		return time.Time{}, "", errors.New(ReminderUsage)
	}

	if m := clockRe.FindStringSubmatch(spec); m != nil {
		hh, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		return nextHalfDayWIB(now, hh, mm), message, nil
	}
	if m := minsRe.FindStringSubmatch(spec); m != nil {
		if d, ok := positiveDuration(m[1], time.Minute); ok {
			return now.Add(d), message, nil
		}
		return time.Time{}, "", errors.New(ReminderUsage)
	}
	if m := hoursRe.FindStringSubmatch(spec); m != nil {
		if d, ok := positiveDuration(m[1], time.Hour); ok {
			return now.Add(d), message, nil
		}
		return time.Time{}, "", errors.New(ReminderUsage)
	}
	return time.Time{}, "", errors.New(ReminderUsage)
}

var monthNames = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

func FormatWIB(t time.Time) string {
	w := t.In(wib)
	return fmt.Sprintf("%02d %s %02d:%02d", w.Day(), monthNames[w.Month()-1], w.Hour(), w.Minute())
}

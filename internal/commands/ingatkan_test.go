package commands

import (
	"testing"
	"time"
)

// 2026-01-01 01:00 WIB = 2025-12-31 18:00 UTC
var now = time.Date(2025, 12, 31, 18, 0, 0, 0, time.UTC)

func TestParseReminderDuration(t *testing.T) {
	fireAt, msg, err := ParseReminder("10m minum air", now)
	if err != nil || !fireAt.Equal(now.Add(10*time.Minute)) || msg != "minum air" {
		t.Errorf("10m: fireAt=%v msg=%q err=%v", fireAt, msg, err)
	}
	fireAt, msg, err = ParseReminder("2j cek kompor", now)
	if err != nil || !fireAt.Equal(now.Add(2*time.Hour)) || msg != "cek kompor" {
		t.Errorf("2j: fireAt=%v msg=%q err=%v", fireAt, msg, err)
	}
}

func TestParseReminderClock(t *testing.T) {
	// 09:30 WIB hari yang sama = 02:30 UTC
	fireAt, msg, err := ParseReminder("09:30 rapat", now)
	want := time.Date(2026, 1, 1, 2, 30, 0, 0, time.UTC)
	if err != nil || !fireAt.Equal(want) || msg != "rapat" {
		t.Errorf("09:30: fireAt=%v msg=%q err=%v", fireAt, msg, err)
	}
	// 00:30 WIB sudah lewat, jadi besok = 2026-01-01 17:30 UTC
	fireAt, _, err = ParseReminder("00:30 rapat", now)
	want = time.Date(2026, 1, 1, 17, 30, 0, 0, time.UTC)
	if err != nil || !fireAt.Equal(want) {
		t.Errorf("00:30: fireAt=%v err=%v", fireAt, err)
	}
	// tepat sama dengan jam sekarang dianggap sudah lewat
	fireAt, _, err = ParseReminder("01:00 rapat", now)
	want = time.Date(2026, 1, 1, 18, 0, 0, 0, time.UTC)
	if err != nil || !fireAt.Equal(want) {
		t.Errorf("01:00: fireAt=%v err=%v", fireAt, err)
	}
}

func TestParseReminderInvalid(t *testing.T) {
	for _, in := range []string{"besok rapat", "25:00 rapat", "0m rapat", "10m", "10m   ", "", "1j30m rapat"} {
		if _, _, err := ParseReminder(in, now); err == nil {
			t.Errorf("ParseReminder(%q) harus error", in)
		}
	}
}

func TestFormatWIB(t *testing.T) {
	got := FormatWIB(time.Date(2026, 1, 1, 2, 30, 0, 0, time.UTC))
	if got != "01 Jan 09:30" {
		t.Errorf("FormatWIB = %q", got)
	}
}

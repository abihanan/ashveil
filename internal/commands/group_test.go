package commands

import (
	"testing"
	"time"
)

func TestParseDurationID(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"10 detik", 10 * time.Second},
		{"5 menit", 5 * time.Minute},
		{"2 jam", 2 * time.Hour},
		{"1 hari", 24 * time.Hour},
		{"  3   Menit ", 3 * time.Minute},
	}
	for _, c := range cases {
		got, err := ParseDurationID(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseDurationID(%q) = %v, %v; mau %v", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"", "10", "detik", "0 detik", "-5 menit", "10 minggu", "1.5 jam", "abc detik", "100 hari"} {
		if _, err := ParseDurationID(in); err == nil {
			t.Errorf("ParseDurationID(%q) harus error", in)
		}
	}
}

func TestFormatDurationID(t *testing.T) {
	cases := map[time.Duration]string{
		10 * time.Second: "10 detik",
		5 * time.Minute:  "5 menit",
		2 * time.Hour:    "2 jam",
		48 * time.Hour:   "2 hari",
	}
	for d, want := range cases {
		if got := FormatDurationID(d); got != want {
			t.Errorf("FormatDurationID(%v) = %q, mau %q", d, got, want)
		}
	}
}

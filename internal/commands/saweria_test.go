package commands

import "testing"

func TestNormalizeSaweriaURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"ashveil", "https://saweria.co/ashveil"},
		{"saweria.co/ashveil", "https://saweria.co/ashveil"},
		{"https://www.saweria.co/ashveil/", "https://saweria.co/ashveil"},
	}
	for _, tc := range cases {
		got, err := NormalizeSaweriaURL(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("NormalizeSaweriaURL(%q) = (%q, %v), mau (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "https://saweria.co", "https://evil.com/ashveil", "javascript:alert(1)"} {
		if _, err := NormalizeSaweriaURL(bad); err == nil {
			t.Errorf("NormalizeSaweriaURL(%q) seharusnya error", bad)
		}
	}
}

package commands

import (
	"errors"
	"net"
	"strings"
	"testing"
)

func TestValidateDownloadURL(t *testing.T) {
	good := []string{"https://example.com/video?id=1", "http://example.com/a.mp4"}
	for _, in := range good {
		if got, err := ValidateDownloadURL(in); err != nil || got != in {
			t.Errorf("ValidateDownloadURL(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://example.com/a", "file:///etc/passwd", "javascript:alert(1)", "example.com/a"} {
		if _, err := ValidateDownloadURL(in); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("ValidateDownloadURL(%q) = %v, mau ErrInvalidURL", in, err)
		}
	}
	for _, in := range []string{
		"http://localhost/a", "http://127.0.0.1/a", "http://10.0.0.5/a", "http://192.168.1.2/a",
		"http://169.254.169.254/latest", "http://[::1]/a", "http://[fe80::1]/a", "http://0.0.0.0/a",
	} {
		if _, err := ValidateDownloadURL(in); !errors.Is(err, ErrLocalURL) {
			t.Errorf("ValidateDownloadURL(%q) = %v, mau ErrLocalURL", in, err)
		}
	}
}

func TestIsPrivateIP(t *testing.T) {
	if IsPrivateIP(net.ParseIP("8.8.8.8")) {
		t.Error("8.8.8.8 bukan privat")
	}
	if !IsPrivateIP(net.ParseIP("172.16.0.1")) {
		t.Error("172.16.0.1 privat")
	}
}

func TestDownloadArgs(t *testing.T) {
	args := DownloadArgs("https://example.com/v", "/tmp/x/media.%(ext)s")
	joined := strings.Join(args, " ")
	for _, want := range []string{"--no-playlist", "50M", "/tmp/x/media.%(ext)s", "https://example.com/v"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args tidak memuat %q: %v", want, args)
		}
	}
	if args[len(args)-1] != "https://example.com/v" {
		t.Errorf("url harus argumen terakhir: %v", args)
	}
}

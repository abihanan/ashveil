package commands

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

const MaxDownloadBytes = 50 << 20

var (
	ErrInvalidURL = errors.New("link tidak valid")
	ErrLocalURL   = errors.New("alamat jaringan lokal tidak diizinkan")
)

// IsPrivateIP true untuk alamat loopback, privat, link-local, dan multicast.
func IsPrivateIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// ValidateDownloadURL hanya menerima http(s) dan menolak host/alamat lokal.
func ValidateDownloadURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ErrInvalidURL
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", ErrLocalURL
	}
	if ip := net.ParseIP(host); ip != nil && IsPrivateIP(ip) {
		return "", ErrLocalURL
	}
	return u.String(), nil
}

// DownloadArgs menyusun argumen yt-dlp tanpa shell.
func DownloadArgs(url, outTemplate string) []string {
	return []string{
		"--no-playlist",
		"--no-warnings",
		"--no-progress",
		"--restrict-filenames",
		"--max-filesize", "50M",
		"-f", "best[filesize<=50M]/best",
		"-o", outTemplate,
		url,
	}
}

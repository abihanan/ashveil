package commands

import (
	"errors"
	"net/url"
	"strings"
)

var ErrInvalidSaweriaURL = errors.New("link Saweria tidak valid (pakai https://saweria.co/username atau username)")

// NormalizeSaweriaURL menerima username ("ashveil") atau URL saweria.co
// dan mengembalikan URL https://saweria.co/<username> yang aman.
func NormalizeSaweriaURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrInvalidSaweriaURL
	}
	// "javascript:...", "mailto:..." dsb. bukan username maupun URL saweria.co.
	if strings.Contains(s, ":") && !strings.Contains(s, "://") {
		return "", ErrInvalidSaweriaURL
	}
	if !strings.Contains(s, "://") && !strings.Contains(s, "/") && !strings.Contains(s, ".") {
		return "https://saweria.co/" + s, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", ErrInvalidSaweriaURL
	}
	host := strings.ToLower(u.Hostname())
	if host != "saweria.co" && host != "www.saweria.co" {
		return "", ErrInvalidSaweriaURL
	}
	path := strings.Trim(u.Path, "/")
	if path == "" || strings.ContainsAny(path, " \t\n\r") {
		return "", ErrInvalidSaweriaURL
	}
	return "https://saweria.co/" + path, nil
}

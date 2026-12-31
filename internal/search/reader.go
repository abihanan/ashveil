package search

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
)

const (
	DefaultReadTimeout  = 15 * time.Second
	DefaultMaxPageRunes = 3000

	maxPageBytes = 2 << 20
)

// PageReader adalah seam pembacaan isi satu halaman web; implementation
// produksinya memakai go-readability v2 dan html-to-markdown.
type PageReader interface {
	Read(ctx context.Context, rawURL string) (string, error)
}

// ReadabilityReader mengambil halaman langsung dari URL lalu mengubah bagian
// utamanya menjadi markdown.
type ReadabilityReader struct {
	client *http.Client
}

func NewReadabilityReader() *ReadabilityReader {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDialContext(dialer),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	}
	return &ReadabilityReader{
		client: &http.Client{
			Timeout:   DefaultReadTimeout,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("terlalu banyak redirect")
				}
				_, err := validatePageURL(req.URL.String())
				return err
			},
		},
	}
}

func (r *ReadabilityReader) Read(ctx context.Context, rawURL string) (string, error) {
	target, err := validatePageURL(rawURL)
	if err != nil {
		return "", err
	}
	pageURL, err := url.Parse(target)
	if err != nil {
		return "", errors.New("URL halaman tidak valid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", errors.New("URL halaman tidak valid")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; AshveilBot/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "id,en;q=0.8")

	res, err := r.client.Do(req)
	if err != nil {
		return "", errors.New("halaman tidak bisa dibaca")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return "", fmt.Errorf("pembaca halaman HTTP %d", res.StatusCode)
	}
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if ct != "" && !strings.HasPrefix(ct, "text/") && !strings.Contains(ct, "html") && !strings.Contains(ct, "xml") {
		return "", errors.New("jenis halaman tidak didukung")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxPageBytes))
	if err != nil {
		return "", errors.New("gagal membaca isi halaman")
	}

	var text string
	if strings.Contains(ct, "text/plain") {
		text = CleanPageText(string(body))
	} else {
		text = htmlToMarkdown(body, pageURL)
	}
	text = HardTruncateRunes(text, DefaultMaxPageRunes)
	if text == "" {
		return "", errors.New("isi halaman kosong")
	}
	return text, nil
}

func htmlToMarkdown(body []byte, pageURL *url.URL) string {
	domain := pageURL.Host
	article, err := readability.FromReader(bytes.NewReader(body), pageURL)
	if err == nil && article.Node != nil {
		title := article.Title()
		if md, cerr := htmltomarkdown.ConvertNode(article.Node, converter.WithDomain(domain)); cerr == nil {
			if text := CleanPageText(string(md)); text != "" {
				return withArticleTitle(title, text)
			}
		}
		var rendered bytes.Buffer
		if rerr := article.RenderHTML(&rendered); rerr == nil {
			if md, cerr := htmltomarkdown.ConvertString(rendered.String(), converter.WithDomain(domain)); cerr == nil {
				if text := CleanPageText(md); text != "" {
					return withArticleTitle(title, text)
				}
			}
		}
	}
	md, err := htmltomarkdown.ConvertString(string(body), converter.WithDomain(domain))
	if err != nil {
		return ""
	}
	return CleanPageText(md)
}

func withArticleTitle(title, body string) string {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" || strings.Contains(body, title) {
		return body
	}
	return "# " + title + "\n\n" + body
}

// CleanPageText merapikan spasi dan baris kosong supaya hemat token.
func CleanPageText(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			blank++
			if blank > 1 || len(out) == 0 {
				continue
			}
			out = append(out, "")
			continue
		}
		blank = 0
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

// HardTruncateRunes memotong teks berdasarkan rune, bukan byte, dan hasil
// akhirnya tidak melebihi max rune.
func HardTruncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}

func validatePageURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || utf8.RuneCountInString(raw) > maxURLRunes {
		return "", errors.New("URL halaman tidak valid")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", errors.New("URL harus http(s) dan tidak memuat kredensial")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return "", errors.New("URL ke alamat lokal tidak diizinkan")
	}
	if ip := net.ParseIP(host); ip != nil && !isPublicIP(ip) {
		return "", errors.New("URL ke alamat lokal tidak diizinkan")
	}
	return u.String(), nil
}

func safeDialContext(dialer *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, errors.New("alamat halaman tidak valid")
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(ips) == 0 {
			return nil, errors.New("host halaman tidak ditemukan")
		}
		for _, ip := range ips {
			if !isPublicIP(ip.IP) {
				return nil, errors.New("alamat lokal tidak diizinkan")
			}
		}
		var lastErr error
		for _, ip := range ips {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("host halaman tidak ditemukan")
	}
}

func isPublicIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return false
	}
	return true
}

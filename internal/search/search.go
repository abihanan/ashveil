// Package search menyediakan pencarian web lewat SearxNG.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DefaultLimit   = 5
	DefaultTimeout = 10 * time.Second

	maxQueryRunes   = 300
	maxTitleRunes   = 150
	maxSnippetRunes = 300
	maxURLRunes     = 500
)

// Result adalah satu hasil pencarian yang siap ditampilkan atau dikirim ke AI.
type Result struct {
	Title   string
	URL     string
	Snippet string
}

// Searcher adalah seam pencarian web; implementation produksinya SearxNG.
type Searcher interface {
	Search(ctx context.Context, query string, limit int) ([]Result, error)
}

// SearxNG adalah adapter Searcher untuk instance SearxNG yang dikonfigurasi.
type SearxNG struct {
	baseURL string
	client  *http.Client
}

// NewSearxNG membuat adapter untuk base URL SearxNG, mis. http://127.0.0.1:8080.
func NewSearxNG(baseURL string) (*SearxNG, error) {
	raw := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("SEARXNG_URL harus http(s) dan punya host")
	}
	return &SearxNG{
		baseURL: raw,
		client: &http.Client{
			Timeout: DefaultTimeout,
			// SearxNG hanya dihubungi di URL yang dikonfigurasi; redirect tidak diikuti.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

type searxResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}

func (s *SearxNG) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	query = truncateRunes(strings.TrimSpace(query), maxQueryRunes)
	if query == "" {
		return nil, errors.New("query pencarian kosong")
	}
	if limit <= 0 || limit > DefaultLimit {
		limit = DefaultLimit
	}
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	params.Set("language", "id")
	params.Set("safesearch", "1")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/search?"+params.Encode(), nil)
	if err != nil {
		return nil, errors.New("permintaan pencarian tidak valid")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AshveilBot/1.0")

	res, err := s.client.Do(req)
	if err != nil {
		return nil, errors.New("SearxNG tidak bisa dihubungi")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return nil, fmt.Errorf("SearxNG HTTP %d", res.StatusCode)
	}
	var out searxResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, errors.New("respons SearxNG tidak valid")
	}

	results := make([]Result, 0, limit)
	for _, r := range out.Results {
		if len(results) >= limit {
			break
		}
		title := cleanText(r.Title)
		link := strings.TrimSpace(r.URL)
		if link == "" || !isHTTPURL(link) {
			continue
		}
		if title == "" {
			title = link
		}
		results = append(results, Result{
			Title:   truncateRunes(title, maxTitleRunes),
			URL:     truncateRunes(link, maxURLRunes),
			Snippet: truncateRunes(cleanText(r.Content), maxSnippetRunes),
		})
	}
	return results, nil
}

// FormatResults merender hasil pencarian sebagai teks untuk WhatsApp atau tool AI.
func FormatResults(results []Result) string {
	if len(results) == 0 {
		return "Tidak ada hasil pencarian."
	}
	var sb strings.Builder
	for i, r := range results {
		if i > 0 {
			sb.WriteString("\n\n")
		}
		fmt.Fprintf(&sb, "%d. %s\n%s", i+1, r.Title, r.URL)
		if r.Snippet != "" {
			sb.WriteString("\n" + r.Snippet)
		}
	}
	return sb.String()
}

func cleanText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "..."
}

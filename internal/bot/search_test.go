package bot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/search"
)

type fakeSearcher struct {
	queries []string
	limit   int
	results []search.Result
	err     error
}

func (f *fakeSearcher) Search(ctx context.Context, query string, limit int) ([]search.Result, error) {
	f.queries = append(f.queries, query)
	f.limit = limit
	return f.results, f.err
}

func TestHandleCariUsesSearcher(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	searcher := &fakeSearcher{results: []search.Result{{
		Title: "Berita Kopi", URL: "https://contoh.test/kopi", Snippet: "harga kopi naik",
	}}}
	b.searcher = searcher
	chat := types.NewJID("628222", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".cari harga kopi", chat)); err != nil {
		t.Fatal(err)
	}
	if len(searcher.queries) != 1 || searcher.queries[0] != "harga kopi" || searcher.limit != search.DefaultLimit {
		t.Errorf("panggilan searcher = %#v limit %d", searcher.queries, searcher.limit)
	}
	got := lastSentText(t, wa)
	for _, want := range []string{"Hasil pencarian", "Berita Kopi", "https://contoh.test/kopi", "harga kopi naik"} {
		if !strings.Contains(got, want) {
			t.Errorf("balasan .cari tidak memuat %q: %q", want, got)
		}
	}
}

func TestHandleCariNotConfigured(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".cari apa saja", chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "SEARXNG_URL") {
		t.Errorf("balasan tanpa searcher = %q", got)
	}
}

func TestHandleCariEmptyAndError(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".cari", chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Pakai: .cari") {
		t.Errorf("balasan query kosong = %q", got)
	}

	b.searcher = &fakeSearcher{err: errors.New("SearxNG tidak bisa dihubungi")}
	if err := b.processMessage(messageEvent(".cari berita", chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Pencarian web gagal") {
		t.Errorf("balasan error = %q", got)
	}
}

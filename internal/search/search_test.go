package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearxNGSearchBuildsRequestAndLimitsResults(t *testing.T) {
	var gotPath, gotQuery, gotFormat, gotLanguage string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		q := r.URL.Query()
		gotQuery = q.Get("q")
		gotFormat = q.Get("format")
		gotLanguage = q.Get("language")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[
			{"title":"Satu","url":"https://contoh.test/1","content":"  isi   pertama\nbaris  "},
			{"title":"Dua","url":"https://contoh.test/2","content":"isi kedua"},
			{"title":"Tiga","url":"https://contoh.test/3","content":"isi ketiga"},
			{"title":"Empat","url":"https://contoh.test/4","content":"isi keempat"},
			{"title":"Lima","url":"https://contoh.test/5","content":"isi kelima"},
			{"title":"Enam","url":"https://contoh.test/6","content":"isi keenam"},
			{"title":"Bukan http","url":"javascript:alert(1)","content":"abaikan"}
		]}`))
	}))
	defer srv.Close()

	s, err := NewSearxNG(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	results, err := s.Search(context.Background(), "  berita hari ini  ", 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/search" || gotQuery != "berita hari ini" || gotFormat != "json" || gotLanguage != "id" {
		t.Errorf("request = path %q q %q format %q language %q", gotPath, gotQuery, gotFormat, gotLanguage)
	}
	if len(results) != DefaultLimit {
		t.Fatalf("hasil = %d, mau %d", len(results), DefaultLimit)
	}
	if results[0].Title != "Satu" || results[0].Snippet != "isi pertama baris" {
		t.Errorf("hasil pertama = %+v", results[0])
	}
	for _, r := range results {
		if strings.HasPrefix(r.URL, "javascript:") {
			t.Errorf("URL non-http lolos: %+v", r)
		}
	}
}

func TestSearxNGErrorsDoNotLeakQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"rahasia"}`))
	}))
	defer srv.Close()

	s, err := NewSearxNG(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Search(context.Background(), "pesan pribadi", DefaultLimit)
	if err == nil {
		t.Fatal("harus error")
	}
	if strings.Contains(err.Error(), "pesan pribadi") || strings.Contains(err.Error(), "rahasia") {
		t.Errorf("error bocor: %v", err)
	}
	if !strings.Contains(err.Error(), "400") {
		t.Errorf("error = %v, mau memuat status", err)
	}
}

func TestNewSearxNGRejectsInvalidURL(t *testing.T) {
	for _, raw := range []string{"", "ftp://contoh.test", "contoh.test", "http://"} {
		if _, err := NewSearxNG(raw); err == nil {
			t.Errorf("NewSearxNG(%q) harus error", raw)
		}
	}
}

func TestFormatResults(t *testing.T) {
	if got := FormatResults(nil); got != "Tidak ada hasil pencarian." {
		t.Errorf("kosong = %q", got)
	}
	got := FormatResults([]Result{
		{Title: "Satu", URL: "https://contoh.test/1", Snippet: "isi satu"},
		{Title: "Dua", URL: "https://contoh.test/2"},
	})
	want := "1. Satu\nhttps://contoh.test/1\nisi satu\n\n2. Dua\nhttps://contoh.test/2"
	if got != want {
		t.Errorf("format = %q, mau %q", got, want)
	}
}

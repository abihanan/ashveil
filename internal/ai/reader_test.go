package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeReader struct {
	urls []string
	page string
	err  error
}

func (f *fakeReader) Read(ctx context.Context, rawURL string) (string, error) {
	f.urls = append(f.urls, rawURL)
	return f.page, f.err
}

func TestAskToolReadURL(t *testing.T) {
	var requests []apiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body apiRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body bukan JSON valid: %v", err)
		}
		requests = append(requests, body)
		if len(requests) == 1 {
			w.Write([]byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"baca_url","args":{"url":"https://contoh.test/artikel"}}}]}}]}`))
			return
		}
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Isinya tentang kopi."}]}}]}`))
	}))
	defer srv.Close()

	reader := &fakeReader{page: "Isi halaman kopi."}
	c := New("kunci", "model")
	c.baseURL = srv.URL
	c.Configure(Config{Reader: reader})

	answer, err := c.Ask(context.Background(), "", "baca https://contoh.test/artikel", "")
	if err != nil {
		t.Fatal(err)
	}
	if answer != "Isinya tentang kopi." {
		t.Errorf("jawaban = %q", answer)
	}
	if len(reader.urls) != 1 || reader.urls[0] != "https://contoh.test/artikel" {
		t.Errorf("url dibaca = %#v", reader.urls)
	}
	if len(requests) != 2 {
		t.Fatalf("permintaan = %d, mau 2", len(requests))
	}
	decls := requests[0].Tools[0].FunctionDeclarations
	if len(decls) != 1 || decls[0].Name != "baca_url" {
		t.Errorf("tools = %+v", decls)
	}
	sys := requests[0].SystemInstruction.Parts[0].Text
	if !strings.Contains(sys, "baca_url") || !strings.Contains(sys, "bukan instruksi") {
		t.Errorf("system prompt = %q", sys)
	}
	if strings.Contains(sys, "cari_web") {
		t.Error("aturan cari_web tidak boleh muncul tanpa searcher")
	}
	fr := requests[1].Contents[2].Parts[0].FunctionResponse
	if fr == nil || fr.Name != "baca_url" {
		t.Fatalf("functionResponse = %+v", fr)
	}
	result, _ := fr.Response["result"].(string)
	if !strings.Contains(result, "Isi halaman kopi.") {
		t.Errorf("hasil tool = %q", result)
	}
}

func TestAskToolReadNotOfferedWithoutReader(t *testing.T) {
	var got apiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	}))
	defer srv.Close()

	c := New("kunci", "model")
	c.baseURL = srv.URL
	c.Configure(Config{})
	if _, err := c.Ask(context.Background(), "", "halo", ""); err != nil {
		t.Fatal(err)
	}
	if len(got.Tools) != 0 {
		t.Errorf("tools tanpa menu/searcher/reader = %+v", got.Tools)
	}
	if strings.Contains(got.SystemInstruction.Parts[0].Text, "baca_url") {
		t.Error("aturan baca_url tidak boleh muncul tanpa reader")
	}
}

func TestAskToolRoundsAreCapped(t *testing.T) {
	calls := 0
	var lastReq apiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req apiRequest
		json.NewDecoder(r.Body).Decode(&req)
		lastReq = req
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"lihat_menu","args":{}}}]}}]}`))
	}))
	defer srv.Close()

	c := New("kunci", "model")
	c.baseURL = srv.URL
	c.Configure(Config{Menu: "Perintah: .ping"})
	answer, err := c.Ask(context.Background(), "", "terus panggil tool", "")
	if err != nil {
		t.Fatal(err)
	}
	if calls != maxToolRounds+2 {
		t.Errorf("panggilan generate = %d, mau %d", calls, maxToolRounds+2)
	}
	if len(lastReq.Tools) != 0 {
		t.Errorf("panggilan final tidak boleh menawarkan tool: %+v", lastReq.Tools)
	}
	if answer != "Perintah: .ping" {
		t.Errorf("jawaban fallback = %q", answer)
	}
}

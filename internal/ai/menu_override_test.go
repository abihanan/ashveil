package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func systemText(req apiRequest) string {
	if req.SystemInstruction == nil || len(req.SystemInstruction.Parts) == 0 {
		return ""
	}
	return req.SystemInstruction.Parts[0].Text
}

func TestAskMenuOverridePerRequest(t *testing.T) {
	var requests []apiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body apiRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body bukan JSON valid: %v", err)
		}
		requests = append(requests, body)
		if len(requests) == 1 {
			w.Write([]byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"lihat_menu","args":{}}}]}}]}`))
			return
		}
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Ini menu mode"}]}}]}`))
	}))
	defer srv.Close()

	c := New("kunci", "model")
	c.baseURL = srv.URL
	c.Configure(Config{
		Menu:        "MENU GLOBAL: .ping .saldo",
		MenuSummary: "RINGKASAN GLOBAL: .ping .saldo",
	})

	override := &MenuOverride{
		Menu:        "MENU MODE: .ping .mc status",
		MenuSummary: "RINGKASAN MODE: .ping .mc status",
	}
	answer, err := c.AskWithProfileAsToolsMenu(context.Background(), "chat|a", "lihat menu", "", "", "", nil, override)
	if err != nil {
		t.Fatal(err)
	}
	if answer != "Ini menu mode" {
		t.Errorf("jawaban = %q", answer)
	}
	if len(requests) != 2 {
		t.Fatalf("permintaan = %d, mau 2", len(requests))
	}
	sys := systemText(requests[0])
	if !strings.Contains(sys, "RINGKASAN MODE: .ping .mc status") {
		t.Errorf("prompt tidak memakai ringkasan mode: %q", sys)
	}
	if strings.Contains(sys, "RINGKASAN GLOBAL") {
		t.Errorf("prompt masih memuat ringkasan global: %q", sys)
	}
	if len(requests[0].Tools) != 1 || requests[0].Tools[0].FunctionDeclarations[0].Name != toolMenuName {
		t.Fatalf("tool lihat_menu tidak ditawarkan untuk menu override: %+v", requests[0].Tools)
	}
	fr := requests[1].Contents[2].Parts[0].FunctionResponse
	if fr == nil {
		t.Fatalf("functionResponse kosong: %+v", requests[1].Contents)
	}
	result, _ := fr.Response["result"].(string)
	if !strings.Contains(result, "MENU MODE: .ping .mc status") || strings.Contains(result, "MENU GLOBAL") {
		t.Errorf("hasil lihat_menu = %q, mau menu mode", result)
	}

	// Konfigurasi global tidak boleh ikut berubah karena override per permintaan.
	if got := c.systemWithDataFor(""); !strings.Contains(got, "RINGKASAN GLOBAL") {
		t.Errorf("ringkasan global hilang setelah override: %q", got)
	}
}

func TestAskMenuOverrideWithoutGlobalMenuOffersTool(t *testing.T) {
	var first apiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&first)
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	}))
	defer srv.Close()

	c := New("kunci", "model")
	c.baseURL = srv.URL
	// Menu global kosong: tanpa override lihat_menu tidak ditawarkan.
	if tools := c.tools(); len(tools) != 0 {
		t.Fatalf("menu global kosong seharusnya tanpa tool: %+v", tools)
	}
	_, err := c.AskWithProfileAsToolsMenu(context.Background(), "", "halo", "", "", "", nil, &MenuOverride{Menu: "MENU MODE: .mc status", MenuSummary: "RINGKASAN MODE"})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Tools) != 1 || first.Tools[0].FunctionDeclarations[0].Name != toolMenuName {
		t.Errorf("override menu harus menawarkan lihat_menu: %+v", first.Tools)
	}
	if sys := systemText(first); !strings.Contains(sys, "RINGKASAN MODE") {
		t.Errorf("prompt tidak memakai ringkasan mode: %q", sys)
	}
}

func TestImageAndSummarizeMenuOverride(t *testing.T) {
	var systems []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body apiRequest
		json.NewDecoder(r.Body).Decode(&body)
		systems = append(systems, systemText(body))
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"jawaban"}]}}]}`))
	}))
	defer srv.Close()

	c := New("kunci", "model")
	c.baseURL = srv.URL
	c.Configure(Config{MenuSummary: "RINGKASAN GLOBAL"})
	override := &MenuOverride{MenuSummary: "RINGKASAN MODE MC"}

	if _, err := c.AskImageWithProfileMenu(context.Background(), "apa ini?", []byte{1}, "image/png", "", override); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SummarizeWithMenu(context.Background(), "teks", override); err != nil {
		t.Fatal(err)
	}
	if len(systems) != 2 {
		t.Fatalf("permintaan = %d, mau 2", len(systems))
	}
	for i, sys := range systems {
		if !strings.Contains(sys, "RINGKASAN MODE MC") || strings.Contains(sys, "RINGKASAN GLOBAL") {
			t.Errorf("permintaan %d tidak memakai ringkasan mode: %q", i, sys)
		}
	}
}

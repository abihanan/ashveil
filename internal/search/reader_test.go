package search

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func response(status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestReadabilityReaderReadsHTMLAsMarkdown(t *testing.T) {
	var gotURL, gotUA, gotAccept string
	html := `<!doctype html><html><head><title>Judul Artikel</title><script>alert("x")</script></head>
<body><nav>Menu samping</nav>
<article><h1>Judul Artikel</h1>
<p>Isi utama artikel yang cukup panjang supaya readability mengenali bagian ini sebagai konten utama halaman.</p>
<p>Paragraf kedua berisi informasi penting yang perlu dibaca.</p></article>
<footer>Hak cipta</footer></body></html>`
	r := NewReadabilityReader()
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotURL = req.URL.String()
		gotUA = req.Header.Get("User-Agent")
		gotAccept = req.Header.Get("Accept")
		return response(http.StatusOK, "text/html; charset=utf-8", html), nil
	})
	page, err := r.Read(context.Background(), "https://contoh.test/artikel")
	if err != nil {
		t.Fatal(err)
	}
	if gotURL != "https://contoh.test/artikel" {
		t.Errorf("URL diminta = %q", gotURL)
	}
	if !strings.Contains(gotUA, "AshveilBot") || !strings.Contains(gotAccept, "text/html") {
		t.Errorf("header = UA %q Accept %q", gotUA, gotAccept)
	}
	if !strings.Contains(page, "Judul Artikel") || !strings.Contains(page, "Isi utama artikel") || !strings.Contains(page, "Paragraf kedua") {
		t.Errorf("isi halaman = %q", page)
	}
	if strings.Contains(page, "alert(") {
		t.Errorf("script ikut terbaca: %q", page)
	}
}

func TestReadabilityReaderPlainText(t *testing.T) {
	r := NewReadabilityReader()
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(http.StatusOK, "text/plain; charset=utf-8", "  halo   dunia \n\n\n isi\t kedua  \n"), nil
	})
	page, err := r.Read(context.Background(), "https://contoh.test/teks")
	if err != nil {
		t.Fatal(err)
	}
	if page != "halo dunia\n\nisi kedua" {
		t.Errorf("teks = %q", page)
	}
}

func TestReadabilityReaderTruncatesByRunes(t *testing.T) {
	long := strings.Repeat("é", 4000)
	html := "<html><body><article><h1>Panjang</h1><p>" + long + "</p></article></body></html>"
	r := NewReadabilityReader()
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(http.StatusOK, "text/html", html), nil
	})
	page, err := r.Read(context.Background(), "https://contoh.test/panjang")
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(page) {
		t.Error("hasil bukan UTF-8 valid")
	}
	if n := utf8.RuneCountInString(page); n != DefaultMaxPageRunes {
		t.Errorf("jumlah rune = %d, mau %d", n, DefaultMaxPageRunes)
	}
	if !strings.HasSuffix(page, "...") {
		t.Error("halaman panjang harus dipotong dengan ...")
	}
}

func TestReadabilityReaderRejectsLocalAndInvalidURLs(t *testing.T) {
	r := NewReadabilityReader()
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Errorf("request tidak boleh dikirim ke %q", req.URL)
		return nil, errors.New("tidak boleh")
	})
	for _, raw := range []string{
		"",
		"ftp://contoh.test/artikel",
		"https://user:pass@contoh.test/artikel",
		"http://localhost:8080/x",
		"http://127.0.0.1:8080/x",
		"http://192.168.1.1/x",
		"http://10.0.0.1/x",
		"http://172.16.0.1/x",
		"http://169.254.169.254/latest",
		"http://[::1]/x",
		"http://[fc00::1]/x",
	} {
		if _, err := r.Read(context.Background(), raw); err == nil {
			t.Errorf("Read(%q) harus error", raw)
		}
	}
}

func TestReadabilityReaderBlocksRedirectToLocal(t *testing.T) {
	calls := 0
	r := NewReadabilityReader()
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		res := response(http.StatusFound, "text/html", "")
		res.Header.Set("Location", "http://127.0.0.1:8080/rahasia")
		return res, nil
	})
	if _, err := r.Read(context.Background(), "https://contoh.test/artikel"); err == nil {
		t.Fatal("redirect ke alamat lokal harus ditolak")
	}
	if calls != 1 {
		t.Errorf("request = %d, mau 1", calls)
	}
}

func TestReadabilityReaderHTTPErrorAndContentType(t *testing.T) {
	r := NewReadabilityReader()
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(http.StatusBadGateway, "text/html", "rahasia"), nil
	})
	_, err := r.Read(context.Background(), "https://contoh.test/artikel")
	if err == nil || !strings.Contains(err.Error(), "502") || strings.Contains(err.Error(), "rahasia") {
		t.Fatalf("error HTTP = %v", err)
	}

	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return response(http.StatusOK, "application/pdf", "%PDF-1.7"), nil
	})
	_, err = r.Read(context.Background(), "https://contoh.test/berkas.pdf")
	if err == nil || !strings.Contains(err.Error(), "tidak didukung") {
		t.Fatalf("error content-type = %v", err)
	}
}

func TestCleanPageText(t *testing.T) {
	got := CleanPageText("  a\t b  \r\n\r\n\r\n    kode  x\r\n")
	want := "a b\n\nkode x"
	if got != want {
		t.Errorf("CleanPageText = %q, mau %q", got, want)
	}
}

func TestHardTruncateRunes(t *testing.T) {
	if got := HardTruncateRunes("halo", 10); got != "halo" {
		t.Errorf("pendek = %q", got)
	}
	got := HardTruncateRunes("ééééé", 4)
	if got != "é..." || utf8.RuneCountInString(got) != 4 {
		t.Errorf("truncate = %q (%d rune)", got, utf8.RuneCountInString(got))
	}
	if got := HardTruncateRunes("abcde", 2); got != "ab" {
		t.Errorf("max kecil = %q", got)
	}
}

func TestIsPublicIP(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "::1", "fc00::1", "fe80::1"} {
		if isPublicIP(net.ParseIP(raw)) {
			t.Errorf("%s harus dianggap lokal", raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		if !isPublicIP(net.ParseIP(raw)) {
			t.Errorf("%s harus dianggap publik", raw)
		}
	}
}

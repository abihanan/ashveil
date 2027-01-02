package guard

import "testing"

func TestParseCommand(t *testing.T) {
	cases := []struct {
		in, name, args string
	}{
		{".ping", "ping", ""},
		{"  .MENU  ", "menu", ""},
		{"halo bot", "", ""},
		{".tanya apa ini?", "tanya", "apa ini?"},
		{".", "", ""},
		{". ping", "", ""},
	}
	for _, c := range cases {
		name, args := ParseCommand(c.in)
		if name != c.name || args != c.args {
			t.Errorf("ParseCommand(%q) = (%q, %q), mau (%q, %q)", c.in, name, args, c.name, c.args)
		}
	}
}

func TestUserPart(t *testing.T) {
	if got := UserPart("628123:4@s.whatsapp.net"); got != "628123" {
		t.Errorf("UserPart = %q", got)
	}
	if got := UserPart("+62 812-3"); got != "628123" {
		t.Errorf("UserPart = %q", got)
	}
}

func TestIsOwner(t *testing.T) {
	if !IsOwner([]string{"628111"}, "628111") {
		t.Error("owner PN harus dikenali")
	}
	if !IsOwner([]string{"999", "628111"}, "+628111") {
		t.Error("owner via @lid alt harus dikenali")
	}
	if IsOwner([]string{"628222"}, "628111") {
		t.Error("bukan owner")
	}
	if IsOwner([]string{"628111"}, "") {
		t.Error("env kosong = tidak ada pemilik")
	}
}

func TestMentionsAndReply(t *testing.T) {
	botUsers := []string{"628000", "555000"}
	if !HasBotMention([]string{"555000@lid"}, botUsers) {
		t.Error("mention @lid bot harus terdeteksi")
	}
	if HasBotMention([]string{"628111@s.whatsapp.net"}, botUsers) {
		t.Error("mention orang lain bukan mention bot")
	}
	if !IsReplyToBot("555000@lid", botUsers) {
		t.Error("reply ke pesan bot harus terdeteksi")
	}
	if IsReplyToBot("628111@s.whatsapp.net", botUsers) {
		t.Error("reply ke orang lain bukan reply ke bot")
	}
	if IsReplyToBot("", botUsers) {
		t.Error("tanpa participant bukan reply ke bot")
	}
}

func TestExtractBotPrompt(t *testing.T) {
	cases := []struct {
		text, name, want string
		ok               bool
	}{
		{"Ashveil, lihat menu", "Ashveil", "lihat menu", true},
		{"halo ashveil apa kabar?", "Ashveil", "halo apa kabar?", true},
		{"ASHVEIL", "Ashveil", "ASHVEIL", true},
		{"@Ashveil tolong jelaskan", "Ashveil", "tolong jelaskan", true},
		{"ashveil2 bukan panggilan", "Ashveil", "", false},
		{"theashveil bukan panggilan", "Ashveil", "", false},
		{"tanpa nama bot", "Ashveil", "", false},
		{"halo", "", "", false},
		{"", "Ashveil", "", false},
	}
	for _, c := range cases {
		got, ok := ExtractBotPrompt(c.text, c.name)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("ExtractBotPrompt(%q, %q) = (%q, %v), mau (%q, %v)", c.text, c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestExtractBotPrompts(t *testing.T) {
	names := []string{"Ashveil", "Nova", "Ash Veil"}
	cases := []struct {
		text, want string
		ok         bool
	}{
		{"Nova, lihat menu", "lihat menu", true},
		{"halo ashveil dan nova", "halo dan", true},
		{"@Nova tolong jelaskan", "tolong jelaskan", true},
		{"Ash Veil, apa kabar?", "apa kabar?", true},
		{"halo nova2", "", false},
		{"tanpa nama bot", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := ExtractBotPrompts(c.text, names)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("ExtractBotPrompts(%q) = (%q, %v), mau (%q, %v)", c.text, got, ok, c.want, c.ok)
		}
	}
	if got, ok := ExtractBotPrompts("halo Nova", []string{"", "  "}); ok || got != "" {
		t.Errorf("nama kosong harus false, dapat (%q, %v)", got, ok)
	}
}

func TestExtractBotPromptMatch(t *testing.T) {
	names := []string{"Ashveil", "Nova", "Ash Veil"}
	cases := []struct {
		text, wantClean, wantName string
		ok                        bool
	}{
		{"Nova, lihat menu", "lihat menu", "Nova", true},
		{"halo ashveil dan nova", "halo dan", "Ashveil", true},
		{"@NOVA tolong", "tolong", "Nova", true},
		{"Ash Veil, apa kabar?", "apa kabar?", "Ash Veil", true},
		{"tanpa nama bot", "", "", false},
	}
	for _, c := range cases {
		clean, name, ok := ExtractBotPromptMatch(c.text, names)
		if ok != c.ok || clean != c.wantClean || name != c.wantName {
			t.Errorf("ExtractBotPromptMatch(%q) = (%q, %q, %v), mau (%q, %q, %v)",
				c.text, clean, name, ok, c.wantClean, c.wantName, c.ok)
		}
	}
}

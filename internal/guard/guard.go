// Package guard berisi aturan kapan bot menjawab dan siapa pemiliknya.
// Sengaja tanpa kode WhatsApp supaya bisa dites tanpa jaringan.
package guard

import (
	"regexp"
	"strings"
	"unicode"
)

// UserPart mengambil bagian angka dari JID atau nomor telepon.
func UserPart(s string) string {
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseCommand memisahkan nama perintah dan argumennya.
// Nama kosong berarti teks bukan perintah.
func ParseCommand(text string) (name, args string) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, ".") {
		return "", ""
	}
	rest := t[1:]
	name, args = rest, ""
	if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
		name, args = rest[:i], strings.TrimSpace(rest[i:])
	}
	name = strings.ToLower(name)
	if name == "" {
		return "", ""
	}
	return name, args
}

// IsOwner: pemilik dikenali dari salah satu JID-nya. Kosong = tidak ada pemilik.
func IsOwner(senderUsers []string, owner string) bool {
	o := UserPart(owner)
	if o == "" {
		return false
	}
	for _, u := range senderUsers {
		if u == o {
			return true
		}
	}
	return false
}

func HasBotMention(mentionedJIDs []string, botUsers []string) bool {
	for _, m := range mentionedJIDs {
		u := UserPart(m)
		if u == "" {
			continue
		}
		for _, b := range botUsers {
			if u == b {
				return true
			}
		}
	}
	return false
}

func IsReplyToBot(participant string, botUsers []string) bool {
	u := UserPart(participant)
	if u == "" {
		return false
	}
	for _, b := range botUsers {
		if u == b {
			return true
		}
	}
	return false
}

var (
	spaceBeforePunctRe = regexp.MustCompile(`\s+([,.:;!?-])`)
	multiSpaceRe       = regexp.MustCompile(`\s+`)
	edgeTrimRe         = regexp.MustCompile(`^[\s,:;-]+|[\s,:;-]+$`)
)

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func equalFoldRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if unicode.ToLower(a[i]) != unicode.ToLower(b[i]) {
			return false
		}
	}
	return true
}

// ExtractBotPrompt mendeteksi panggilan nama bot sebagai kata utuh di mana saja
// dalam pesan (mis. "Ashveil, lihat menu", "hi ashveil") lalu membuang nama
// bot dari prompt. Case-insensitive.
func ExtractBotPrompt(text, botName string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	name := strings.TrimSpace(botName)
	if trimmed == "" || name == "" {
		return "", false
	}
	runes := []rune(trimmed)
	nameRunes := []rune(name)
	spans := make([][2]int, 0, 1)
	for i := 0; i < len(runes); {
		if i+len(nameRunes) > len(runes) {
			break
		}
		if !equalFoldRunes(runes[i:i+len(nameRunes)], nameRunes) {
			i++
			continue
		}
		end := i + len(nameRunes)
		if end < len(runes) && isWordRune(runes[end]) {
			i++
			continue
		}
		if i > 0 && isWordRune(runes[i-1]) {
			i++
			continue
		}
		start := i
		if start > 0 && runes[start-1] == '@' {
			start--
		}
		spans = append(spans, [2]int{start, end})
		i = end
	}
	if len(spans) == 0 {
		return "", false
	}
	var b strings.Builder
	last := 0
	for _, span := range spans {
		b.WriteString(string(runes[last:span[0]]))
		b.WriteByte(' ')
		last = span[1]
	}
	b.WriteString(string(runes[last:]))
	rest := b.String()
	rest = spaceBeforePunctRe.ReplaceAllString(rest, "${1}")
	rest = multiSpaceRe.ReplaceAllString(rest, " ")
	rest = edgeTrimRe.ReplaceAllString(rest, "")
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return trimmed, true
	}
	return rest, true
}

package guard

import (
	"regexp"
	"strings"
)

var phoneRe = regexp.MustCompile(`^\d{9,15}$`)

// Member adalah data anggota grup yang dibutuhkan untuk cek izin.
type Member struct {
	JID          string
	PhoneNumber  string
	LID          string
	IsAdmin      bool
	IsSuperAdmin bool
}

// MatchesMember mencocokkan anggota dengan daftar user part pengirim.
// JID bisa berupa nomor telepon atau @lid, jadi ketiganya dibandingkan.
func MatchesMember(m Member, userParts []string) bool {
	for _, raw := range []string{m.JID, m.PhoneNumber, m.LID} {
		u := UserPart(raw)
		if u == "" {
			continue
		}
		for _, p := range userParts {
			if u == p {
				return true
			}
		}
	}
	return false
}

// FindMember mencari anggota grup yang cocok dengan user part pengirim.
func FindMember(members []Member, userParts []string) (Member, bool) {
	for _, m := range members {
		if MatchesMember(m, userParts) {
			return m, true
		}
	}
	return Member{}, false
}

// IsGroupAdmin: anggota yang cocok adalah admin atau superadmin.
func IsGroupAdmin(members []Member, userParts []string) bool {
	m, ok := FindMember(members, userParts)
	return ok && (m.IsAdmin || m.IsSuperAdmin)
}

// PhoneJID mengubah nomor di argumen (boleh diawali @ atau +) menjadi JID.
func PhoneJID(args string) (string, bool) {
	s := strings.TrimSpace(args)
	s = strings.TrimPrefix(s, "@")
	s = strings.TrimPrefix(s, "+")
	if !phoneRe.MatchString(s) {
		return "", false
	}
	return s + "@s.whatsapp.net", true
}

// TargetJID memilih target aksi grup dari reply, mention, atau nomor di argumen.
// Hasil selalu berupa JID siap di-parse (nomor teks jadi ...@s.whatsapp.net).
func TargetJID(replyParticipant string, mentionedJIDs []string, args string) (string, bool) {
	if p := strings.TrimSpace(replyParticipant); p != "" {
		return p, true
	}
	for _, m := range mentionedJIDs {
		if m = strings.TrimSpace(m); m != "" {
			return m, true
		}
	}
	return PhoneJID(args)
}

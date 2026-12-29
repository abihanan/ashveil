package guard

import "testing"

func TestFindMemberAndAdmin(t *testing.T) {
	members := []Member{
		{JID: "111@lid", PhoneNumber: "628111@s.whatsapp.net", LID: "111@lid", IsAdmin: true},
		{JID: "628222@s.whatsapp.net", PhoneNumber: "628222@s.whatsapp.net", IsSuperAdmin: true},
		{JID: "333@lid", LID: "333@lid"},
	}
	if m, ok := FindMember(members, []string{"628111"}); !ok || m.JID != "111@lid" {
		t.Errorf("cari lewat PhoneNumber = %+v, %v", m, ok)
	}
	if m, ok := FindMember(members, []string{"111"}); !ok || m.PhoneNumber != "628111@s.whatsapp.net" {
		t.Errorf("cari lewat LID = %+v, %v", m, ok)
	}
	if _, ok := FindMember(members, []string{"999"}); ok {
		t.Error("anggota tak dikenal tidak boleh ditemukan")
	}
	if !IsGroupAdmin(members, []string{"628111"}) {
		t.Error("admin harus terdeteksi")
	}
	if !IsGroupAdmin(members, []string{"628222"}) {
		t.Error("superadmin harus terdeteksi")
	}
	if IsGroupAdmin(members, []string{"333"}) {
		t.Error("member biasa bukan admin")
	}
	if IsGroupAdmin(members, []string{"999"}) {
		t.Error("bukan anggota bukan admin")
	}
}

func TestPhoneJID(t *testing.T) {
	for _, in := range []string{"628222123456", "@628222123456", "+628222123456"} {
		if got, ok := PhoneJID(in); !ok || got != "628222123456@s.whatsapp.net" {
			t.Errorf("PhoneJID(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "abc", "123", "628222123456 halo", "628222123456@s.whatsapp.net"} {
		if _, ok := PhoneJID(in); ok {
			t.Errorf("PhoneJID(%q) tidak boleh valid", in)
		}
	}
}

func TestTargetJID(t *testing.T) {
	if got, ok := TargetJID("628999@s.whatsapp.net", []string{"628111@lid"}, "628222"); !ok || got != "628999@s.whatsapp.net" {
		t.Errorf("reply harus menang: %q, %v", got, ok)
	}
	if got, ok := TargetJID("", []string{"628111@lid"}, ""); !ok || got != "628111@lid" {
		t.Errorf("mention = %q, %v", got, ok)
	}
	if got, ok := TargetJID("", nil, "@628222123456"); !ok || got != "628222123456@s.whatsapp.net" {
		t.Errorf("nomor = %q, %v", got, ok)
	}
	for _, args := range []string{"", "abc", "123", "628222123456 extra"} {
		if _, ok := TargetJID("", nil, args); ok {
			t.Errorf("args %q tidak boleh valid", args)
		}
	}
}

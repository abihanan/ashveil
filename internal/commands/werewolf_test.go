package commands

import (
	"strings"
	"testing"
)

func startWW(t *testing.T, m *WerewolfManager, names ...string) (string, []WWRole) {
	t.Helper()
	chat := "grup@g.us"
	for i, n := range names {
		m.JoinOrCreate(chat, n, n+"@s.whatsapp.net", n)
		if i == 0 {
			continue
		}
	}
	roles, _, ok := m.Start(chat, names[0])
	if !ok {
		t.Fatal("Start gagal")
	}
	return chat, roles
}

func roleOf(roles []WWRole, id string) string {
	for _, r := range roles {
		if r.ID == id {
			return r.Role
		}
	}
	return ""
}

func aliveIndex(m *WerewolfManager, chat, id string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.games[chat]
	for i, p := range alivePlayers(g) {
		if p.ID == id {
			return i + 1
		}
	}
	return 0
}

func TestWerewolfLobbyRules(t *testing.T) {
	m := NewWerewolfManager()
	chat := "g@g.us"
	if _, ok := m.Cancel(chat, "a"); ok {
		t.Error("cancel tanpa game harus gagal")
	}
	m.JoinOrCreate(chat, "a", "a@s.whatsapp.net", "A")
	m.JoinOrCreate(chat, "b", "b@s.whatsapp.net", "B")
	if _, _, ok := m.Start(chat, "b"); ok {
		t.Error("non-host tidak boleh start")
	}
	if _, _, ok := m.Start(chat, "a"); ok {
		t.Error("start dengan 2 pemain harus gagal")
	}
	m.JoinOrCreate(chat, "c", "c@s.whatsapp.net", "C")
	if _, _, ok := m.Start(chat, "a"); !ok {
		t.Error("start dengan 3 pemain harus berhasil")
	}
	if _, _, ok := m.Start(chat, "a"); ok {
		t.Error("start dua kali harus gagal")
	}
}

func TestWerewolfWolfWins(t *testing.T) {
	m := NewWerewolfManager()
	chat, roles := startWW(t, m, "a", "b", "c")
	wolf := ""
	var villagers []string
	for _, r := range roles {
		if r.Role == "werewolf" {
			wolf = r.ID
		} else {
			villagers = append(villagers, r.ID)
		}
	}
	if wolf == "" || len(villagers) != 2 {
		t.Fatalf("pembagian peran salah: %+v", roles)
	}
	if out := m.Kill(chat, villagers[0], 1); out.OK {
		t.Error("warga tidak boleh membunuh")
	}
	idx := aliveIndex(m, chat, villagers[0])
	out := m.Kill(chat, wolf, idx)
	if !out.OK || !out.Finished || out.Winner != "werewolf" {
		t.Fatalf("hasil kill = %+v", out)
	}
	if len(out.Winners) != 1 || out.Winners[0] != wolf {
		t.Errorf("pemenang = %v", out.Winners)
	}
}

func TestWerewolfVillagersWinByVote(t *testing.T) {
	m := NewWerewolfManager()
	chat, roles := startWW(t, m, "a", "b", "c", "d")
	wolf := ""
	var villagers []string
	for _, r := range roles {
		if r.Role == "werewolf" {
			wolf = r.ID
		} else {
			villagers = append(villagers, r.ID)
		}
	}
	if roleOf(roles, wolf) != "werewolf" {
		t.Fatal("tidak ada werewolf")
	}
	out := m.Kill(chat, wolf, aliveIndex(m, chat, villagers[0]))
	if !out.OK || out.Finished {
		t.Fatalf("malam pertama harus lanjut ke siang: %+v", out)
	}
	// 3 pemain hidup: wolf + 2 warga. Warga vote wolf, wolf vote warga.
	m.Vote(chat, wolf, aliveIndex(m, chat, villagers[1]))
	m.Vote(chat, villagers[1], aliveIndex(m, chat, wolf))
	out = m.Vote(chat, villagers[2], aliveIndex(m, chat, wolf))
	if !out.OK || !out.Finished || out.Winner != "warga" {
		t.Fatalf("hasil vote = %+v", out)
	}
	if len(out.Winners) != 3 {
		t.Errorf("semua warga (termasuk mati) harus menang, dapat %v", out.Winners)
	}
}

func TestWerewolfKillAnyPrivate(t *testing.T) {
	m := NewWerewolfManager()
	chat, roles := startWW(t, m, "a", "b", "c")
	wolf := ""
	victim := ""
	for _, r := range roles {
		if r.Role == "werewolf" {
			wolf = r.ID
		} else if victim == "" {
			victim = r.ID
		}
	}
	out, gotChat, ok := m.KillAny(wolf, aliveIndex(m, chat, victim))
	if !ok || gotChat != chat || !out.OK {
		t.Fatalf("KillAny = %+v chat=%q ok=%v", out, gotChat, ok)
	}
	if !strings.Contains(out.Text, "Werewolf") {
		t.Errorf("teks akhir tidak menyebut pemenang: %s", out.Text)
	}
}

func TestWerewolfTieNoElimination(t *testing.T) {
	m := NewWerewolfManager()
	chat, roles := startWW(t, m, "a", "b", "c", "d")
	wolf := ""
	var villagers []string
	for _, r := range roles {
		if r.Role == "werewolf" {
			wolf = r.ID
		} else {
			villagers = append(villagers, r.ID)
		}
	}
	m.Kill(chat, wolf, aliveIndex(m, chat, villagers[0]))
	// 3 hidup: wolf, v1, v2. wolf vote v1, v1 vote v2, v2 vote wolf -> seri.
	m.Vote(chat, wolf, aliveIndex(m, chat, villagers[1]))
	m.Vote(chat, villagers[1], aliveIndex(m, chat, villagers[2]))
	out := m.Vote(chat, villagers[2], aliveIndex(m, chat, wolf))
	if !out.OK || out.Finished {
		t.Fatalf("seri tidak boleh mengakhiri game: %+v", out)
	}
	if !strings.Contains(out.Text, "seri") {
		t.Errorf("teks harus menyebut seri: %s", out.Text)
	}
	st, _ := m.Status(chat)
	if !strings.Contains(st, "Malam 2") {
		t.Errorf("harus masuk malam berikutnya: %s", st)
	}
}

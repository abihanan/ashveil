package commands

import (
	"fmt"
	"strings"
	"time"
)

const maxSuitGroupPlayers = 20

type suitGroupPlayer struct {
	ID     string
	Name   string
	Choice string
}

type suitGroup struct {
	HostID  string
	Players []*suitGroupPlayer
	upd     time.Time
}

func (s *suitGroup) updatedAt() time.Time { return s.upd }

type SuitGroupResult struct {
	Text    string
	OK      bool
	Winners []string
}

func suitGroupKey(chatKey string) string { return "suitgroup:" + chatKey }

func (g *GameManager) suitGroupTextLocked(s *suitGroup, prefix string) string {
	var sb strings.Builder
	if prefix != "" {
		sb.WriteString(prefix + "\n")
	}
	sb.WriteString(fmt.Sprintf("✊ Suit grup\nPemain (%d):\n", len(s.Players)))
	for i, p := range s.Players {
		sb.WriteString(fmt.Sprintf("%d. %s — %s\n", i+1, p.Name, p.Choice))
	}
	sb.WriteString("Ketik .suit batu|gunting|kertas untuk ikut/ganti pilihan, .suit start untuk mulai (host), .suit batal untuk batal.")
	return sb.String()
}

// JoinSuitGroup membuka lobi suit bila belum ada, atau ikut/ganti pilihan.
func (g *GameManager) JoinSuitGroup(chatKey, playerID, name, choice string) SuitGroupResult {
	if name == "" {
		name = "Pemain"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	key := suitGroupKey(chatKey)
	s, ok := g.getLocked(key).(*suitGroup)
	if !ok {
		s = &suitGroup{HostID: playerID, Players: []*suitGroupPlayer{{ID: playerID, Name: name, Choice: choice}}, upd: g.now()}
		g.states[key] = s
		return SuitGroupResult{Text: g.suitGroupTextLocked(s, "✊ Suit grup dibuka!"), OK: true}
	}
	for _, p := range s.Players {
		if p.ID == playerID {
			p.Choice = choice
			if name != "" && name != "Pemain" {
				p.Name = name
			}
			s.upd = g.now()
			return SuitGroupResult{Text: g.suitGroupTextLocked(s, "✅ Pilihan "+name+" diganti ke "+choice+"!"), OK: true}
		}
	}
	if len(s.Players) >= maxSuitGroupPlayers {
		return SuitGroupResult{Text: fmt.Sprintf("Suit grup sudah penuh (maks. %d pemain).", maxSuitGroupPlayers)}
	}
	s.Players = append(s.Players, &suitGroupPlayer{ID: playerID, Name: name, Choice: choice})
	s.upd = g.now()
	return SuitGroupResult{Text: g.suitGroupTextLocked(s, "✅ "+name+" ikut dengan "+choice+"!"), OK: true}
}

func (g *GameManager) SuitGroupStatus(chatKey string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(suitGroupKey(chatKey)).(*suitGroup)
	if !ok {
		return "", false
	}
	return g.suitGroupTextLocked(s, ""), true
}

func (g *GameManager) LeaveSuitGroup(chatKey, playerID string) SuitGroupResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := suitGroupKey(chatKey)
	s, ok := g.getLocked(key).(*suitGroup)
	if !ok {
		return SuitGroupResult{Text: "Belum ada suit grup."}
	}
	if playerID == s.HostID {
		delete(g.states, key)
		return SuitGroupResult{Text: "Suit grup dibatalkan oleh host.", OK: true}
	}
	for i, p := range s.Players {
		if p.ID == playerID {
			s.Players = append(s.Players[:i], s.Players[i+1:]...)
			s.upd = g.now()
			return SuitGroupResult{Text: g.suitGroupTextLocked(s, "👋 "+p.Name+" keluar."), OK: true}
		}
	}
	return SuitGroupResult{Text: "Kamu tidak ikut di suit grup ini."}
}

func (g *GameManager) CancelSuitGroup(chatKey, playerID string) SuitGroupResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := suitGroupKey(chatKey)
	s, ok := g.getLocked(key).(*suitGroup)
	if !ok {
		return SuitGroupResult{Text: "Tidak ada suit grup yang aktif."}
	}
	if playerID != s.HostID {
		return SuitGroupResult{Text: "Hanya pembuka suit grup yang bisa membatalkan."}
	}
	delete(g.states, key)
	return SuitGroupResult{Text: "Suit grup dibatalkan.", OK: true}
}

// SuitGroupWinnerChoice menentukan pilihan pemenang suit serentak; kosong
// berarti seri (semua sama atau ketiga pilihan muncul).
func SuitGroupWinnerChoice(choices []string) string {
	present := map[string]bool{}
	for _, c := range choices {
		present[c] = true
	}
	if len(present) != 2 {
		return ""
	}
	for _, c := range []string{"batu", "gunting", "kertas"} {
		if !present[c] {
			continue
		}
		for other := range present {
			if other != c && SuitResult(c, other) == "menang" {
				return c
			}
		}
	}
	return ""
}

func (g *GameManager) StartSuitGroup(chatKey, playerID string) SuitGroupResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := suitGroupKey(chatKey)
	s, ok := g.getLocked(key).(*suitGroup)
	if !ok {
		return SuitGroupResult{Text: "Belum ada suit grup. Buka dengan .suit batu|gunting|kertas."}
	}
	if playerID != s.HostID {
		return SuitGroupResult{Text: "Hanya pembuka suit grup yang bisa memulai."}
	}
	if len(s.Players) < 2 {
		return SuitGroupResult{Text: "Butuh minimal 2 pemain untuk mulai. Ajak member lain dengan .suit <pilihan>."}
	}
	var choices []string
	var sb strings.Builder
	sb.WriteString("✊ Hasil suit grup:\n")
	for _, p := range s.Players {
		sb.WriteString(fmt.Sprintf("%s: %s\n", p.Name, p.Choice))
		choices = append(choices, p.Choice)
	}
	winnerChoice := SuitGroupWinnerChoice(choices)
	delete(g.states, key)
	if winnerChoice == "" {
		sb.WriteString("🤝 Seri! Semua sama atau ketiga pilihan muncul.")
		return SuitGroupResult{Text: strings.TrimSpace(sb.String()), OK: true}
	}
	var winners []string
	var names []string
	for _, p := range s.Players {
		if p.Choice == winnerChoice {
			winners = append(winners, p.ID)
			names = append(names, p.Name)
		}
	}
	sb.WriteString(fmt.Sprintf("🎉 %s menang dengan %s!", strings.Join(names, ", "), winnerChoice))
	return SuitGroupResult{Text: strings.TrimSpace(sb.String()), OK: true, Winners: winners}
}

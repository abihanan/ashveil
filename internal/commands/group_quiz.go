package commands

import (
	"fmt"
	"strings"
	"time"
)

const maxKuisGroupPlayers = 20

type kuisGroupPlayer struct {
	ID   string
	Name string
}

type kuisGroup struct {
	HostID   string
	Diff     Difficulty
	Players  []kuisGroupPlayer
	Phase    string // waiting | playing
	Question string
	Options  []string
	Answer   int
	Reward   int64
	upd      time.Time
}

func (s *kuisGroup) updatedAt() time.Time { return s.upd }

type GroupKuisResult struct {
	Text       string
	OK         bool
	Handled    bool
	WinnerID   string
	WinnerName string
	Reward     int64
}

func kuisGroupKey(chatKey string) string { return "kuisgrup:" + chatKey }

func (g *GameManager) kuisGroupLobbyTextLocked(k *kuisGroup, prefix string) string {
	var sb strings.Builder
	if prefix != "" {
		sb.WriteString(prefix + "\n")
	}
	sb.WriteString(fmt.Sprintf("❓ Kuis grup (%s), hadiah %d koin\nPemain (%d):\n", k.Diff, k.Diff.RewardCoins(), len(k.Players)))
	for i, p := range k.Players {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, p.Name))
	}
	sb.WriteString("Ketik .kuis join untuk ikut, .kuis start untuk mulai (host), .kuis batal untuk batal.")
	return sb.String()
}

func (g *GameManager) kuisGroupQuestionTextLocked(k *kuisGroup) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("❓ Kuis grup (%s): %s\n", k.Diff, k.Question))
	for i, opt := range k.Options {
		fmt.Fprintf(&sb, "%c. %s\n", rune('A'+i), opt)
	}
	sb.WriteString(fmt.Sprintf("Siapa cepat! Jawab .kuis <A-D> atau kirim jawabannya. Hadiah %d koin.", k.Reward))
	return sb.String()
}

func (g *GameManager) CreateKuisGroup(chatKey, hostID, hostName string, diff Difficulty) GroupKuisResult {
	if hostName == "" {
		hostName = "Pemain"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	key := kuisGroupKey(chatKey)
	if g.getLocked(key) != nil {
		return GroupKuisResult{Text: "Masih ada kuis grup di grup ini. Ketik .kuis join untuk ikut atau tunggu selesai."}
	}
	k := &kuisGroup{
		HostID:  hostID,
		Diff:    diff,
		Players: []kuisGroupPlayer{{ID: hostID, Name: hostName}},
		Phase:   "waiting",
		upd:     g.now(),
	}
	g.states[key] = k
	return GroupKuisResult{Text: g.kuisGroupLobbyTextLocked(k, "❓ Kuis grup dibuka!"), OK: true}
}

func (g *GameManager) KuisGroupPhase(chatKey string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	k, ok := g.getLocked(kuisGroupKey(chatKey)).(*kuisGroup)
	if !ok {
		return "", false
	}
	return k.Phase, true
}

func (g *GameManager) KuisGroupStatus(chatKey string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	k, ok := g.getLocked(kuisGroupKey(chatKey)).(*kuisGroup)
	if !ok {
		return "", false
	}
	if k.Phase == "waiting" {
		return g.kuisGroupLobbyTextLocked(k, ""), true
	}
	return g.kuisGroupQuestionTextLocked(k), true
}

func (g *GameManager) JoinKuisGroup(chatKey, playerID, name string) GroupKuisResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	k, ok := g.getLocked(kuisGroupKey(chatKey)).(*kuisGroup)
	if !ok {
		return GroupKuisResult{Text: "Belum ada lobi kuis. Buka dengan .kuis [mudah|sedang|sulit]."}
	}
	if k.Phase != "waiting" {
		return GroupKuisResult{Text: "Kuis sedang berjalan, tunggu soal selesai."}
	}
	for _, p := range k.Players {
		if p.ID == playerID {
			return GroupKuisResult{Text: "Kamu sudah ikut di lobi kuis ini."}
		}
	}
	if len(k.Players) >= maxKuisGroupPlayers {
		return GroupKuisResult{Text: fmt.Sprintf("Lobi kuis sudah penuh (maks. %d pemain).", maxKuisGroupPlayers)}
	}
	if name == "" {
		name = "Pemain"
	}
	k.Players = append(k.Players, kuisGroupPlayer{ID: playerID, Name: name})
	k.upd = g.now()
	return GroupKuisResult{Text: g.kuisGroupLobbyTextLocked(k, "✅ "+name+" ikut!"), OK: true}
}

func (g *GameManager) LeaveKuisGroup(chatKey, playerID string) GroupKuisResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := kuisGroupKey(chatKey)
	k, ok := g.getLocked(key).(*kuisGroup)
	if !ok {
		return GroupKuisResult{Text: "Belum ada lobi kuis."}
	}
	if k.Phase != "waiting" {
		return GroupKuisResult{Text: "Kuis sedang berjalan. Host bisa membatalkan dengan .kuis batal."}
	}
	if playerID == k.HostID {
		delete(g.states, key)
		return GroupKuisResult{Text: "Lobi kuis dibatalkan oleh host.", OK: true}
	}
	for i, p := range k.Players {
		if p.ID == playerID {
			k.Players = append(k.Players[:i], k.Players[i+1:]...)
			k.upd = g.now()
			return GroupKuisResult{Text: g.kuisGroupLobbyTextLocked(k, "👋 "+p.Name+" keluar dari lobi."), OK: true}
		}
	}
	return GroupKuisResult{Text: "Kamu tidak ikut di lobi kuis ini."}
}

func (g *GameManager) CancelKuisGroup(chatKey, playerID string) GroupKuisResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := kuisGroupKey(chatKey)
	k, ok := g.getLocked(key).(*kuisGroup)
	if !ok {
		return GroupKuisResult{Text: "Belum ada kuis grup yang aktif."}
	}
	if playerID != k.HostID {
		return GroupKuisResult{Text: "Hanya pembuka lobi yang bisa membatalkan kuis."}
	}
	delete(g.states, key)
	return GroupKuisResult{Text: "Kuis grup dibatalkan.", OK: true}
}

func (g *GameManager) StartKuisGroup(chatKey, playerID string) GroupKuisResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	k, ok := g.getLocked(kuisGroupKey(chatKey)).(*kuisGroup)
	if !ok {
		return GroupKuisResult{Text: "Belum ada lobi kuis. Buka dengan .kuis [mudah|sedang|sulit]."}
	}
	if k.Phase != "waiting" {
		return GroupKuisResult{Text: "Kuis sudah berjalan. Jawab soalnya atau host ketik .kuis batal."}
	}
	if playerID != k.HostID {
		return GroupKuisResult{Text: "Hanya pembuka lobi yang bisa memulai kuis."}
	}
	if len(k.Players) < 2 {
		return GroupKuisResult{Text: "Butuh minimal 2 pemain untuk mulai. Ajak member lain dengan .kuis join."}
	}
	question, options, answer := kuisQuestionFor(g.rng, k.Diff)
	k.Question = question
	k.Options = options
	k.Answer = answer
	k.Reward = k.Diff.RewardCoins()
	k.Phase = "playing"
	k.upd = g.now()
	return GroupKuisResult{Text: g.kuisGroupQuestionTextLocked(k), OK: true}
}

func (g *GameManager) AnswerKuisGroup(chatKey, playerID, name, text string) GroupKuisResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := kuisGroupKey(chatKey)
	k, ok := g.getLocked(key).(*kuisGroup)
	if !ok || k.Phase != "playing" {
		return GroupKuisResult{Text: "Tidak ada kuis grup yang sedang berjalan."}
	}
	playerName := ""
	for _, p := range k.Players {
		if p.ID == playerID {
			playerName = p.Name
			break
		}
	}
	if playerName == "" {
		return GroupKuisResult{Text: "Kamu tidak ikut kuis ini."}
	}
	if name != "" && name != "Pemain" {
		playerName = name
	}
	idx, valid := kuisOptionIndex(k.Options, text)
	if !valid {
		return GroupKuisResult{Text: "Jawab dengan huruf A-D atau teks pilihan. Ketik .kuis untuk lihat soal."}
	}
	if idx != k.Answer {
		k.upd = g.now()
		return GroupKuisResult{
			Text:    fmt.Sprintf("❌ %s salah. Coba lagi!", playerName),
			OK:      true,
			Handled: true,
		}
	}
	correct := string(rune('A'+k.Answer)) + ". " + k.Options[k.Answer]
	reward := k.Reward
	delete(g.states, key)
	return GroupKuisResult{
		Text:       fmt.Sprintf("🎉 %s menjawab benar! Jawaban: %s", playerName, correct),
		OK:         true,
		Handled:    true,
		WinnerID:   playerID,
		WinnerName: playerName,
		Reward:     reward,
	}
}

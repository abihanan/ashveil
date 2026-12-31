package commands

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

const (
	WWMinPlayers    = 3
	WWMaxPlayers    = 20
	wwGameTTL       = 30 * time.Minute
	maxWerewolfGame = 200
)

type WWPhase string

const (
	WWPhaseLobby WWPhase = "lobby"
	WWPhaseNight WWPhase = "night"
	WWPhaseDay   WWPhase = "day"
	WWPhaseEnded WWPhase = "ended"
)

type WWPlayer struct {
	ID    string
	JID   string
	Name  string
	Role  string // "werewolf" atau "warga"
	Alive bool
}

type WWRole struct {
	ID   string
	JID  string
	Name string
	Role string
}

type WWOutcome struct {
	Text     string
	OK       bool
	Finished bool
	Winners  []string
	Losers   []string
	Winner   string
}

type wwGame struct {
	Chat    string
	HostID  string
	Phase   WWPhase
	Players []*WWPlayer
	Votes   map[string]string
	Day     int
	Winner  string
	upd     time.Time
}

// WerewolfManager menyimpan satu game werewolf per chat grup di memori.
type WerewolfManager struct {
	mu    sync.Mutex
	games map[string]*wwGame
	rng   *rand.Rand
	now   func() time.Time
}

func NewWerewolfManager() *WerewolfManager {
	return &WerewolfManager{
		games: map[string]*wwGame{},
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
		now:   time.Now,
	}
}

func (m *WerewolfManager) Cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
}

func (m *WerewolfManager) cleanupLocked() {
	now := m.now()
	for k, g := range m.games {
		if now.Sub(g.upd) > wwGameTTL {
			delete(m.games, k)
		}
	}
	for len(m.games) > maxWerewolfGame {
		var oldestKey string
		var oldest time.Time
		for k, g := range m.games {
			if oldestKey == "" || g.upd.Before(oldest) {
				oldestKey, oldest = k, g.upd
			}
		}
		if oldestKey == "" {
			break
		}
		delete(m.games, oldestKey)
	}
}

func (m *WerewolfManager) findPlayerLocked(g *wwGame, id string) *WWPlayer {
	for _, p := range g.Players {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func alivePlayers(g *wwGame) []*WWPlayer {
	var out []*WWPlayer
	for _, p := range g.Players {
		if p.Alive {
			out = append(out, p)
		}
	}
	return out
}

func aliveListText(g *wwGame) string {
	var sb strings.Builder
	for i, p := range alivePlayers(g) {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, p.Name))
	}
	return strings.TrimSpace(sb.String())
}

func wwWinner(g *wwGame) string {
	wolves, villagers := 0, 0
	for _, p := range g.Players {
		if !p.Alive {
			continue
		}
		if p.Role == "werewolf" {
			wolves++
		} else {
			villagers++
		}
	}
	if wolves == 0 {
		return "warga"
	}
	if wolves >= villagers {
		return "werewolf"
	}
	return ""
}

func (m *WerewolfManager) finishLocked(g *wwGame, winner string) WWOutcome {
	g.Phase = WWPhaseEnded
	g.Winner = winner
	var winners, losers []string
	for _, p := range g.Players {
		if p.Role == winner {
			winners = append(winners, p.ID)
		} else {
			losers = append(losers, p.ID)
		}
	}
	name := "Warga"
	if winner == "werewolf" {
		name = "Werewolf"
	}
	return WWOutcome{
		Text:     fmt.Sprintf("🏆 Tim %s menang!", name),
		OK:       true,
		Finished: true,
		Winners:  winners,
		Losers:   losers,
		Winner:   winner,
	}
}

// JoinOrCreate membuat lobby baru atau menambahkan pemain ke lobby yang ada.
func (m *WerewolfManager) JoinOrCreate(chat, id, jid, name string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	if name == "" {
		name = "Pemain"
	}
	g, ok := m.games[chat]
	if ok && g.Phase == WWPhaseEnded {
		delete(m.games, chat)
		ok = false
	}
	if !ok {
		g = &wwGame{
			Chat:    chat,
			HostID:  id,
			Phase:   WWPhaseLobby,
			Players: []*WWPlayer{{ID: id, JID: jid, Name: name, Alive: true}},
			Votes:   map[string]string{},
			upd:     m.now(),
		}
		m.games[chat] = g
		return fmt.Sprintf("🐺 Lobby werewolf dibuat oleh %s.\nPemain (1): %s\nKetik .ww join untuk gabung, lalu .ww start (pembuat lobby) untuk mulai (minimal %d pemain).", name, name, WWMinPlayers), true
	}
	if g.Phase != WWPhaseLobby {
		if m.findPlayerLocked(g, id) != nil {
			return "Game werewolf sedang berjalan. Ketik .ww status untuk melihat keadaan.", true
		}
		return "Game werewolf sedang berjalan di grup ini. Tunggu selesai atau host membatalkan dengan .ww cancel.", true
	}
	if m.findPlayerLocked(g, id) != nil {
		return "Kamu sudah bergabung di lobby werewolf.", true
	}
	if len(g.Players) >= WWMaxPlayers {
		return fmt.Sprintf("Lobby penuh (maksimal %d pemain).", WWMaxPlayers), true
	}
	g.Players = append(g.Players, &WWPlayer{ID: id, JID: jid, Name: name, Alive: true})
	g.upd = m.now()
	return fmt.Sprintf("✅ %s bergabung. Pemain (%d): %s", name, len(g.Players), wwNames(g)), true
}

func wwNames(g *wwGame) string {
	names := make([]string, 0, len(g.Players))
	for _, p := range g.Players {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

// Start memulai game, membagikan peran, dan masuk ke fase malam pertama.
func (m *WerewolfManager) Start(chat, actorID string) ([]WWRole, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	g, ok := m.games[chat]
	if !ok || g.Phase == WWPhaseEnded {
		return nil, "Belum ada lobby werewolf. Mulai dengan .ww", false
	}
	if g.Phase != WWPhaseLobby {
		return nil, "Game werewolf sudah berjalan.", false
	}
	if actorID != g.HostID {
		return nil, "Hanya pembuat lobby yang bisa memulai game (.ww start).", false
	}
	if len(g.Players) < WWMinPlayers {
		return nil, fmt.Sprintf("Minimal %d pemain untuk mulai werewolf. Ajak teman gabung dulu (.ww join).", WWMinPlayers), false
	}
	wolves := 1
	if len(g.Players) >= 6 {
		wolves = 2
	}
	order := m.rng.Perm(len(g.Players))
	for _, p := range g.Players {
		p.Alive = true
		p.Role = "warga"
	}
	for i := 0; i < wolves; i++ {
		g.Players[order[i]].Role = "werewolf"
	}
	g.Phase = WWPhaseNight
	g.Day = 1
	g.Votes = map[string]string{}
	g.Winner = ""
	g.upd = m.now()

	roles := make([]WWRole, 0, len(g.Players))
	for _, p := range g.Players {
		roles = append(roles, WWRole{ID: p.ID, JID: p.JID, Name: p.Name, Role: p.Role})
	}
	text := fmt.Sprintf("🐺 Werewolf dimulai! Malam %d.\nPemain hidup:\n%s\nWerewolf: pilih korban lewat chat pribadi bot dengan .ww kill <nomor> (atau di grup). Cek chat pribadi bot untuk peranmu.", g.Day, aliveListText(g))
	return roles, text, true
}

func (m *WerewolfManager) killLocked(g *wwGame, actorID string, targetNum int) WWOutcome {
	if g.Phase != WWPhaseNight {
		return WWOutcome{Text: "Sekarang bukan fase malam."}
	}
	actor := m.findPlayerLocked(g, actorID)
	if actor == nil || !actor.Alive || actor.Role != "werewolf" {
		return WWOutcome{Text: "Hanya werewolf yang masih hidup yang bisa memilih korban."}
	}
	alive := alivePlayers(g)
	if targetNum < 1 || targetNum > len(alive) {
		return WWOutcome{Text: fmt.Sprintf("Nomor target harus 1-%d.", len(alive))}
	}
	target := alive[targetNum-1]
	if target.ID == actor.ID {
		return WWOutcome{Text: "Tidak bisa memilih diri sendiri."}
	}
	if target.Role == "werewolf" {
		return WWOutcome{Text: "Tidak bisa memilih sesama werewolf."}
	}
	target.Alive = false
	g.upd = m.now()

	text := fmt.Sprintf("☀️ Pagi %d: %s tewas semalam. Dia adalah %s.", g.Day, target.Name, target.Role)
	if winner := wwWinner(g); winner != "" {
		out := m.finishLocked(g, winner)
		out.Text = text + "\n" + out.Text
		return out
	}
	g.Phase = WWPhaseDay
	g.Votes = map[string]string{}
	text += fmt.Sprintf("\n\nPemain hidup:\n%s\nVote di grup: .ww vote <nomor>", aliveListText(g))
	return WWOutcome{Text: text, OK: true}
}

// Kill memproses pilihan korban werewolf di chat grup.
func (m *WerewolfManager) Kill(chat, actorID string, targetNum int) WWOutcome {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	g, ok := m.games[chat]
	if !ok {
		return WWOutcome{Text: "Belum ada game werewolf di grup ini."}
	}
	return m.killLocked(g, actorID, targetNum)
}

// KillAny mencari game malam tempat pemain ini werewolf (untuk perintah lewat
// chat pribadi) lalu memproses pilihannya. Mengembalikan chat grup game.
func (m *WerewolfManager) KillAny(actorID string, targetNum int) (WWOutcome, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	for _, g := range m.games {
		if g.Phase != WWPhaseNight {
			continue
		}
		p := m.findPlayerLocked(g, actorID)
		if p != nil && p.Alive && p.Role == "werewolf" {
			return m.killLocked(g, actorID, targetNum), g.Chat, true
		}
	}
	return WWOutcome{Text: "Tidak ada game werewolf fase malam yang menunggu aksimu."}, "", false
}

// Vote memproses suara pemain di fase siang. Suara dihitung setelah semua
// pemain hidup memilih.
func (m *WerewolfManager) Vote(chat, voterID string, targetNum int) WWOutcome {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	g, ok := m.games[chat]
	if !ok {
		return WWOutcome{Text: "Belum ada game werewolf di grup ini."}
	}
	if g.Phase != WWPhaseDay {
		return WWOutcome{Text: "Voting hanya bisa dilakukan saat fase siang."}
	}
	voter := m.findPlayerLocked(g, voterID)
	if voter == nil || !voter.Alive {
		return WWOutcome{Text: "Hanya pemain yang masih hidup yang bisa vote."}
	}
	alive := alivePlayers(g)
	if targetNum < 1 || targetNum > len(alive) {
		return WWOutcome{Text: fmt.Sprintf("Nomor target harus 1-%d.", len(alive))}
	}
	target := alive[targetNum-1]
	if target.ID == voter.ID {
		return WWOutcome{Text: "Tidak bisa vote diri sendiri."}
	}
	g.Votes[voter.ID] = target.ID
	g.upd = m.now()

	need := len(alive)
	if len(g.Votes) < need {
		return WWOutcome{Text: fmt.Sprintf("🗳️ Vote %s dicatat (%d/%d).", voter.Name, len(g.Votes), need), OK: true}
	}

	counts := map[string]int{}
	for _, tid := range g.Votes {
		counts[tid]++
	}
	best, bestCount, tie := "", 0, false
	for _, p := range alive {
		c := counts[p.ID]
		if c > bestCount {
			best, bestCount, tie = p.ID, c, false
		} else if c == bestCount && c > 0 {
			tie = true
		}
	}

	var text string
	if tie || best == "" {
		text = "🗳️ Voting selesai: seri, tidak ada yang dieliminasi."
	} else {
		var eliminated *WWPlayer
		for _, p := range g.Players {
			if p.ID == best {
				eliminated = p
				break
			}
		}
		eliminated.Alive = false
		text = fmt.Sprintf("🗳️ Voting selesai: %s dieliminasi. Dia adalah %s.", eliminated.Name, eliminated.Role)
	}

	if winner := wwWinner(g); winner != "" {
		out := m.finishLocked(g, winner)
		out.Text = text + "\n" + out.Text
		return out
	}
	g.Phase = WWPhaseNight
	g.Day++
	g.Votes = map[string]string{}
	text += fmt.Sprintf("\n\n🌙 Malam %d. Werewolf pilih korban: .ww kill <nomor> (lewat chat pribadi bot).\nPemain hidup:\n%s", g.Day, aliveListText(g))
	return WWOutcome{Text: text, OK: true}
}

// Cancel membatalkan game; hanya host yang boleh.
func (m *WerewolfManager) Cancel(chat, actorID string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	g, ok := m.games[chat]
	if !ok {
		return "Tidak ada game werewolf di grup ini.", false
	}
	if g.HostID != actorID {
		return "Hanya pembuat lobby yang bisa membatalkan game.", false
	}
	delete(m.games, chat)
	return "Game werewolf dibatalkan.", true
}

// Active true kalau chat masih punya game werewolf yang belum selesai.
func (m *WerewolfManager) Active(chat string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	g, ok := m.games[chat]
	return ok && g.Phase != WWPhaseEnded
}

// Status menampilkan keadaan game di chat.
func (m *WerewolfManager) Status(chat string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	g, ok := m.games[chat]
	if !ok {
		return "Belum ada game werewolf. Mulai dengan .ww", false
	}
	switch g.Phase {
	case WWPhaseLobby:
		return fmt.Sprintf("🐺 Lobby werewolf (%d pemain): %s\nKetik .ww join atau .ww start (host).", len(g.Players), wwNames(g)), true
	case WWPhaseEnded:
		name := "Warga"
		if g.Winner == "werewolf" {
			name = "Werewolf"
		}
		return fmt.Sprintf("Game werewolf sudah selesai. Pemenang: %s.", name), true
	case WWPhaseNight:
		return fmt.Sprintf("🌙 Malam %d. Werewolf sedang memilih korban.\nPemain hidup:\n%s", g.Day, aliveListText(g)), true
	default:
		return fmt.Sprintf("☀️ Siang %d. Voting berjalan (%d suara masuk).\nPemain hidup:\n%s\nVote: .ww vote <nomor>", g.Day, len(g.Votes), aliveListText(g)), true
	}
}

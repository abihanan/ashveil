package commands

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const maxLobbyPlayers = 20

type lobbyPlayer struct {
	ID   string
	Name string
	Left int
	Out  bool
}

type groupLobby struct {
	GameKey string
	HostID  string
	Diff    Difficulty
	Bet     int64
	Players []*lobbyPlayer
	Phase   string // waiting | playing
	Prompt  GamePrompt
	// Soal milik lobi sendiri untuk game satu jawaban (kuis, kuismath, kuiskimia).
	Question   string
	Options    []string
	AnswerIdx  int
	Numeric    float64
	IsNumeric  bool
	AnswerText string
	upd        time.Time
}

func (s *groupLobby) updatedAt() time.Time { return s.upd }

// GroupLobbyResult adalah hasil aksi lobi grup untuk semua game tebak/kuis.
type GroupLobbyResult struct {
	Text       string
	OK         bool
	Handled    bool
	WinnerID   string
	WinnerName string
	Reward     int64 // hadiah gratis per level kalau tanpa taruhan
	Pot        int64 // total taruhan kalau ada taruhan
	Bet        int64
	Refunds    []CoinCredit
	Prompt     GamePrompt
	HasPrompt  bool
}

func groupLobbyKey(chatKey string) string { return "lobby:" + chatKey }

func lobbySharedKey(chatKey string) string { return "lobbygame:" + chatKey }

func lobbyAttempts(diff Difficulty) int {
	return attemptsForDifficulty(diff, 5, 3, 1)
}

func lobbyCustomGame(gameKey string) bool {
	switch gameKey {
	case "kuis", "kuismath", "kuiskimia":
		return true
	}
	return false
}

func (g *GameManager) getLobbyLocked(chatKey string) *groupLobby {
	l, _ := g.getLocked(groupLobbyKey(chatKey)).(*groupLobby)
	return l
}

func (g *GameManager) deleteLobbyLocked(chatKey string) {
	shared := lobbySharedKey(chatKey)
	delete(g.states, groupLobbyKey(chatKey))
	delete(g.states, shared)
	delete(g.rewards, shared)
	delete(g.staked, shared)
	delete(g.active, shared)
}

func lobbyPlayerLocked(l *groupLobby, playerID string) *lobbyPlayer {
	for _, p := range l.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

func lobbyAllOutLocked(l *groupLobby) bool {
	for _, p := range l.Players {
		if !p.Out {
			return false
		}
	}
	return len(l.Players) > 0
}

func lobbyRefundsLocked(l *groupLobby) []CoinCredit {
	if l.Bet <= 0 {
		return nil
	}
	var out []CoinCredit
	for _, p := range l.Players {
		out = append(out, CoinCredit{ID: p.ID, Amount: l.Bet})
	}
	return out
}

func (g *GameManager) lobbyTextLocked(l *groupLobby, prefix string) string {
	var sb strings.Builder
	if prefix != "" {
		sb.WriteString(prefix + "\n")
	}
	betText := ""
	if l.Bet > 0 {
		betText = fmt.Sprintf(", taruhan %d koin", l.Bet)
	} else {
		betText = fmt.Sprintf(", hadiah %d koin", l.Diff.RewardCoins())
	}
	sb.WriteString(fmt.Sprintf("🎮 %s grup (%s%s)\nPemain (%d):\n", l.GameKey, l.Diff, betText, len(l.Players)))
	for i, p := range l.Players {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, p.Name))
	}
	sb.WriteString(fmt.Sprintf("Ketik .%s join untuk ikut, .%s start untuk mulai (host), .%s batal untuk batal.", l.GameKey, l.GameKey, l.GameKey))
	return sb.String()
}

func (g *GameManager) lobbyPlayingTextLocked(chatKey string, l *groupLobby) string {
	var sb strings.Builder
	if lobbyCustomGame(l.GameKey) {
		sb.WriteString(fmt.Sprintf("🎮 %s grup (%s): %s\n", l.GameKey, l.Diff, l.Question))
		if !l.IsNumeric {
			for i, opt := range l.Options {
				fmt.Fprintf(&sb, "%c. %s\n", rune('A'+i), opt)
			}
		}
	} else if l.Prompt.Text != "" {
		sb.WriteString(l.Prompt.Text + "\n")
	} else {
		sb.WriteString(l.Prompt.Caption + "\n" + l.Prompt.ImageURL + "\n")
	}
	var left []string
	for _, p := range l.Players {
		if p.Out {
			left = append(left, p.Name+": gugur")
		} else {
			left = append(left, fmt.Sprintf("%s: %d", p.Name, p.Left))
		}
	}
	sb.WriteString("Kesempatan tersisa — " + strings.Join(left, ", "))
	return sb.String()
}

// CreateGroupLobby membuka lobi gameKey di grup; host otomatis ikut.
func (g *GameManager) CreateGroupLobby(chatKey, gameKey, hostID, hostName string, diff Difficulty, bet int64) GroupLobbyResult {
	if _, ok := gameLookup[gameKey]; !ok {
		return GroupLobbyResult{Text: "Game tidak dikenal."}
	}
	if bet < 0 || bet > MaxGameBet {
		return GroupLobbyResult{Text: "Taruhan tidak valid."}
	}
	if hostName == "" {
		hostName = "Pemain"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	if g.getLobbyLocked(chatKey) != nil {
		return GroupLobbyResult{Text: fmt.Sprintf("Masih ada lobi %s di grup ini. Ketik .%s join untuk ikut atau tunggu selesai.", gameKey, gameKey)}
	}
	l := &groupLobby{
		GameKey:   gameKey,
		HostID:    hostID,
		Diff:      diff,
		Bet:       bet,
		Players:   []*lobbyPlayer{{ID: hostID, Name: hostName, Left: lobbyAttempts(diff)}},
		Phase:     "waiting",
		AnswerIdx: -1,
		upd:       g.now(),
	}
	g.states[groupLobbyKey(chatKey)] = l
	return GroupLobbyResult{Text: g.lobbyTextLocked(l, "🎮 Lobi dibuka!"), OK: true, Bet: bet}
}

func (g *GameManager) GroupLobbyPhase(chatKey string) (phase, gameKey string, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		return "", "", false
	}
	return l.Phase, l.GameKey, true
}

// GroupLobbyBet mengembalikan taruhan lobi yang sedang menunggu.
func (g *GameManager) GroupLobbyBet(chatKey string) (int64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil || l.Phase != "waiting" {
		return 0, false
	}
	return l.Bet, true
}

func (g *GameManager) GroupLobbyStatus(chatKey string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		return "", false
	}
	if l.Phase == "waiting" {
		return g.lobbyTextLocked(l, ""), true
	}
	return g.lobbyPlayingTextLocked(chatKey, l), true
}

func (g *GameManager) JoinGroupLobby(chatKey, playerID, name string) GroupLobbyResult {
	if name == "" {
		name = "Pemain"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		return GroupLobbyResult{Text: "Belum ada lobi. Buka dengan perintah gamenya, misalnya .tebak mudah."}
	}
	if l.Phase != "waiting" {
		return GroupLobbyResult{Text: "Game grup sedang berjalan, tunggu selesai."}
	}
	if lobbyPlayerLocked(l, playerID) != nil {
		return GroupLobbyResult{Text: "Kamu sudah ikut di lobi ini.", Bet: l.Bet}
	}
	if len(l.Players) >= maxLobbyPlayers {
		return GroupLobbyResult{Text: fmt.Sprintf("Lobi sudah penuh (maks. %d pemain).", maxLobbyPlayers)}
	}
	l.Players = append(l.Players, &lobbyPlayer{ID: playerID, Name: name, Left: lobbyAttempts(l.Diff)})
	l.upd = g.now()
	return GroupLobbyResult{Text: g.lobbyTextLocked(l, "✅ "+name+" ikut!"), OK: true, Bet: l.Bet}
}

func (g *GameManager) LeaveGroupLobby(chatKey, playerID string) GroupLobbyResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		return GroupLobbyResult{Text: "Belum ada lobi."}
	}
	if l.Phase != "waiting" {
		return GroupLobbyResult{Text: "Game sedang berjalan. Host bisa membatalkan, atau ketik nyerah untuk keluar."}
	}
	if playerID == l.HostID {
		res := GroupLobbyResult{Text: "Lobi dibatalkan oleh host. Taruhan dikembalikan.", OK: true, Refunds: lobbyRefundsLocked(l)}
		g.deleteLobbyLocked(chatKey)
		return res
	}
	for i, p := range l.Players {
		if p.ID == playerID {
			l.Players = append(l.Players[:i], l.Players[i+1:]...)
			l.upd = g.now()
			res := GroupLobbyResult{Text: g.lobbyTextLocked(l, "👋 "+p.Name+" keluar dari lobi."), OK: true}
			if l.Bet > 0 {
				res.Refunds = []CoinCredit{{ID: p.ID, Amount: l.Bet}}
			}
			return res
		}
	}
	return GroupLobbyResult{Text: "Kamu tidak ikut di lobi ini."}
}

func (g *GameManager) CancelGroupLobby(chatKey, playerID string) GroupLobbyResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		return GroupLobbyResult{Text: "Tidak ada lobi yang aktif."}
	}
	if playerID != l.HostID {
		return GroupLobbyResult{Text: "Hanya pembuka lobi yang bisa membatalkan."}
	}
	res := GroupLobbyResult{Text: "Lobi grup dibatalkan. Taruhan dikembalikan.", OK: true, Refunds: lobbyRefundsLocked(l)}
	g.deleteLobbyLocked(chatKey)
	return res
}

func lobbyMistakeMetric(state gameState) (int, bool) {
	switch s := state.(type) {
	case *bankGameState:
		return s.tries, true
	case *tebakAngkaState:
		return s.tries, true
	case *katlaState:
		return len(s.guesses), true
	case *hangmanState:
		return len(s.wrong), true
	case *familyState:
		return s.wrong, true
	case *lontongState:
		return s.tries, true
	case *emojiState:
		return s.tries, true
	case *benderaState:
		return s.tries, true
	}
	return 0, false
}

func inflateLobbyLimits(state gameState, total int) {
	if total <= 0 {
		total = 1
	}
	switch s := state.(type) {
	case *bankGameState:
		s.maxTries = total
	case *tebakAngkaState:
		s.maxTries = total
	case *katlaState:
		s.maxAttempts = total
	case *hangmanState:
		s.maxWrong = total
	case *familyState:
		s.maxWrong = total
	case *lontongState:
		s.maxTries = total
	case *emojiState:
		s.maxTries = total
	case *benderaState:
		s.maxTries = total
	}
}

func (g *GameManager) StartGroupLobby(chatKey, playerID string) GroupLobbyResult {
	g.mu.Lock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		g.mu.Unlock()
		return GroupLobbyResult{Text: "Belum ada lobi. Buka dengan perintah gamenya."}
	}
	if l.Phase != "waiting" {
		g.mu.Unlock()
		return GroupLobbyResult{Text: "Game sudah berjalan. Jawab soalnya atau host ketik batal."}
	}
	if playerID != l.HostID {
		g.mu.Unlock()
		return GroupLobbyResult{Text: "Hanya pembuka lobi yang bisa memulai."}
	}
	if len(l.Players) < 2 {
		g.mu.Unlock()
		return GroupLobbyResult{Text: "Butuh minimal 2 pemain untuk mulai. Ajak member lain dengan join."}
	}
	gameKey, diff := l.GameKey, l.Diff
	custom := lobbyCustomGame(gameKey)
	numPlayers := len(l.Players)
	g.mu.Unlock()

	if custom {
		g.mu.Lock()
		defer g.mu.Unlock()
		l = g.getLobbyLocked(chatKey)
		if l == nil || l.Phase != "waiting" {
			return GroupLobbyResult{Text: "Lobi sudah berubah, coba lagi."}
		}
		l.Phase = "playing"
		l.upd = g.now()
		switch gameKey {
		case "kuis":
			q, opts, ans := kuisQuestionFor(g.rng, diff)
			l.Question, l.Options, l.AnswerIdx, l.IsNumeric = q, opts, ans, false
			l.AnswerText = fmt.Sprintf("%c. %s", rune('A'+ans), opts[ans])
		case "kuismath":
			p := newMathProblem(g.rng, diff)
			l.Question, l.Numeric, l.IsNumeric = p.Question, p.Answer, true
			l.AnswerText = FormatMathNumber(p.Answer)
			l.AnswerIdx = -1
		case "kuiskimia":
			p := newKimiaProblem(g.rng, diff)
			l.Question, l.Options, l.AnswerIdx = p.Question, p.Options, p.AnswerIdx
			l.Numeric, l.IsNumeric, l.AnswerText = p.Numeric, p.IsNumeric, p.AnswerText
			if !p.IsNumeric && p.AnswerIdx >= 0 && p.AnswerIdx < len(p.Options) {
				l.AnswerText = fmt.Sprintf("%c. %s", rune('A'+p.AnswerIdx), p.Options[p.AnswerIdx])
			}
		}
		return GroupLobbyResult{Text: g.lobbyPlayingTextLocked(chatKey, l), OK: true}
	}

	prompt := g.Start(lobbySharedKey(chatKey), gameKey, diff, 0)
	g.mu.Lock()
	defer g.mu.Unlock()
	l = g.getLobbyLocked(chatKey)
	if l == nil {
		return GroupLobbyResult{Text: "Lobi sudah berubah, coba lagi."}
	}
	if st := g.getLocked(lobbySharedKey(chatKey)); st != nil {
		inflateLobbyLimits(st, lobbyAttempts(diff)*numPlayers+10)
	}
	l.Prompt = prompt
	l.Phase = "playing"
	l.upd = g.now()
	return GroupLobbyResult{Text: g.lobbyPlayingTextLocked(chatKey, l), OK: true, Prompt: prompt, HasPrompt: true}
}

func (g *GameManager) lobbyFinishWinnerLocked(chatKey string, l *groupLobby, p *lobbyPlayer, detail string) GroupLobbyResult {
	res := GroupLobbyResult{
		Text:       detail,
		OK:         true,
		Handled:    true,
		WinnerID:   p.ID,
		WinnerName: p.Name,
	}
	if l.Bet > 0 {
		res.Pot = l.Bet * int64(len(l.Players))
	} else {
		res.Reward = l.Diff.RewardCoins()
	}
	g.deleteLobbyLocked(chatKey)
	return res
}

func (g *GameManager) lobbyFinishNoWinnerLocked(chatKey string, l *groupLobby, detail string) GroupLobbyResult {
	res := GroupLobbyResult{Text: detail, OK: true, Handled: true, Refunds: lobbyRefundsLocked(l)}
	g.deleteLobbyLocked(chatKey)
	return res
}

// AnswerGroupLobby memeriksa jawaban teks bebas dari pemain lobi yang berjalan.
func (g *GameManager) AnswerGroupLobby(chatKey, playerID, name, text string) GroupLobbyResult {
	text = strings.TrimSpace(text)
	if text == "" {
		return GroupLobbyResult{}
	}
	g.mu.Lock()
	l := g.getLobbyLocked(chatKey)
	if l == nil || l.Phase != "playing" {
		g.mu.Unlock()
		return GroupLobbyResult{}
	}
	p := lobbyPlayerLocked(l, playerID)
	if p == nil {
		g.mu.Unlock()
		return GroupLobbyResult{Text: "Kamu tidak ikut game grup ini."}
	}
	if name != "" && name != "Pemain" {
		p.Name = name
	}
	if p.Out {
		g.mu.Unlock()
		return GroupLobbyResult{Text: fmt.Sprintf("%s sudah gugur dari game ini.", p.Name)}
	}
	if IsSurrenderText(text) {
		p.Out = true
		p.Left = 0
		l.upd = g.now()
		if lobbyAllOutLocked(l) {
			detail := "Semua pemain gugur. Taruhan dikembalikan." + g.lobbyRevealLocked(chatKey, l)
			res := g.lobbyFinishNoWinnerLocked(chatKey, l, detail)
			g.mu.Unlock()
			return res
		}
		g.mu.Unlock()
		return GroupLobbyResult{
			Text:    fmt.Sprintf("🏳️ %s menyerah dan keluar dari game grup.", p.Name),
			OK:      true,
			Handled: true,
		}
	}
	custom := lobbyCustomGame(l.GameKey)
	g.mu.Unlock()

	if custom {
		return g.answerLobbyCustom(chatKey, playerID, text)
	}
	return g.answerLobbyShared(chatKey, playerID, text)
}

// lobbyRevealLocked membocorkan jawaban saat game grup selesai tanpa
// pemenang; pemanggil memegang g.mu.
func (g *GameManager) lobbyRevealLocked(chatKey string, l *groupLobby) string {
	if lobbyCustomGame(l.GameKey) {
		if l.AnswerText != "" {
			return " Jawaban yang benar: " + l.AnswerText + "."
		}
		return ""
	}
	switch s := g.states[lobbySharedKey(chatKey)].(type) {
	case *tebakAngkaState:
		return fmt.Sprintf(" Jawabannya %d.", s.target)
	case *kuismathState:
		return " Jawabannya " + s.answerText + "."
	case *kimiaState:
		return " Jawabannya " + s.answerText + "."
	case *tebakState:
		return fmt.Sprintf(" Jawabannya %s.", s.answer)
	case *katlaState:
		return fmt.Sprintf(" Jawabannya %s.", s.answer)
	case *hangmanState:
		return fmt.Sprintf(" Jawabannya %s.", s.word)
	case *familyState:
		return " Jawaban yang dicari: " + strings.Join(s.answers, ", ") + "."
	case *lontongState:
		return " Jawabannya: " + strings.Join(s.answers, ", ") + "."
	case *emojiState:
		return " Jawabannya: " + strings.Join(s.answers, ", ") + "."
	case *benderaState:
		return fmt.Sprintf(" Jawabannya %s.", s.name)
	case *bankGameState:
		if len(s.answers) > 0 {
			return " Jawabannya: " + s.answers[0] + "."
		}
	}
	return ""
}

func (g *GameManager) answerLobbyCustom(chatKey, playerID, text string) GroupLobbyResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil || l.Phase != "playing" {
		return GroupLobbyResult{}
	}
	p := lobbyPlayerLocked(l, playerID)
	if p == nil || p.Out {
		return GroupLobbyResult{}
	}
	correct := false
	if l.IsNumeric {
		value, valid := ParseMathAnswer(text)
		if !valid {
			switch l.GameKey {
			case "kuismath":
				return GroupLobbyResult{Text: "Jawaban harus berupa angka (bulat atau desimal)."}
			case "kuiskimia":
				return GroupLobbyResult{Text: "Jawaban harus berupa angka (bulat atau desimal)."}
			}
			return GroupLobbyResult{}
		}
		if l.GameKey == "kuiskimia" {
			correct = matchKimiaNumeric(value, l.Numeric)
		} else {
			correct = math.Abs(value-l.Numeric) <= 1e-6
		}
	} else {
		idx, valid := kuisOptionIndex(l.Options, text)
		if !valid {
			return GroupLobbyResult{Text: "Jawab dengan huruf A-D atau teks pilihan."}
		}
		correct = idx == l.AnswerIdx
	}
	l.upd = g.now()
	if correct {
		detail := fmt.Sprintf("🎉 %s menjawab benar! Jawaban: %s", p.Name, l.AnswerText)
		return g.lobbyFinishWinnerLocked(chatKey, l, p, detail)
	}
	p.Left--
	if p.Left <= 0 {
		p.Left = 0
		p.Out = true
	}
	if lobbyAllOutLocked(l) {
		detail := fmt.Sprintf("Kesempatan habis untuk semua. Jawaban yang benar: %s. Taruhan dikembalikan.", l.AnswerText)
		return g.lobbyFinishNoWinnerLocked(chatKey, l, detail)
	}
	return GroupLobbyResult{
		Text:    fmt.Sprintf("❌ %s salah. Sisa %d kesempatan.", p.Name, p.Left),
		OK:      true,
		Handled: true,
	}
}

func (g *GameManager) lobbyMetric(chatKey string) (int, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return lobbyMistakeMetric(g.getLocked(lobbySharedKey(chatKey)))
}

func (g *GameManager) answerLobbyShared(chatKey, playerID, text string) GroupLobbyResult {
	before, hasMetric := g.lobbyMetric(chatKey)
	reply, done, won := g.AnswerCommand(lobbySharedKey(chatKey), text)

	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.getLobbyLocked(chatKey)
	if l == nil {
		return GroupLobbyResult{Text: reply, Handled: true}
	}
	p := lobbyPlayerLocked(l, playerID)
	if p == nil {
		return GroupLobbyResult{Text: reply, Handled: true}
	}
	l.upd = g.now()
	if won {
		detail := fmt.Sprintf("🎉 %s benar! %s", p.Name, reply)
		return g.lobbyFinishWinnerLocked(chatKey, l, p, detail)
	}
	if done {
		// Batas internal seharusnya sudah dinaikkan; done di sini berarti
		// permainan bersama memang selesai tanpa pemenang baru.
		detail := reply + " Taruhan dikembalikan."
		return g.lobbyFinishNoWinnerLocked(chatKey, l, detail)
	}
	wrong := false
	if hasMetric {
		if after, ok := lobbyMistakeMetric(g.getLocked(lobbySharedKey(chatKey))); ok && after > before {
			wrong = true
		}
	} else if strings.HasPrefix(reply, "❌") {
		wrong = true
	}
	if wrong {
		p.Left--
		if p.Left <= 0 {
			p.Left = 0
			p.Out = true
			reply += fmt.Sprintf("\n%s gugur (kesempatan habis).", p.Name)
		} else {
			reply = fmt.Sprintf("%s\nSisa kesempatan %s: %d.", reply, p.Name, p.Left)
		}
		if lobbyAllOutLocked(l) {
			detail := reply + " Semua pemain gugur. Taruhan dikembalikan." + g.lobbyRevealLocked(chatKey, l)
			return g.lobbyFinishNoWinnerLocked(chatKey, l, detail)
		}
	}
	return GroupLobbyResult{Text: reply, Handled: true}
}

// --- Kompatibilitas API kuis grup lama, sekarang lewat lobi bersama. ---

func kuisGroupKey(chatKey string) string { return groupLobbyKey(chatKey) }

type GroupKuisResult = GroupLobbyResult

func (g *GameManager) CreateKuisGroup(chatKey, hostID, hostName string, diff Difficulty) GroupKuisResult {
	return g.CreateGroupLobby(chatKey, "kuis", hostID, hostName, diff, 0)
}

func (g *GameManager) KuisGroupPhase(chatKey string) (string, bool) {
	phase, _, ok := g.GroupLobbyPhase(chatKey)
	return phase, ok
}

func (g *GameManager) KuisGroupStatus(chatKey string) (string, bool) {
	return g.GroupLobbyStatus(chatKey)
}

func (g *GameManager) JoinKuisGroup(chatKey, playerID, name string) GroupKuisResult {
	return g.JoinGroupLobby(chatKey, playerID, name)
}

func (g *GameManager) LeaveKuisGroup(chatKey, playerID string) GroupKuisResult {
	return g.LeaveGroupLobby(chatKey, playerID)
}

func (g *GameManager) CancelKuisGroup(chatKey, playerID string) GroupKuisResult {
	return g.CancelGroupLobby(chatKey, playerID)
}

func (g *GameManager) StartKuisGroup(chatKey, playerID string) GroupKuisResult {
	return g.StartGroupLobby(chatKey, playerID)
}

func (g *GameManager) AnswerKuisGroup(chatKey, playerID, name, text string) GroupKuisResult {
	return g.AnswerGroupLobby(chatKey, playerID, name, text)
}

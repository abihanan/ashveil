package commands

import (
	"fmt"
	"strings"
	"time"
)

const maxBJTablePlayers = 6

type CoinCredit struct {
	ID     string
	Amount int64
}

// PlayerOutcome mencatat hasil satu pemain untuk statistik (win/loss/push).
type PlayerOutcome struct {
	ID     string
	Result string
}

type bjPlayer struct {
	ID        string
	Name      string
	Cards     []Card
	Bet       int64
	Done      bool
	Natural   bool
	Forfeited bool
}

type blackjackTable struct {
	HostID  string
	Bet     int64
	Players []*bjPlayer
	Dealer  []Card
	Deck    []Card
	Phase   string // waiting | playing
	Turn    int
	upd     time.Time
}

func (s *blackjackTable) updatedAt() time.Time { return s.upd }

type BlackjackTableResult struct {
	Text     string
	OK       bool
	Credits  []CoinCredit
	Outcomes []PlayerOutcome
	HouseWin int64
}

func bjTableKey(chatKey string) string { return "bjtable:" + chatKey }

func (g *GameManager) bjTableDrawLocked(t *blackjackTable) Card {
	c := t.Deck[len(t.Deck)-1]
	t.Deck = t.Deck[:len(t.Deck)-1]
	return c
}

func (g *GameManager) bjTableLobbyTextLocked(t *blackjackTable, prefix string) string {
	var sb strings.Builder
	if prefix != "" {
		sb.WriteString(prefix + "\n")
	}
	sb.WriteString(fmt.Sprintf("🃏 Meja blackjack — taruhan %d koin\nPemain (%d):\n", t.Bet, len(t.Players)))
	for i, p := range t.Players {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, p.Name))
	}
	sb.WriteString("Ketik .bj join untuk ikut, .bj start untuk mulai (host), .bj batal untuk batal.")
	return sb.String()
}

func bjDealerHiddenLine(t *blackjackTable) string {
	return fmt.Sprintf("Dealer: %s + ?\n", t.Dealer[0].String())
}

func bjDealerFullLine(t *blackjackTable) string {
	return fmt.Sprintf("Dealer: %s (%d)\n", formatCards(t.Dealer), HandValue(t.Dealer))
}

func bjPlayerLine(p *bjPlayer) string {
	return fmt.Sprintf("%s: %s (%d)", p.Name, formatCards(p.Cards), HandValue(p.Cards))
}

func (g *GameManager) CreateBlackjackTable(chatKey, hostID, hostName string, bet int64) BlackjackTableResult {
	if bet <= 0 {
		return BlackjackTableResult{Text: "Taruhan harus angka positif."}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	key := bjTableKey(chatKey)
	if g.getLocked(key) != nil {
		return BlackjackTableResult{Text: "Masih ada meja blackjack di grup ini. Ikut dengan .bj join atau tunggu selesai."}
	}
	if hostName == "" {
		hostName = "Pemain"
	}
	t := &blackjackTable{
		HostID:  hostID,
		Bet:     bet,
		Players: []*bjPlayer{{ID: hostID, Name: hostName, Bet: bet}},
		Phase:   "waiting",
		upd:     g.now(),
	}
	g.states[key] = t
	return BlackjackTableResult{Text: g.bjTableLobbyTextLocked(t, "🃏 Meja blackjack dibuka!"), OK: true}
}

// BlackjackTableBet mengembalikan taruhan meja yang sedang menunggu pemain.
func (g *GameManager) BlackjackTableBet(chatKey string) (int64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok || t.Phase != "waiting" {
		return 0, false
	}
	return t.Bet, true
}

func (g *GameManager) BlackjackTableStatus(chatKey string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return "", false
	}
	if t.Phase == "waiting" {
		return g.bjTableLobbyTextLocked(t, ""), true
	}
	var sb strings.Builder
	sb.WriteString("🃏 Blackjack berjalan!\n")
	sb.WriteString(bjDealerHiddenLine(t))
	for i, p := range t.Players {
		sb.WriteString(bjPlayerLine(p))
		if p.Done {
			sb.WriteString(" ✓")
		}
		if i == t.Turn {
			sb.WriteString(" ⬅️ giliran")
		}
		sb.WriteByte('\n')
	}
	return strings.TrimSpace(sb.String()), true
}

func (g *GameManager) JoinBlackjackTable(chatKey, playerID, name string) BlackjackTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return BlackjackTableResult{Text: "Belum ada meja blackjack. Buka dengan .bj <taruhan>."}
	}
	if t.Phase != "waiting" {
		return BlackjackTableResult{Text: "Game sedang berjalan, tunggu putaran ini selesai."}
	}
	for _, p := range t.Players {
		if p.ID == playerID {
			return BlackjackTableResult{Text: "Kamu sudah ikut di meja ini."}
		}
	}
	if len(t.Players) >= maxBJTablePlayers {
		return BlackjackTableResult{Text: fmt.Sprintf("Meja sudah penuh (maks. %d pemain).", maxBJTablePlayers)}
	}
	if name == "" {
		name = "Pemain"
	}
	t.Players = append(t.Players, &bjPlayer{ID: playerID, Name: name, Bet: t.Bet})
	t.upd = g.now()
	return BlackjackTableResult{Text: g.bjTableLobbyTextLocked(t, "✅ "+name+" ikut!"), OK: true}
}

func (g *GameManager) LeaveBlackjackTable(chatKey, playerID string) BlackjackTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return BlackjackTableResult{Text: "Belum ada meja blackjack."}
	}
	if t.Phase != "waiting" {
		return BlackjackTableResult{Text: "Game sedang berjalan. Ketik .bj batal saat giliranmu untuk menyerah."}
	}
	if playerID == t.HostID {
		return g.bjCancelWaitingLocked(chatKey, t)
	}
	for i, p := range t.Players {
		if p.ID == playerID {
			t.Players = append(t.Players[:i], t.Players[i+1:]...)
			t.upd = g.now()
			return BlackjackTableResult{
				Text:    fmt.Sprintf("Kamu keluar dari meja. Taruhan %d koin dikembalikan.\n%s", p.Bet, g.bjTableLobbyTextLocked(t, "")),
				OK:      true,
				Credits: []CoinCredit{{ID: playerID, Amount: p.Bet}},
			}
		}
	}
	return BlackjackTableResult{Text: "Kamu tidak ikut di meja ini."}
}

func (g *GameManager) bjCancelWaitingLocked(chatKey string, t *blackjackTable) BlackjackTableResult {
	var credits []CoinCredit
	var total int64
	for _, p := range t.Players {
		credits = append(credits, CoinCredit{ID: p.ID, Amount: p.Bet})
		total += p.Bet
	}
	delete(g.states, bjTableKey(chatKey))
	return BlackjackTableResult{
		Text:    fmt.Sprintf("Meja blackjack dibatalkan. %d taruhan dikembalikan.", total),
		OK:      true,
		Credits: credits,
	}
}

func (g *GameManager) StartBlackjackTable(chatKey, playerID string) BlackjackTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return BlackjackTableResult{Text: "Belum ada meja blackjack. Buka dengan .bj <taruhan>."}
	}
	if t.Phase != "waiting" {
		return BlackjackTableResult{Text: "Game sudah berjalan."}
	}
	if playerID != t.HostID {
		return BlackjackTableResult{Text: "Hanya pembuka meja yang bisa .bj start."}
	}
	if len(t.Players) == 0 {
		return BlackjackTableResult{Text: "Belum ada pemain."}
	}
	deck := newDeck()
	g.rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	t.Deck = deck
	t.Dealer = nil
	for _, p := range t.Players {
		p.Cards = nil
		p.Done = false
		p.Natural = false
		p.Forfeited = false
	}
	for round := 0; round < 2; round++ {
		for _, p := range t.Players {
			p.Cards = append(p.Cards, g.bjTableDrawLocked(t))
		}
		t.Dealer = append(t.Dealer, g.bjTableDrawLocked(t))
	}
	for _, p := range t.Players {
		if isBlackjack(p.Cards) {
			p.Natural = true
			p.Done = true
		}
	}
	t.Phase = "playing"
	t.upd = g.now()

	if isBlackjack(t.Dealer) {
		var sb strings.Builder
		sb.WriteString("😢 Dealer blackjack!\n")
		sb.WriteString(bjDealerFullLine(t))
		var credits []CoinCredit
		var outcomes []PlayerOutcome
		for _, p := range t.Players {
			sb.WriteString(bjPlayerLine(p))
			if p.Natural {
				sb.WriteString(" — 🤝 Push, taruhan dikembalikan.\n")
				credits = append(credits, CoinCredit{ID: p.ID, Amount: p.Bet})
				outcomes = append(outcomes, PlayerOutcome{ID: p.ID, Result: "push"})
			} else {
				sb.WriteString(fmt.Sprintf(" — kalah %d koin.\n", p.Bet))
				outcomes = append(outcomes, PlayerOutcome{ID: p.ID, Result: "loss"})
			}
		}
		delete(g.states, bjTableKey(chatKey))
		return BlackjackTableResult{Text: strings.TrimSpace(sb.String()), OK: true, Credits: credits, Outcomes: outcomes}
	}

	active := -1
	for i, p := range t.Players {
		if !p.Done {
			active = i
			break
		}
	}
	if active == -1 {
		return g.bjTableSettleLocked(chatKey, t)
	}
	t.Turn = active
	var sb strings.Builder
	sb.WriteString("🃏 Blackjack dimulai!\n")
	sb.WriteString(bjDealerHiddenLine(t))
	for _, p := range t.Players {
		sb.WriteString(bjPlayerLine(p))
		if p.Natural {
			sb.WriteString(" — 🃏 Blackjack!\n")
		} else {
			sb.WriteByte('\n')
		}
	}
	sb.WriteString(fmt.Sprintf("Giliran %s: .bj hit / .bj stand / .bj batal", t.Players[active].Name))
	return BlackjackTableResult{Text: strings.TrimSpace(sb.String()), OK: true}
}

func (g *GameManager) BlackjackTableHit(chatKey, playerID string) BlackjackTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return BlackjackTableResult{Text: "Belum ada meja blackjack. Buka dengan .bj <taruhan>."}
	}
	if t.Phase != "playing" {
		return BlackjackTableResult{Text: "Game belum dimulai. Host ketik .bj start."}
	}
	p := t.Players[t.Turn]
	if p.ID != playerID {
		return BlackjackTableResult{Text: fmt.Sprintf("Bukan giliranmu. Giliran %s.", p.Name)}
	}
	p.Cards = append(p.Cards, g.bjTableDrawLocked(t))
	pv := HandValue(p.Cards)
	t.upd = g.now()
	if pv > 21 {
		p.Done = true
		return g.bjTableAdvanceLocked(chatKey, t, fmt.Sprintf("💥 %s bust! (%s = %d)", p.Name, formatCards(p.Cards), pv))
	}
	if pv == 21 {
		p.Done = true
		return g.bjTableAdvanceLocked(chatKey, t, fmt.Sprintf("🎯 %s dapat 21! (%s)", p.Name, formatCards(p.Cards)))
	}
	text := fmt.Sprintf("🃏 %s hit: %s (%d)\n%sGiliran %s: .bj hit / .bj stand / .bj batal",
		p.Name, formatCards(p.Cards), pv, bjDealerHiddenLine(t), p.Name)
	return BlackjackTableResult{Text: text, OK: true}
}

func (g *GameManager) BlackjackTableStand(chatKey, playerID string) BlackjackTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return BlackjackTableResult{Text: "Belum ada meja blackjack. Buka dengan .bj <taruhan>."}
	}
	if t.Phase != "playing" {
		return BlackjackTableResult{Text: "Game belum dimulai. Host ketik .bj start."}
	}
	p := t.Players[t.Turn]
	if p.ID != playerID {
		return BlackjackTableResult{Text: fmt.Sprintf("Bukan giliranmu. Giliran %s.", p.Name)}
	}
	p.Done = true
	t.upd = g.now()
	return g.bjTableAdvanceLocked(chatKey, t, fmt.Sprintf("✋ %s stand (%s = %d)", p.Name, formatCards(p.Cards), HandValue(p.Cards)))
}

func (g *GameManager) BlackjackTableCancel(chatKey, playerID string) BlackjackTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(bjTableKey(chatKey)).(*blackjackTable)
	if !ok {
		return BlackjackTableResult{Text: "Belum ada meja blackjack. Buka dengan .bj <taruhan>."}
	}
	if t.Phase == "waiting" {
		if playerID != t.HostID {
			return BlackjackTableResult{Text: "Hanya pembuka meja yang bisa membatalkan meja."}
		}
		return g.bjCancelWaitingLocked(chatKey, t)
	}
	p := t.Players[t.Turn]
	if p.ID != playerID {
		return BlackjackTableResult{Text: fmt.Sprintf("Bukan giliranmu. Giliran %s.", p.Name)}
	}
	p.Done = true
	p.Forfeited = true
	t.upd = g.now()
	return g.bjTableAdvanceLocked(chatKey, t, fmt.Sprintf("🏳️ %s menyerah, taruhan %d koin hangus.", p.Name, p.Bet))
}

func (g *GameManager) bjTableAdvanceLocked(chatKey string, t *blackjackTable, note string) BlackjackTableResult {
	next := -1
	for i := t.Turn + 1; i < len(t.Players); i++ {
		if !t.Players[i].Done {
			next = i
			break
		}
	}
	if next == -1 {
		for i := 0; i < len(t.Players); i++ {
			if !t.Players[i].Done {
				next = i
				break
			}
		}
	}
	if next == -1 {
		settle := g.bjTableSettleLocked(chatKey, t)
		if note != "" {
			settle.Text = note + "\n" + settle.Text
		}
		return settle
	}
	t.Turn = next
	var sb strings.Builder
	sb.WriteString(note + "\n")
	sb.WriteString(bjDealerHiddenLine(t))
	for i, p := range t.Players {
		sb.WriteString(bjPlayerLine(p))
		if p.Done {
			sb.WriteString(" ✓")
		}
		if i == next {
			sb.WriteString(" ⬅️")
		}
		sb.WriteByte('\n')
	}
	sb.WriteString(fmt.Sprintf("Giliran %s: .bj hit / .bj stand / .bj batal", t.Players[next].Name))
	return BlackjackTableResult{Text: strings.TrimSpace(sb.String()), OK: true}
}

func (g *GameManager) bjTableSettleLocked(chatKey string, t *blackjackTable) BlackjackTableResult {
	for HandValue(t.Dealer) < 17 {
		t.Dealer = append(t.Dealer, g.bjTableDrawLocked(t))
	}
	dv := HandValue(t.Dealer)
	var sb strings.Builder
	sb.WriteString("🃏 Hasil blackjack!\n")
	sb.WriteString(bjDealerFullLine(t))
	var credits []CoinCredit
	var outcomes []PlayerOutcome
	var houseWin int64
	for _, p := range t.Players {
		pv := HandValue(p.Cards)
		var payout int64
		var res, outcome string
		switch {
		case p.Forfeited:
			res = fmt.Sprintf("🏳️ Menyerah, kalah %d", p.Bet)
			outcome = "loss"
		case p.Natural:
			payout = p.Bet * 5 / 2
			res = fmt.Sprintf("🃏 Blackjack! menang +%d", payout-p.Bet)
			outcome = "win"
		case pv > 21:
			res = fmt.Sprintf("💥 Bust! kalah %d", p.Bet)
			outcome = "loss"
		case dv > 21:
			payout = p.Bet * 2
			res = fmt.Sprintf("🎉 Dealer bust! menang +%d", p.Bet)
			outcome = "win"
		case pv > dv:
			payout = p.Bet * 2
			res = fmt.Sprintf("🎉 Menang +%d", p.Bet)
			outcome = "win"
		case pv < dv:
			res = fmt.Sprintf("😢 Kalah %d", p.Bet)
			outcome = "loss"
		default:
			payout = p.Bet
			res = "🤝 Push, taruhan dikembalikan"
			outcome = "push"
		}
		sb.WriteString(bjPlayerLine(p) + " — " + res + "\n")
		if payout > 0 {
			credits = append(credits, CoinCredit{ID: p.ID, Amount: payout})
		}
		if outcome == "loss" {
			houseWin += p.Bet
		}
		outcomes = append(outcomes, PlayerOutcome{ID: p.ID, Result: outcome})
	}
	delete(g.states, bjTableKey(chatKey))
	return BlackjackTableResult{Text: strings.TrimSpace(sb.String()), OK: true, Credits: credits, Outcomes: outcomes, HouseWin: houseWin}
}

// --- PvP taruhan antar pemain ---

type pvpChallenge struct {
	ChallengerID   string
	ChallengerName string
	TargetID       string
	TargetName     string
	Game           string
	Bet            int64
	Choice         string
	upd            time.Time
}

func (s *pvpChallenge) updatedAt() time.Time { return s.upd }

type PvpResult struct {
	Text     string
	OK       bool
	Credits  []CoinCredit
	Outcomes []PlayerOutcome
}

func pvpKey(chatKey string) string { return "pvp:" + chatKey }

func NormalizePvpGame(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "suit", "suitpvp":
		return "suit", true
	case "koin", "coin", "coinflip", "flip":
		return "koin", true
	case "dadu", "dice":
		return "dadu", true
	}
	return "", false
}

func pvpAcceptHint(game string) string {
	if game == "suit" {
		return " <batu|gunting|kertas>"
	}
	return ""
}

func (g *GameManager) PvpActive(chatKey string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.getLocked(pvpKey(chatKey)) != nil
}

func (g *GameManager) PvpChallengeInfo(chatKey string) (bet int64, targetID, game string, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ch, ok := g.getLocked(pvpKey(chatKey)).(*pvpChallenge)
	if !ok {
		return 0, "", "", false
	}
	return ch.Bet, ch.TargetID, ch.Game, true
}

func (g *GameManager) CreatePvpChallenge(chatKey, challengerID, challengerName, targetID, targetName, game string, bet int64, choice string) PvpResult {
	if bet <= 0 {
		return PvpResult{Text: "Taruhan harus angka positif."}
	}
	if challengerID == targetID {
		return PvpResult{Text: "Tidak bisa menantang diri sendiri."}
	}
	game, ok := NormalizePvpGame(game)
	if !ok {
		return PvpResult{Text: "Game PvP tidak dikenal. Pilih: suit, koin, atau dadu."}
	}
	switch game {
	case "suit":
		c, ok := NormalizeSuit(choice)
		if !ok {
			return PvpResult{Text: "Pakai: .tanding suit <taruhan> <batu|gunting|kertas> (tag/reply lawan)."}
		}
		choice = c
	case "koin":
		c, ok := NormalizeCoinChoice(choice)
		if !ok {
			return PvpResult{Text: "Pakai: .tanding koin <taruhan> <angka|gambar> (tag/reply lawan)."}
		}
		choice = c
	case "dadu":
		choice = ""
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	if g.getLocked(pvpKey(chatKey)) != nil {
		return PvpResult{Text: "Masih ada tantangan PvP yang belum selesai di chat ini."}
	}
	if challengerName == "" {
		challengerName = "Pemain"
	}
	if targetName == "" {
		targetName = "Lawan"
	}
	ch := &pvpChallenge{
		ChallengerID:   challengerID,
		ChallengerName: challengerName,
		TargetID:       targetID,
		TargetName:     targetName,
		Game:           game,
		Bet:            bet,
		Choice:         choice,
		upd:            g.now(),
	}
	g.states[pvpKey(chatKey)] = ch
	var desc string
	switch game {
	case "suit":
		desc = "suit, pilihanmu " + choice
	case "koin":
		desc = "lempar koin, pilihanmu " + choice
	default:
		desc = "adu dadu"
	}
	text := fmt.Sprintf("⚔️ %s menantang %s: %s, taruhan %d koin!\n%s ketik .tanding terima%s untuk menerima atau .tanding tolak untuk menolak.",
		challengerName, targetName, desc, bet, targetName, pvpAcceptHint(game))
	return PvpResult{Text: text, OK: true}
}

func (g *GameManager) AcceptPvpChallenge(chatKey, playerID, playerName, choice string) PvpResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	ch, ok := g.getLocked(pvpKey(chatKey)).(*pvpChallenge)
	if !ok {
		return PvpResult{Text: "Tidak ada tantangan PvP di chat ini."}
	}
	if playerID != ch.TargetID {
		return PvpResult{Text: "Tantangan ini bukan untukmu."}
	}
	if playerName == "" {
		playerName = "Lawan"
	}
	var credits []CoinCredit
	var outcomes []PlayerOutcome
	pushBoth := func() {
		outcomes = append(outcomes,
			PlayerOutcome{ID: ch.ChallengerID, Result: "push"},
			PlayerOutcome{ID: playerID, Result: "push"})
	}
	challengerWins := func() {
		outcomes = append(outcomes,
			PlayerOutcome{ID: ch.ChallengerID, Result: "win"},
			PlayerOutcome{ID: playerID, Result: "loss"})
	}
	targetWins := func() {
		outcomes = append(outcomes,
			PlayerOutcome{ID: ch.ChallengerID, Result: "loss"},
			PlayerOutcome{ID: playerID, Result: "win"})
	}
	var text string
	switch ch.Game {
	case "suit":
		opp, ok := NormalizeSuit(choice)
		if !ok {
			return PvpResult{Text: "Pakai: .tanding terima <batu|gunting|kertas>"}
		}
		switch SuitResult(ch.Choice, opp) {
		case "seri":
			credits = append(credits, CoinCredit{ID: ch.ChallengerID, Amount: ch.Bet}, CoinCredit{ID: playerID, Amount: ch.Bet})
			pushBoth()
			text = fmt.Sprintf("🤝 Seri! %s: %s vs %s: %s. Taruhan dikembalikan.", ch.ChallengerName, ch.Choice, playerName, opp)
		case "menang":
			credits = append(credits, CoinCredit{ID: ch.ChallengerID, Amount: ch.Bet * 2})
			challengerWins()
			text = fmt.Sprintf("⚔️ %s (%s) mengalahkan %s (%s)! %s menang +%d koin.", ch.ChallengerName, ch.Choice, playerName, opp, ch.ChallengerName, ch.Bet)
		default:
			credits = append(credits, CoinCredit{ID: playerID, Amount: ch.Bet * 2})
			targetWins()
			text = fmt.Sprintf("⚔️ %s (%s) mengalahkan %s (%s)! %s menang +%d koin.", playerName, opp, ch.ChallengerName, ch.Choice, playerName, ch.Bet)
		}
	case "koin":
		result := coinSides[g.rng.Intn(len(coinSides))]
		if result == ch.Choice {
			credits = append(credits, CoinCredit{ID: ch.ChallengerID, Amount: ch.Bet * 2})
			challengerWins()
			text = fmt.Sprintf("🪙 Koin: %s. %s menang +%d koin!", result, ch.ChallengerName, ch.Bet)
		} else {
			credits = append(credits, CoinCredit{ID: playerID, Amount: ch.Bet * 2})
			targetWins()
			text = fmt.Sprintf("🪙 Koin: %s. %s menang +%d koin!", result, playerName, ch.Bet)
		}
	case "dadu":
		rc := g.rng.Intn(6) + 1
		ro := g.rng.Intn(6) + 1
		switch {
		case rc == ro:
			credits = append(credits, CoinCredit{ID: ch.ChallengerID, Amount: ch.Bet}, CoinCredit{ID: playerID, Amount: ch.Bet})
			pushBoth()
			text = fmt.Sprintf("🎲 Dadu: %s %d vs %s %d — seri! Taruhan dikembalikan.", ch.ChallengerName, rc, playerName, ro)
		case rc > ro:
			credits = append(credits, CoinCredit{ID: ch.ChallengerID, Amount: ch.Bet * 2})
			challengerWins()
			text = fmt.Sprintf("🎲 Dadu: %s %d vs %s %d. %s menang +%d koin!", ch.ChallengerName, rc, playerName, ro, ch.ChallengerName, ch.Bet)
		default:
			credits = append(credits, CoinCredit{ID: playerID, Amount: ch.Bet * 2})
			targetWins()
			text = fmt.Sprintf("🎲 Dadu: %s %d vs %s %d. %s menang +%d koin!", ch.ChallengerName, rc, playerName, ro, playerName, ch.Bet)
		}
	default:
		delete(g.states, pvpKey(chatKey))
		return PvpResult{Text: "Game PvP tidak dikenal."}
	}
	delete(g.states, pvpKey(chatKey))
	return PvpResult{Text: text, OK: true, Credits: credits, Outcomes: outcomes}
}

func (g *GameManager) RejectPvpChallenge(chatKey, playerID string) PvpResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	ch, ok := g.getLocked(pvpKey(chatKey)).(*pvpChallenge)
	if !ok {
		return PvpResult{Text: "Tidak ada tantangan PvP di chat ini."}
	}
	if playerID != ch.TargetID && playerID != ch.ChallengerID {
		return PvpResult{Text: "Tantangan ini bukan untukmu."}
	}
	delete(g.states, pvpKey(chatKey))
	who := ch.TargetName
	if playerID == ch.ChallengerID {
		who = ch.ChallengerName
	}
	return PvpResult{
		Text:    fmt.Sprintf("❌ Tantangan dibatalkan oleh %s. Taruhan %d koin dikembalikan ke %s.", who, ch.Bet, ch.ChallengerName),
		OK:      true,
		Credits: []CoinCredit{{ID: ch.ChallengerID, Amount: ch.Bet}},
	}
}

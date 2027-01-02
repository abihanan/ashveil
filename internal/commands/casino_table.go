package commands

import (
	"fmt"
	"strings"
	"time"
)

const maxCasinoTablePlayers = 6

type CasinoChoice struct {
	Roulette RouletteBet
	Guess    int
	Coin     string
}

type casinoPlayer struct {
	ID     string
	Name   string
	Bet    int64
	Choice CasinoChoice
}

type casinoTable struct {
	Kind    string
	HostID  string
	Players []*casinoPlayer
	Phase   string // waiting; start langsung menyelesaikan ronde
	upd     time.Time
}

func (s *casinoTable) updatedAt() time.Time { return s.upd }

type CasinoTableResult struct {
	Text     string
	OK       bool
	Refunds  []CoinCredit
	Payouts  []CoinCredit
	Outcomes []PlayerOutcome
}

func casinoTableKey(chatKey string) string { return "casinatable:" + chatKey }

func casinoTableName(kind string) string {
	switch kind {
	case "slot":
		return "Slot"
	case "roulette":
		return "Roulette"
	case "dadu":
		return "Dadu"
	case "koin":
		return "Koin"
	}
	return kind
}

func casinoChoiceText(kind string, c CasinoChoice) string {
	switch kind {
	case "roulette":
		if c.Roulette.Kind == "angka" {
			return fmt.Sprintf("angka %d", c.Roulette.Number)
		}
		return c.Roulette.Kind
	case "dadu":
		return fmt.Sprintf("tebakan %d", c.Guess)
	case "koin":
		return c.Coin
	}
	return "-"
}

func (g *GameManager) casinoLobbyTextLocked(t *casinoTable, prefix string) string {
	var sb strings.Builder
	if prefix != "" {
		sb.WriteString(prefix + "\n")
	}
	sb.WriteString(fmt.Sprintf("🎲 Meja %s grup\nPemain (%d):\n", casinoTableName(t.Kind), len(t.Players)))
	for i, p := range t.Players {
		sb.WriteString(fmt.Sprintf("%d. %s — taruhan %d koin (%s)\n", i+1, p.Name, p.Bet, casinoChoiceText(t.Kind, p.Choice)))
	}
	sb.WriteString(fmt.Sprintf("Ketik .%s join <taruhan> [pilihan] untuk ikut, .%s start untuk mulai (host), .%s batal untuk batal.", t.Kind, t.Kind, t.Kind))
	return sb.String()
}

func casinoRefundsLocked(t *casinoTable) []CoinCredit {
	var out []CoinCredit
	for _, p := range t.Players {
		out = append(out, CoinCredit{ID: p.ID, Amount: p.Bet})
	}
	return out
}

func validCasinoKind(kind string) bool {
	switch kind {
	case "slot", "roulette", "dadu", "koin":
		return true
	}
	return false
}

func (g *GameManager) CreateCasinoTable(chatKey, kind, hostID, hostName string, bet int64, choice CasinoChoice) CasinoTableResult {
	if !validCasinoKind(kind) || bet <= 0 {
		return CasinoTableResult{Text: "Taruhan harus angka positif."}
	}
	if hostName == "" {
		hostName = "Pemain"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	if g.getLocked(casinoTableKey(chatKey)) != nil {
		return CasinoTableResult{Text: "Masih ada meja judi di grup ini. Ikut dengan join atau tunggu host membatalkan."}
	}
	t := &casinoTable{
		Kind:    kind,
		HostID:  hostID,
		Players: []*casinoPlayer{{ID: hostID, Name: hostName, Bet: bet, Choice: choice}},
		Phase:   "waiting",
		upd:     g.now(),
	}
	g.states[casinoTableKey(chatKey)] = t
	return CasinoTableResult{Text: g.casinoLobbyTextLocked(t, "🎲 Meja "+casinoTableName(kind)+" dibuka!"), OK: true}
}

func (g *GameManager) CasinoTableStatus(chatKey string) (string, string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(casinoTableKey(chatKey)).(*casinoTable)
	if !ok {
		return "", "", false
	}
	return t.Kind, g.casinoLobbyTextLocked(t, ""), true
}

func (g *GameManager) JoinCasinoTable(chatKey, playerID, name string, bet int64, choice CasinoChoice) CasinoTableResult {
	if bet <= 0 {
		return CasinoTableResult{Text: "Taruhan harus angka positif."}
	}
	if name == "" {
		name = "Pemain"
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	t, ok := g.getLocked(casinoTableKey(chatKey)).(*casinoTable)
	if !ok {
		return CasinoTableResult{Text: "Belum ada meja judi. Buka dengan perintah gamenya."}
	}
	for _, p := range t.Players {
		if p.ID == playerID {
			return CasinoTableResult{Text: "Kamu sudah ikut di meja ini."}
		}
	}
	if len(t.Players) >= maxCasinoTablePlayers {
		return CasinoTableResult{Text: fmt.Sprintf("Meja sudah penuh (maks. %d pemain).", maxCasinoTablePlayers)}
	}
	t.Players = append(t.Players, &casinoPlayer{ID: playerID, Name: name, Bet: bet, Choice: choice})
	t.upd = g.now()
	return CasinoTableResult{Text: g.casinoLobbyTextLocked(t, "✅ "+name+" ikut!"), OK: true}
}

func (g *GameManager) LeaveCasinoTable(chatKey, playerID string) CasinoTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := casinoTableKey(chatKey)
	t, ok := g.getLocked(key).(*casinoTable)
	if !ok {
		return CasinoTableResult{Text: "Belum ada meja judi."}
	}
	if playerID == t.HostID {
		res := CasinoTableResult{Text: "Meja dibatalkan oleh host. Taruhan dikembalikan.", OK: true, Refunds: casinoRefundsLocked(t)}
		delete(g.states, key)
		return res
	}
	for i, p := range t.Players {
		if p.ID == playerID {
			t.Players = append(t.Players[:i], t.Players[i+1:]...)
			t.upd = g.now()
			return CasinoTableResult{
				Text:    fmt.Sprintf("Kamu keluar dari meja. Taruhan %d koin dikembalikan.\n%s", p.Bet, g.casinoLobbyTextLocked(t, "")),
				OK:      true,
				Refunds: []CoinCredit{{ID: p.ID, Amount: p.Bet}},
			}
		}
	}
	return CasinoTableResult{Text: "Kamu tidak ikut di meja ini."}
}

func (g *GameManager) CancelCasinoTable(chatKey, playerID string) CasinoTableResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := casinoTableKey(chatKey)
	t, ok := g.getLocked(key).(*casinoTable)
	if !ok {
		return CasinoTableResult{Text: "Tidak ada meja judi yang aktif."}
	}
	if playerID != t.HostID {
		return CasinoTableResult{Text: "Hanya pembuka meja yang bisa membatalkan."}
	}
	res := CasinoTableResult{Text: "Meja judi dibatalkan. Taruhan dikembalikan.", OK: true, Refunds: casinoRefundsLocked(t)}
	delete(g.states, key)
	return res
}

func (g *GameManager) StartCasinoTable(chatKey, playerID string) CasinoTableResult {
	g.mu.Lock()
	t, ok := g.getLocked(casinoTableKey(chatKey)).(*casinoTable)
	if !ok {
		g.mu.Unlock()
		return CasinoTableResult{Text: "Belum ada meja judi. Buka dengan perintah gamenya."}
	}
	if playerID != t.HostID {
		g.mu.Unlock()
		return CasinoTableResult{Text: "Hanya pembuka meja yang bisa memulai."}
	}
	if len(t.Players) < 2 {
		g.mu.Unlock()
		return CasinoTableResult{Text: "Butuh minimal 2 pemain untuk mulai. Ajak member lain dengan join."}
	}
	kind := t.Kind
	players := append([]*casinoPlayer(nil), t.Players...)
	g.mu.Unlock()

	// Hasil bersama diundi sekali (slot per pemain) tanpa memegang kunci.
	var spin int
	var coinResult string
	if kind == "roulette" {
		spin = g.SpinRoulette()
	} else if kind == "dadu" {
		spin = g.RollDice()
	} else if kind == "koin" {
		coinResult = g.FlipCoin()
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if g.getLocked(casinoTableKey(chatKey)) == nil {
		return CasinoTableResult{Text: "Meja sudah tidak ada."}
	}
	var sb strings.Builder
	switch kind {
	case "roulette":
		sb.WriteString(fmt.Sprintf("🎡 Roulette: %d (%s)\n", spin, RouletteColor(spin)))
	case "dadu":
		sb.WriteString(fmt.Sprintf("🎲 Dadu: %d\n", spin))
	case "koin":
		sb.WriteString(fmt.Sprintf("🪙 Koin: %s\n", coinResult))
	default:
		sb.WriteString("🎰 Slot per pemain:\n")
	}
	var payouts []CoinCredit
	var outcomes []PlayerOutcome
	for _, p := range players {
		var payout int64
		var detail string
		switch kind {
		case "slot":
			res := g.spinSlotLocked()
			payout = p.Bet * res.Multiplier
			detail = fmt.Sprintf("%s: 🎰 %s | %s | %s", p.Name, res.Reels[0], res.Reels[1], res.Reels[2])
		case "roulette":
			payout = p.Bet * RouletteMultiplier(p.Choice.Roulette, spin)
			detail = fmt.Sprintf("%s (%s)", p.Name, casinoChoiceText(kind, p.Choice))
		case "dadu":
			payout = p.Bet * DiceMultiplier(spin, p.Choice.Guess)
			detail = fmt.Sprintf("%s (%s)", p.Name, casinoChoiceText(kind, p.Choice))
		case "koin":
			payout = p.Bet * CoinMultiplier(coinResult, p.Choice.Coin)
			detail = fmt.Sprintf("%s (%s)", p.Name, casinoChoiceText(kind, p.Choice))
		}
		if payout > 0 {
			detail += fmt.Sprintf(" — 🎉 menang +%d koin!", payout-p.Bet)
			payouts = append(payouts, CoinCredit{ID: p.ID, Amount: payout})
			outcomes = append(outcomes, PlayerOutcome{ID: p.ID, Result: "win"})
		} else {
			detail += fmt.Sprintf(" — 😢 kalah, taruhan %d koin hangus.", p.Bet)
			outcomes = append(outcomes, PlayerOutcome{ID: p.ID, Result: "loss"})
		}
		sb.WriteString(detail + "\n")
	}
	delete(g.states, casinoTableKey(chatKey))
	return CasinoTableResult{Text: strings.TrimSpace(sb.String()), OK: true, Payouts: payouts, Outcomes: outcomes}
}

// spinSlotLocked memutar slot memakai rng GameManager; pemanggil memegang g.mu.
func (g *GameManager) spinSlotLocked() SlotResult {
	total := 0
	for _, s := range slotSymbols {
		total += s.weight
	}
	var res SlotResult
	for i := range res.Reels {
		n := g.rng.Intn(total)
		for _, s := range slotSymbols {
			if n < s.weight {
				res.Reels[i] = s.emoji
				break
			}
			n -= s.weight
		}
	}
	res.Multiplier = slotMultiplier(res.Reels)
	return res
}

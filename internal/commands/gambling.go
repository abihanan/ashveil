package commands

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrGameActive = errors.New("masih ada game berjalan")
	ErrInvalidBet = errors.New("taruhan tidak valid")
)

// ParseBetAmount membaca taruhan positif dari teks.
func ParseBetAmount(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

type SlotResult struct {
	Reels      [3]string
	Multiplier int64
}

var slotSymbols = []struct {
	emoji  string
	weight int
}{
	{"7️⃣", 1},
	{"💎", 2},
	{"🔔", 3},
	{"🍉", 4},
	{"🍋", 5},
	{"🍒", 6},
}

func (g *GameManager) SpinSlot() SlotResult {
	g.mu.Lock()
	defer g.mu.Unlock()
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

func slotMultiplier(reels [3]string) int64 {
	same := reels[0] == reels[1] && reels[1] == reels[2]
	sevens := 0
	for _, r := range reels {
		if r == "7️⃣" {
			sevens++
		}
	}
	switch {
	case same && reels[0] == "7️⃣":
		return 10
	case same && reels[0] == "💎":
		return 5
	case same:
		return 3
	case sevens == 2:
		return 2
	}
	return 0
}

var rouletteRed = map[int]bool{
	1: true, 3: true, 5: true, 7: true, 9: true, 12: true, 14: true, 16: true, 18: true,
	19: true, 21: true, 23: true, 25: true, 27: true, 30: true, 32: true, 34: true, 36: true,
}

func RouletteColor(n int) string {
	if n == 0 {
		return "hijau"
	}
	if rouletteRed[n] {
		return "merah"
	}
	return "hitam"
}

type RouletteBet struct {
	Kind   string // merah, hitam, hijau, angka
	Number int
}

// ParseRouletteChoice membaca pilihan taruhan: merah/hitam/hijau atau angka 0-36.
func ParseRouletteChoice(s string) (RouletteBet, bool) {
	f := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	if len(f) == 0 {
		return RouletteBet{}, false
	}
	switch f[0] {
	case "merah", "m":
		if len(f) == 1 {
			return RouletteBet{Kind: "merah"}, true
		}
	case "hitam", "h":
		if len(f) == 1 {
			return RouletteBet{Kind: "hitam"}, true
		}
	case "hijau", "g":
		if len(f) == 1 {
			return RouletteBet{Kind: "hijau"}, true
		}
	case "angka", "n", "nomor":
		if len(f) == 2 {
			n, err := strconv.Atoi(f[1])
			if err == nil && n >= 0 && n <= 36 {
				return RouletteBet{Kind: "angka", Number: n}, true
			}
		}
	default:
		if len(f) == 1 {
			n, err := strconv.Atoi(f[0])
			if err == nil && n >= 0 && n <= 36 {
				return RouletteBet{Kind: "angka", Number: n}, true
			}
		}
	}
	return RouletteBet{}, false
}

func RouletteMultiplier(bet RouletteBet, spin int) int64 {
	switch bet.Kind {
	case "merah", "hitam":
		if RouletteColor(spin) == bet.Kind {
			return 2
		}
	case "hijau":
		if spin == 0 {
			return 36
		}
	case "angka":
		if spin == bet.Number {
			return 36
		}
	}
	return 0
}

func (g *GameManager) SpinRoulette() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.rng.Intn(37)
}

func (g *GameManager) RollDice() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.rng.Intn(6) + 1
}

func DiceMultiplier(roll, guess int) int64 {
	if roll == guess {
		return 5
	}
	return 0
}

var coinSides = []string{"angka", "gambar"}

func (g *GameManager) FlipCoin() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return coinSides[g.rng.Intn(len(coinSides))]
}

func NormalizeCoinChoice(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "angka", "a":
		return "angka", true
	case "gambar", "g":
		return "gambar", true
	}
	return "", false
}

func CoinMultiplier(result, guess string) int64 {
	if result == guess {
		return 2
	}
	return 0
}

type Card struct {
	Rank int // 1=A, 11=J, 12=Q, 13=K
	Suit int // 0=♠, 1=♥, 2=♦, 3=♣
}

func (c Card) String() string {
	ranks := [...]string{"", "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}
	suits := [...]string{"♠", "♥", "♦", "♣"}
	return ranks[c.Rank] + suits[c.Suit]
}

func newDeck() []Card {
	deck := make([]Card, 0, 52)
	for suit := 0; suit < 4; suit++ {
		for rank := 1; rank <= 13; rank++ {
			deck = append(deck, Card{Rank: rank, Suit: suit})
		}
	}
	return deck
}

func cardValue(c Card) int {
	switch {
	case c.Rank == 1:
		return 11
	case c.Rank >= 10:
		return 10
	default:
		return c.Rank
	}
}

// HandValue menghitung total kartu; ace dihitung 11 kalau tidak membuat bust.
func HandValue(cards []Card) int {
	total, aces := 0, 0
	for _, c := range cards {
		total += cardValue(c)
		if c.Rank == 1 {
			aces++
		}
	}
	for aces > 0 && total > 21 {
		total -= 10
		aces--
	}
	return total
}

func isBlackjack(cards []Card) bool {
	return len(cards) == 2 && HandValue(cards) == 21
}

func formatCards(cards []Card) string {
	parts := make([]string, len(cards))
	for i, c := range cards {
		parts[i] = c.String()
	}
	return strings.Join(parts, " ")
}

type blackjackState struct {
	deck   []Card
	player []Card
	dealer []Card
	bet    int64
	hits   int
	upd    time.Time
}

func (s *blackjackState) updatedAt() time.Time { return s.upd }

type BlackjackResult struct {
	Text     string
	Settled  bool
	Payout   int64
	Outcome  string // win, loss, push, atau kosong kalau tidak dihitung
	HouseWin int64
}

func (g *GameManager) drawCardLocked(s *blackjackState) Card {
	c := s.deck[len(s.deck)-1]
	s.deck = s.deck[:len(s.deck)-1]
	return c
}

func (g *GameManager) StartBlackjack(key string, bet int64) (BlackjackResult, error) {
	if bet <= 0 {
		return BlackjackResult{}, ErrInvalidBet
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	if g.getLocked(key) != nil {
		return BlackjackResult{}, ErrGameActive
	}
	deck := newDeck()
	g.rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	s := &blackjackState{deck: deck, bet: bet, upd: g.now()}
	s.player = append(s.player, g.drawCardLocked(s))
	s.dealer = append(s.dealer, g.drawCardLocked(s))
	s.player = append(s.player, g.drawCardLocked(s))
	s.dealer = append(s.dealer, g.drawCardLocked(s))

	pBJ, dBJ := isBlackjack(s.player), isBlackjack(s.dealer)
	if pBJ || dBJ {
		return g.settleBlackjackLocked(s, pBJ, dBJ), nil
	}
	g.states[key] = s
	text := fmt.Sprintf("🃏 Blackjack! Taruhan: %d koin\nKartu kamu: %s (%d)\nKartu dealer: %s + ?\nKetik .bj hit / .bj stand / .bj batal.",
		bet, formatCards(s.player), HandValue(s.player), s.dealer[0].String())
	return BlackjackResult{Text: text}, nil
}

func (g *GameManager) settleBlackjackLocked(s *blackjackState, pBJ, dBJ bool) BlackjackResult {
	pv, dv := HandValue(s.player), HandValue(s.dealer)
	head := fmt.Sprintf("Kartu kamu: %s (%d)\nKartu dealer: %s (%d)\n", formatCards(s.player), pv, formatCards(s.dealer), dv)
	switch {
	case pBJ && dBJ:
		return BlackjackResult{Text: head + fmt.Sprintf("🤝 Push! Taruhan %d koin dikembalikan.", s.bet), Settled: true, Payout: s.bet, Outcome: "push"}
	case pBJ:
		payout := s.bet * 5 / 2
		return BlackjackResult{Text: head + fmt.Sprintf("🃏 Blackjack! Kamu menang +%d koin.", payout-s.bet), Settled: true, Payout: payout, Outcome: "win"}
	case dBJ:
		return BlackjackResult{Text: head + fmt.Sprintf("😢 Dealer blackjack! Kamu kehilangan %d koin.", s.bet), Settled: true, Payout: 0, Outcome: "loss", HouseWin: s.bet}
	}
	switch {
	case pv > 21:
		return BlackjackResult{Text: head + fmt.Sprintf("💥 Bust! Kamu kehilangan %d koin.", s.bet), Settled: true, Payout: 0, Outcome: "loss", HouseWin: s.bet}
	case dv > 21:
		return BlackjackResult{Text: head + fmt.Sprintf("🎉 Dealer bust! Kamu menang +%d koin.", s.bet), Settled: true, Payout: s.bet * 2, Outcome: "win"}
	case pv > dv:
		return BlackjackResult{Text: head + fmt.Sprintf("🎉 Kamu menang +%d koin!", s.bet), Settled: true, Payout: s.bet * 2, Outcome: "win"}
	case pv < dv:
		return BlackjackResult{Text: head + fmt.Sprintf("😢 Dealer menang. Kamu kehilangan %d koin.", s.bet), Settled: true, Payout: 0, Outcome: "loss", HouseWin: s.bet}
	default:
		return BlackjackResult{Text: head + fmt.Sprintf("🤝 Push! Taruhan %d koin dikembalikan.", s.bet), Settled: true, Payout: s.bet, Outcome: "push"}
	}
}

func (g *GameManager) dealerPlayLocked(s *blackjackState) {
	for HandValue(s.dealer) < 17 {
		s.dealer = append(s.dealer, g.drawCardLocked(s))
	}
}

func (g *GameManager) BlackjackHit(key string) (BlackjackResult, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*blackjackState)
	if !ok {
		return BlackjackResult{Text: "Belum ada game blackjack. Mulai dengan .bj <taruhan>."}, false
	}
	s.upd = g.now()
	s.hits++
	s.player = append(s.player, g.drawCardLocked(s))
	pv := HandValue(s.player)
	if pv > 21 {
		delete(g.states, key)
		return g.settleBlackjackLocked(s, false, false), true
	}
	if pv == 21 {
		g.dealerPlayLocked(s)
		delete(g.states, key)
		return g.settleBlackjackLocked(s, false, false), true
	}
	text := fmt.Sprintf("Kartu kamu: %s (%d)\nKartu dealer: %s + ?\nKetik .bj hit / .bj stand / .bj batal.",
		formatCards(s.player), pv, s.dealer[0].String())
	return BlackjackResult{Text: text}, true
}

func (g *GameManager) BlackjackStand(key string) (BlackjackResult, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*blackjackState)
	if !ok {
		return BlackjackResult{Text: "Belum ada game blackjack. Mulai dengan .bj <taruhan>."}, false
	}
	s.upd = g.now()
	g.dealerPlayLocked(s)
	delete(g.states, key)
	return g.settleBlackjackLocked(s, false, false), true
}

func (g *GameManager) BlackjackCancel(key string) (BlackjackResult, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*blackjackState)
	if !ok {
		return BlackjackResult{Text: "Belum ada game blackjack. Mulai dengan .bj <taruhan>."}, false
	}
	delete(g.states, key)
	if s.hits == 0 {
		return BlackjackResult{Text: fmt.Sprintf("Game dibatalkan. Taruhan %d koin dikembalikan.", s.bet), Settled: true, Payout: s.bet}, true
	}
	return BlackjackResult{Text: fmt.Sprintf("Game dibatalkan. Taruhan %d koin hangus.", s.bet), Settled: true, Payout: 0, Outcome: "loss", HouseWin: s.bet}, true
}

package commands

import (
	"errors"
	"strings"
	"testing"
)

func TestParseBetAmount(t *testing.T) {
	for in, want := range map[string]int64{"10": 10, " 250 ": 250, "1": 1} {
		got, ok := ParseBetAmount(in)
		if !ok || got != want {
			t.Errorf("ParseBetAmount(%q) = %d, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "0", "-5", "abc", "1.5"} {
		if _, ok := ParseBetAmount(in); ok {
			t.Errorf("ParseBetAmount(%q) harus ditolak", in)
		}
	}
}

func TestSlotMultiplier(t *testing.T) {
	cases := []struct {
		reels [3]string
		want  int64
	}{
		{[3]string{"7️⃣", "7️⃣", "7️⃣"}, 10},
		{[3]string{"💎", "💎", "💎"}, 5},
		{[3]string{"🍒", "🍒", "🍒"}, 3},
		{[3]string{"7️⃣", "7️⃣", "🍋"}, 2},
		{[3]string{"7️⃣", "🍋", "🍒"}, 0},
		{[3]string{"🍋", "🍒", "🍉"}, 0},
	}
	for _, c := range cases {
		if got := slotMultiplier(c.reels); got != c.want {
			t.Errorf("slotMultiplier(%v) = %d, mau %d", c.reels, got, c.want)
		}
	}
}

func TestSpinSlot(t *testing.T) {
	g := newTestGames()
	for i := 0; i < 100; i++ {
		res := g.SpinSlot()
		for _, r := range res.Reels {
			if r == "" {
				t.Fatal("simbol kosong")
			}
		}
		if res.Multiplier != slotMultiplier(res.Reels) {
			t.Errorf("multiplier %d tidak cocok dengan %v", res.Multiplier, res.Reels)
		}
	}
}

func TestRoulette(t *testing.T) {
	for n, want := range map[int]string{0: "hijau", 1: "merah", 2: "hitam", 36: "merah", 35: "hitam"} {
		if got := RouletteColor(n); got != want {
			t.Errorf("RouletteColor(%d) = %q, mau %q", n, got, want)
		}
	}
	cases := []struct {
		in   string
		want RouletteBet
		ok   bool
	}{
		{"merah", RouletteBet{Kind: "merah"}, true},
		{"HITAM", RouletteBet{Kind: "hitam"}, true},
		{"hijau", RouletteBet{Kind: "hijau"}, true},
		{"17", RouletteBet{Kind: "angka", Number: 17}, true},
		{"angka 0", RouletteBet{Kind: "angka", Number: 0}, true},
		{"37", RouletteBet{}, false},
		{"biru", RouletteBet{}, false},
		{"", RouletteBet{}, false},
	}
	for _, c := range cases {
		got, ok := ParseRouletteChoice(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseRouletteChoice(%q) = %+v, %v", c.in, got, ok)
		}
	}
	if RouletteMultiplier(RouletteBet{Kind: "merah"}, 1) != 2 ||
		RouletteMultiplier(RouletteBet{Kind: "merah"}, 2) != 0 ||
		RouletteMultiplier(RouletteBet{Kind: "hijau"}, 0) != 36 ||
		RouletteMultiplier(RouletteBet{Kind: "hijau"}, 1) != 0 ||
		RouletteMultiplier(RouletteBet{Kind: "angka", Number: 17}, 17) != 36 ||
		RouletteMultiplier(RouletteBet{Kind: "angka", Number: 17}, 18) != 0 {
		t.Error("RouletteMultiplier salah")
	}
	g := newTestGames()
	for i := 0; i < 100; i++ {
		if n := g.SpinRoulette(); n < 0 || n > 36 {
			t.Fatalf("SpinRoulette = %d", n)
		}
	}
}

func TestDiceAndCoin(t *testing.T) {
	g := newTestGames()
	for i := 0; i < 100; i++ {
		if n := g.RollDice(); n < 1 || n > 6 {
			t.Fatalf("RollDice = %d", n)
		}
	}
	if DiceMultiplier(3, 3) != 5 || DiceMultiplier(3, 4) != 0 {
		t.Error("DiceMultiplier salah")
	}
	if got, ok := NormalizeCoinChoice("A"); !ok || got != "angka" {
		t.Errorf("NormalizeCoinChoice(A) = %q, %v", got, ok)
	}
	if got, ok := NormalizeCoinChoice("gambar"); !ok || got != "gambar" {
		t.Errorf("NormalizeCoinChoice(gambar) = %q, %v", got, ok)
	}
	if _, ok := NormalizeCoinChoice("batu"); ok {
		t.Error("pilihan koin tidak valid harus ditolak")
	}
	for i := 0; i < 20; i++ {
		r := g.FlipCoin()
		if r != "angka" && r != "gambar" {
			t.Fatalf("FlipCoin = %q", r)
		}
	}
	if CoinMultiplier("angka", "angka") != 2 || CoinMultiplier("angka", "gambar") != 0 {
		t.Error("CoinMultiplier salah")
	}
}

func TestHandValue(t *testing.T) {
	cases := []struct {
		cards []Card
		want  int
	}{
		{[]Card{{Rank: 1}, {Rank: 13}}, 21},
		{[]Card{{Rank: 1}, {Rank: 1}, {Rank: 9}}, 21},
		{[]Card{{Rank: 1}, {Rank: 1}, {Rank: 1}, {Rank: 9}}, 12},
		{[]Card{{Rank: 10}, {Rank: 10}, {Rank: 5}}, 25},
		{[]Card{{Rank: 1}, {Rank: 10}, {Rank: 10}}, 21},
	}
	for _, c := range cases {
		if got := HandValue(c.cards); got != c.want {
			t.Errorf("HandValue(%v) = %d, mau %d", c.cards, got, c.want)
		}
	}
}

func TestBlackjackSettlement(t *testing.T) {
	g := newTestGames()
	s := &blackjackState{
		player: []Card{{Rank: 1, Suit: 0}, {Rank: 13, Suit: 1}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 7, Suit: 3}},
		bet:    100,
	}
	res := g.settleBlackjackLocked(s, true, false)
	if !res.Settled || res.Payout != 250 || !strings.Contains(res.Text, "Blackjack") {
		t.Errorf("blackjack = %+v", res)
	}
	s.dealer = []Card{{Rank: 1, Suit: 2}, {Rank: 12, Suit: 3}}
	res = g.settleBlackjackLocked(s, true, true)
	if !res.Settled || res.Payout != 100 || !strings.Contains(res.Text, "Push") {
		t.Errorf("push = %+v", res)
	}
	res = g.settleBlackjackLocked(s, false, true)
	if !res.Settled || res.Payout != 0 || !strings.Contains(res.Text, "Dealer blackjack") {
		t.Errorf("dealer blackjack = %+v", res)
	}
}

func TestStartBlackjack(t *testing.T) {
	g := newTestGames()
	if _, err := g.StartBlackjack("k", 0); !errors.Is(err, ErrInvalidBet) {
		t.Errorf("bet 0 = %v", err)
	}
	res, err := g.StartBlackjack("k", 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Settled {
		return // kebetulan dapat natural blackjack
	}
	if !g.Active("k") {
		t.Error("game harus aktif")
	}
	if _, err := g.StartBlackjack("k", 10); !errors.Is(err, ErrGameActive) {
		t.Errorf("mulai dua kali = %v", err)
	}
	if _, handled, _, _ := g.HandleText("k", "halo"); handled {
		t.Error("teks biasa bukan aksi blackjack")
	}
}

func TestBlackjackFlow(t *testing.T) {
	g := newTestGames()
	// pemain 17, dealer 18: stand kalah
	g.states["k"] = &blackjackState{
		deck:   []Card{{Rank: 5, Suit: 0}},
		player: []Card{{Rank: 10, Suit: 0}, {Rank: 7, Suit: 1}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 8, Suit: 3}},
		bet:    50,
		upd:    g.now(),
	}
	res, ok := g.BlackjackStand("k")
	if !ok || !res.Settled || res.Payout != 0 || !strings.Contains(res.Text, "Dealer menang") {
		t.Errorf("stand kalah = %+v ok=%v", res, ok)
	}
	if g.Active("k") {
		t.Error("state harus terhapus")
	}

	// pemain 20, dealer 17 (draw 9 dulu lalu 9? dealer 17+ butuh >=17): stand menang
	g.states["k"] = &blackjackState{
		deck:   []Card{{Rank: 9, Suit: 0}},
		player: []Card{{Rank: 10, Suit: 0}, {Rank: 10, Suit: 1}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 7, Suit: 3}},
		bet:    50,
		upd:    g.now(),
	}
	res, ok = g.BlackjackStand("k")
	if !ok || !res.Settled || res.Payout != 100 || !strings.Contains(res.Text, "menang") {
		t.Errorf("stand menang = %+v ok=%v", res, ok)
	}

	// dealer bust: dealer 16 + 10 = 26
	g.states["k"] = &blackjackState{
		deck:   []Card{{Rank: 10, Suit: 0}},
		player: []Card{{Rank: 10, Suit: 0}, {Rank: 7, Suit: 1}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 6, Suit: 3}},
		bet:    25,
		upd:    g.now(),
	}
	res, ok = g.BlackjackStand("k")
	if !ok || !res.Settled || res.Payout != 50 || !strings.Contains(res.Text, "Dealer bust") {
		t.Errorf("dealer bust = %+v ok=%v", res, ok)
	}

	// bust saat hit
	g.states["k"] = &blackjackState{
		deck:   []Card{{Rank: 10, Suit: 0}},
		player: []Card{{Rank: 10, Suit: 0}, {Rank: 6, Suit: 1}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 8, Suit: 3}},
		bet:    20,
		upd:    g.now(),
	}
	res, ok = g.BlackjackHit("k")
	if !ok || !res.Settled || res.Payout != 0 || !strings.Contains(res.Text, "Bust") {
		t.Errorf("hit bust = %+v ok=%v", res, ok)
	}

	// batal tanpa hit: refund penuh
	g.states["k"] = &blackjackState{
		player: []Card{{Rank: 10, Suit: 0}, {Rank: 7, Suit: 1}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 8, Suit: 3}},
		bet:    75,
		upd:    g.now(),
	}
	res, ok = g.BlackjackCancel("k")
	if !ok || !res.Settled || res.Payout != 75 {
		t.Errorf("batal = %+v ok=%v", res, ok)
	}

	// batal setelah hit: hangus
	g.states["k"] = &blackjackState{
		player: []Card{{Rank: 2, Suit: 0}, {Rank: 3, Suit: 1}, {Rank: 4, Suit: 2}},
		dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 8, Suit: 3}},
		bet:    75,
		hits:   1,
		upd:    g.now(),
	}
	res, ok = g.BlackjackCancel("k")
	if !ok || !res.Settled || res.Payout != 0 || !strings.Contains(res.Text, "hangus") {
		t.Errorf("batal setelah hit = %+v ok=%v", res, ok)
	}
}

package commands

import (
	"strings"
	"testing"
)

func TestBlackjackTableLobby(t *testing.T) {
	g := newTestGames()
	res := g.CreateBlackjackTable("g", "host", "Host", 50)
	if !res.OK || !strings.Contains(res.Text, "Meja blackjack dibuka") {
		t.Fatalf("create = %+v", res)
	}
	if res := g.CreateBlackjackTable("g", "other", "Other", 50); res.OK {
		t.Error("create kedua harus ditolak")
	}
	if bet, ok := g.BlackjackTableBet("g"); !ok || bet != 50 {
		t.Errorf("bet meja = %d, %v", bet, ok)
	}
	res = g.JoinBlackjackTable("g", "p2", "P2")
	if !res.OK || !strings.Contains(res.Text, "P2") {
		t.Errorf("join = %+v", res)
	}
	if res := g.JoinBlackjackTable("g", "p2", "P2"); res.OK {
		t.Error("join dua kali harus ditolak")
	}
	res = g.LeaveBlackjackTable("g", "p2")
	if !res.OK || len(res.Credits) != 1 || res.Credits[0].ID != "p2" || res.Credits[0].Amount != 50 {
		t.Errorf("leave = %+v", res)
	}
	if res := g.JoinBlackjackTable("g", "p2", "P2"); !res.OK {
		t.Fatal("join ulang gagal")
	}
	if res := g.BlackjackTableCancel("g", "p2"); res.OK {
		t.Error("non-host tidak boleh batal meja")
	}
	res = g.BlackjackTableCancel("g", "host")
	if !res.OK || len(res.Credits) != 2 {
		t.Errorf("cancel host = %+v", res)
	}
	if _, ok := g.BlackjackTableStatus("g"); ok {
		t.Error("meja harus hilang setelah batal")
	}
}

func TestBlackjackTableTurnAndSettle(t *testing.T) {
	g := newTestGames()
	tbl := &blackjackTable{
		HostID: "p1",
		Bet:    100,
		Players: []*bjPlayer{
			{ID: "p1", Name: "P1", Bet: 100, Cards: []Card{{Rank: 10, Suit: 0}, {Rank: 8, Suit: 1}}},
			{ID: "p2", Name: "P2", Bet: 100, Cards: []Card{{Rank: 10, Suit: 0}, {Rank: 6, Suit: 1}}},
		},
		Dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 7, Suit: 3}},
		Deck:   []Card{{Rank: 5, Suit: 0}, {Rank: 10, Suit: 1}},
		Phase:  "playing",
		Turn:   0,
		upd:    g.now(),
	}
	g.states[bjTableKey("g")] = tbl

	if res := g.BlackjackTableStand("g", "p2"); res.OK || !strings.Contains(res.Text, "Bukan giliranmu") {
		t.Errorf("bukan giliran = %+v", res)
	}
	res := g.BlackjackTableStand("g", "p1")
	if !res.OK || !strings.Contains(res.Text, "Giliran P2") {
		t.Errorf("stand p1 = %+v", res)
	}
	res = g.BlackjackTableHit("g", "p2")
	if !res.OK || !strings.Contains(res.Text, "Hasil blackjack") || !strings.Contains(res.Text, "Bust") {
		t.Errorf("hit p2 = %+v", res)
	}
	if len(res.Credits) != 1 || res.Credits[0].ID != "p1" || res.Credits[0].Amount != 200 {
		t.Errorf("credits = %+v", res.Credits)
	}
	if _, ok := g.BlackjackTableStatus("g"); ok {
		t.Error("meja harus selesai")
	}
}

func TestBlackjackTableCancelPlaying(t *testing.T) {
	g := newTestGames()
	tbl := &blackjackTable{
		HostID: "p1",
		Bet:    40,
		Players: []*bjPlayer{
			{ID: "p1", Name: "P1", Bet: 40, Cards: []Card{{Rank: 10, Suit: 0}, {Rank: 8, Suit: 1}}, Done: true},
			{ID: "p2", Name: "P2", Bet: 40, Cards: []Card{{Rank: 10, Suit: 0}, {Rank: 9, Suit: 1}}},
		},
		Dealer: []Card{{Rank: 10, Suit: 2}, {Rank: 7, Suit: 3}},
		Deck:   []Card{{Rank: 5, Suit: 0}},
		Phase:  "playing",
		Turn:   1,
		upd:    g.now(),
	}
	g.states[bjTableKey("g")] = tbl
	res := g.BlackjackTableCancel("g", "p2")
	if !res.OK || !strings.Contains(res.Text, "Hasil blackjack") {
		t.Fatalf("cancel playing = %+v", res)
	}
	if len(res.Credits) != 1 || res.Credits[0].ID != "p1" || res.Credits[0].Amount != 80 {
		t.Errorf("credits = %+v", res.Credits)
	}
}

func TestPvpSuit(t *testing.T) {
	g := newTestGames()
	res := g.CreatePvpChallenge("g", "p1", "P1", "p2", "P2", "suit", 50, "batu")
	if !res.OK || !g.PvpActive("g") {
		t.Fatalf("create = %+v", res)
	}
	if res := g.CreatePvpChallenge("g", "p3", "P3", "p2", "P2", "koin", 10, "angka"); res.OK {
		t.Error("tantangan kedua harus ditolak")
	}
	bet, target, game, ok := g.PvpChallengeInfo("g")
	if !ok || bet != 50 || target != "p2" || game != "suit" {
		t.Errorf("info = %d, %s, %s, %v", bet, target, game, ok)
	}
	if res := g.AcceptPvpChallenge("g", "p3", "P3", "gunting"); res.OK {
		t.Error("bukan target tidak boleh menerima")
	}
	if res := g.AcceptPvpChallenge("g", "p2", "P2", "pisang"); res.OK {
		t.Error("pilihan suit invalid harus ditolak")
	}
	if !g.PvpActive("g") {
		t.Error("tantangan harus tetap ada setelah pilihan invalid")
	}
	res = g.AcceptPvpChallenge("g", "p2", "P2", "gunting")
	if !res.OK || len(res.Credits) != 1 || res.Credits[0].ID != "p1" || res.Credits[0].Amount != 100 {
		t.Errorf("accept = %+v", res)
	}
	if g.PvpActive("g") {
		t.Error("tantangan harus selesai")
	}
}

func TestPvpRejectAndDadu(t *testing.T) {
	g := newTestGames()
	if res := g.CreatePvpChallenge("g", "p1", "P1", "p2", "P2", "dadu", 30, ""); !res.OK {
		t.Fatalf("create dadu = %+v", res)
	}
	res := g.RejectPvpChallenge("g", "p2")
	if !res.OK || len(res.Credits) != 1 || res.Credits[0].ID != "p1" || res.Credits[0].Amount != 30 {
		t.Errorf("reject = %+v", res)
	}
	if g.PvpActive("g") {
		t.Error("tantangan harus hilang setelah ditolak")
	}

	if res := g.CreatePvpChallenge("g", "p1", "P1", "p2", "P2", "koin", 20, "angka"); !res.OK {
		t.Fatalf("create koin = %+v", res)
	}
	res = g.AcceptPvpChallenge("g", "p2", "P2", "")
	if !res.OK || len(res.Credits) != 1 || res.Credits[0].Amount != 40 {
		t.Errorf("accept koin = %+v", res)
	}
	if res := g.CreatePvpChallenge("g", "p1", "P1", "p1", "P1", "dadu", 20, ""); res.OK {
		t.Error("menantang diri sendiri harus ditolak")
	}
	if res := g.CreatePvpChallenge("g", "p1", "P1", "p2", "P2", "catur", 20, ""); res.OK {
		t.Error("game tidak dikenal harus ditolak")
	}
}

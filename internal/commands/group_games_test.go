package commands

import (
	"strings"
	"testing"
)

func TestKuisGroupLobbyAndAnswer(t *testing.T) {
	g := newTestGames()
	if res := g.CreateKuisGroup("g", "host", "Host", DifficultyMudah); !res.OK || !strings.Contains(res.Text, "Host") {
		t.Fatalf("create = %+v", res)
	}
	if res := g.CreateKuisGroup("g", "other", "Other", DifficultyMudah); res.OK {
		t.Error("lobi kedua harus ditolak")
	}
	if res := g.StartKuisGroup("g", "host"); res.OK {
		t.Error("mulai dengan satu pemain harus ditolak")
	}
	if res := g.JoinKuisGroup("g", "p2", "P2"); !res.OK {
		t.Fatalf("join = %+v", res)
	}
	if res := g.JoinKuisGroup("g", "p2", "P2"); res.OK {
		t.Error("join dua kali harus ditolak")
	}
	res := g.StartKuisGroup("g", "host")
	if !res.OK || !strings.Contains(res.Text, "kuis grup") {
		t.Fatalf("start = %+v", res)
	}
	// Soal pasti tersimpan; jawab pilihan sampai ada yang benar.
	for _, opt := range []string{"A", "B", "C", "D"} {
		phase, ok := g.KuisGroupPhase("g")
		if !ok || phase != "playing" {
			t.Fatalf("phase setelah %s = %q, %v", opt, phase, ok)
		}
		res := g.AnswerKuisGroup("g", "p2", "P2", opt)
		if !res.Handled {
			t.Fatalf("jawab %s tidak ditangani: %+v", opt, res)
		}
		if res.WinnerID != "" {
			if res.WinnerID != "p2" || res.Reward != DifficultyMudah.RewardCoins() {
				t.Errorf("winner = %+v", res)
			}
			if _, ok := g.KuisGroupPhase("g"); ok {
				t.Error("state harus hilang setelah ada pemenang")
			}
			return
		}
	}
	t.Error("tidak ada pilihan yang benar")
}

func TestKuisGroupNonPlayerCannotAnswer(t *testing.T) {
	g := newTestGames()
	g.CreateKuisGroup("g", "host", "Host", DifficultySedang)
	g.JoinKuisGroup("g", "p2", "P2")
	g.StartKuisGroup("g", "host")
	res := g.AnswerKuisGroup("g", "p3", "P3", "A")
	if res.Handled || !strings.Contains(res.Text, "tidak ikut") {
		t.Errorf("non-pemain = %+v", res)
	}
}

func TestTttDuelFlowAndStake(t *testing.T) {
	g := newTestGames()
	if res := g.CreateTttDuel("g", "p1", "P1", "p1", "P1", 0); res.OK {
		t.Error("menantang diri sendiri harus ditolak")
	}
	res := g.CreateTttDuel("g", "p1", "P1", "p2", "P2", 50)
	if !res.OK || !strings.Contains(res.Text, "menantang") {
		t.Fatalf("create = %+v", res)
	}
	if bet, target, ok := g.TttDuelChallengeInfo("g"); !ok || bet != 50 || target != "p2" {
		t.Errorf("info = %d, %s, %v", bet, target, ok)
	}
	if res := g.AcceptTttDuel("g", "p1", "P1"); res.OK {
		t.Error("penantang tidak boleh menerima")
	}
	if res := g.AcceptTttDuel("g", "p2", "P2"); !res.OK || !strings.Contains(res.Text, "dimulai") {
		t.Fatalf("accept = %+v", res)
	}
	if res := g.MoveTttDuel("g", "p2", 1); res.OK {
		t.Error("bukan giliran target harus ditolak")
	}
	if res := g.MoveTttDuel("g", "p1", 1); !res.OK {
		t.Fatalf("move 1 = %+v", res)
	}
	if res := g.MoveTttDuel("g", "p2", 4); !res.OK {
		t.Fatalf("move 4 = %+v", res)
	}
	if res := g.MoveTttDuel("g", "p1", 2); !res.OK {
		t.Fatalf("move 2 = %+v", res)
	}
	if res := g.MoveTttDuel("g", "p2", 5); !res.OK {
		t.Fatalf("move 5 = %+v", res)
	}
	res = g.MoveTttDuel("g", "p1", 3)
	if !res.OK || res.WinnerID != "p1" || res.LoserID != "p2" || res.Draw {
		t.Fatalf("win = %+v", res)
	}
	if len(res.Credits) != 1 || res.Credits[0].ID != "p1" || res.Credits[0].Amount != 100 {
		t.Errorf("credits = %+v", res.Credits)
	}
	if _, ok := g.TttDuelStatus("g"); ok {
		t.Error("duel harus selesai")
	}
}

func TestTttDuelRejectRefundsChallenger(t *testing.T) {
	g := newTestGames()
	g.CreateTttDuel("g", "p1", "P1", "p2", "P2", 30)
	res := g.RejectTttDuel("g", "p2")
	if !res.OK || len(res.Credits) != 1 || res.Credits[0].ID != "p1" || res.Credits[0].Amount != 30 {
		t.Fatalf("reject = %+v", res)
	}
	if _, ok := g.TttDuelStatus("g"); ok {
		t.Error("duel harus hilang setelah ditolak")
	}
}

func TestTttDuelDrawRefundsBoth(t *testing.T) {
	g := newTestGames()
	g.CreateTttDuel("g", "p1", "P1", "p2", "P2", 20)
	g.AcceptTttDuel("g", "p2", "P2")
	moves := []struct {
		player string
		pos    int
	}{
		{"p1", 1}, {"p2", 2}, {"p1", 3}, {"p2", 5},
		{"p1", 4}, {"p2", 6}, {"p1", 8}, {"p2", 7}, {"p1", 9},
	}
	var last TttDuelResult
	for _, m := range moves {
		last = g.MoveTttDuel("g", m.player, m.pos)
		if !last.OK {
			t.Fatalf("move %+v = %+v", m, last)
		}
	}
	// Papan: X O X / X O O / O X X -> seri.
	if !last.Draw {
		t.Fatalf("harus seri: %+v", last)
	}
	if len(last.Credits) != 2 {
		t.Errorf("credits = %+v", last.Credits)
	}
}

func TestTttDuelResign(t *testing.T) {
	g := newTestGames()
	res := g.CreateTttDuel("g", "p1", "P1", "p2", "P2", 50)
	if !res.OK {
		t.Fatalf("create = %+v", res)
	}
	if res := g.ResignTttDuel("g", "p1"); res.OK {
		t.Error("nyerah saat masih waiting harus ditolak, pakai tolak")
	}
	if res := g.AcceptTttDuel("g", "p2", "P2"); !res.OK {
		t.Fatalf("accept = %+v", res)
	}
	if res := g.ResignTttDuel("g", "p3"); res.OK {
		t.Error("non-pemain tidak boleh nyerah")
	}
	res = g.ResignTttDuel("g", "p1")
	if !res.OK || res.WinnerID != "p2" || res.LoserID != "p1" || res.Stake != 50 {
		t.Fatalf("resign = %+v", res)
	}
	if len(res.Credits) != 1 || res.Credits[0].ID != "p2" || res.Credits[0].Amount != 100 {
		t.Errorf("credits harus pot 100 ke p2: %+v", res.Credits)
	}
	if _, ok := g.TttDuelStatus("g"); ok {
		t.Error("duel harus hilang setelah nyerah")
	}
}

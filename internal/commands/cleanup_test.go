package commands

import (
	"testing"
	"time"
)

func TestGameManagerCleanupRemovesExpiredAndCaps(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	g := NewGameManager()
	g.now = func() time.Time { return now }
	g.states["lama"] = &tebakState{answer: "a", upd: now.Add(-2 * gameTTL)}
	g.rewards["lama"] = 10
	g.Cleanup()
	if len(g.states) != 0 || len(g.rewards) != 0 {
		t.Fatalf("state kedaluwarsa tidak dibersihkan: %d state, %d reward", len(g.states), len(g.rewards))
	}

	for i := 0; i < maxGameStates+10; i++ {
		key := string(rune('a'+i%26)) + string(rune('a'+i/26))
		g.states[key] = &tebakState{answer: "a", upd: now.Add(time.Duration(i) * time.Second)}
	}
	g.Cleanup()
	if len(g.states) != maxGameStates {
		t.Errorf("jumlah state = %d, mau %d", len(g.states), maxGameStates)
	}
}

func TestWerewolfLotteryLoanCleanup(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	ww := NewWerewolfManager()
	ww.now = func() time.Time { return now }
	ww.games["lama"] = &wwGame{upd: now.Add(-2 * wwGameTTL)}
	ww.Cleanup()
	if len(ww.games) != 0 {
		t.Errorf("werewolf kedaluwarsa tersisa %d", len(ww.games))
	}

	lot := NewLotteryManager()
	lot.now = func() time.Time { return now }
	lot.rooms["lama"] = &lotteryRoom{UpdatedAt: now.Add(-2 * LotteryTTL)}
	lot.Cleanup()
	if len(lot.rooms) != 0 {
		t.Errorf("lotere kedaluwarsa tersisa %d", len(lot.rooms))
	}

	loan := NewLoanVerifyManager()
	loan.now = func() time.Time { return now }
	loan.pending["lama"] = &PendingLoan{UserID: "lama", ExpiresAt: now.Add(-time.Minute)}
	loan.Cleanup()
	if len(loan.pending) != 0 {
		t.Errorf("pinjaman kedaluwarsa tersisa %d", len(loan.pending))
	}
}

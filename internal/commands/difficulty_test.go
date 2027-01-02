package commands

import (
	"strings"
	"testing"
)

func TestParseDifficulty(t *testing.T) {
	cases := map[string]Difficulty{
		"mudah": DifficultyMudah, "GAMPANG": DifficultyMudah, "easy": DifficultyMudah, "1": DifficultyMudah,
		"sedang": DifficultySedang, "normal": DifficultySedang, "": DifficultySedang, "xyz": DifficultySedang,
		"sulit": DifficultySulit, "HARD": DifficultySulit, "expert": DifficultySulit, "3": DifficultySulit,
	}
	for in, want := range cases {
		if got := ParseDifficulty(in); got != want {
			t.Errorf("ParseDifficulty(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestDifficultyRewards(t *testing.T) {
	if DifficultyMudah.RewardCoins() != 5 || DifficultySedang.RewardCoins() != 10 || DifficultySulit.RewardCoins() != 25 {
		t.Errorf("reward level = mudah %d sedang %d sulit %d, mau 5/10/25",
			DifficultyMudah.RewardCoins(), DifficultySedang.RewardCoins(), DifficultySulit.RewardCoins())
	}
	g := newTestGames()
	if got := g.Reward("k"); got != 0 {
		t.Errorf("tanpa game Reward = %d, mau 0", got)
	}
	g.StartTebakAngkaDiff("k", DifficultySulit, 0)
	if got := g.Reward("k"); got != 25 {
		t.Errorf("Reward sulit = %d, mau 25", got)
	}
	st := g.states["k"].(*tebakAngkaState)
	g.GuessTebakAngka("k", st.target)
	if got := g.Reward("k"); got != 0 {
		t.Errorf("setelah selesai Reward = %d, mau 0", got)
	}
	g.StartTebakAngkaDiff("k", DifficultyMudah, 0)
	if got := g.Reward("k"); got != 5 {
		t.Errorf("Reward mudah = %d, mau 5", got)
	}
	g.Start("k", "tebakangka", DifficultySedang, 0)
	if got := g.Reward("k"); got != 10 {
		t.Errorf("Reward default = %d, mau 10", got)
	}
	// Dengan taruhan: payout = taruhan x multiplier level.
	g.StartTebakAngkaDiff("k", DifficultySulit, 100)
	if got := g.Reward("k"); got != 500 {
		t.Errorf("Reward taruhan sulit 100 = %d, mau 500", got)
	}
	g.StartTebakAngkaDiff("k", DifficultyMudah, 40)
	if got := g.Reward("k"); got != 80 {
		t.Errorf("Reward taruhan mudah 40 = %d, mau 80", got)
	}
}

func TestTebakAngkaDifficulty(t *testing.T) {
	g := newTestGames()
	g.StartTebakAngkaDiff("k", DifficultySulit, 0)
	st := g.states["k"].(*tebakAngkaState)
	if st.maxRange != 1000 || st.maxTries != 10 || st.target < 1 || st.target > 1000 {
		t.Errorf("sulit = range %d tries %d target %d", st.maxRange, st.maxTries, st.target)
	}
	g.StartTebakAngkaDiff("k", DifficultyMudah, 0)
	st = g.states["k"].(*tebakAngkaState)
	if st.maxRange != 50 || st.maxTries != 10 || st.target < 1 || st.target > 50 {
		t.Errorf("mudah = range %d tries %d target %d", st.maxRange, st.maxTries, st.target)
	}
	g.Start("k", "tebakangka", DifficultySedang, 0)
	st = g.states["k"].(*tebakAngkaState)
	if st.maxRange != 100 || st.maxTries != maxGameAttempts {
		t.Errorf("default harus sedang lama: range %d tries %d", st.maxRange, st.maxTries)
	}
}

func TestKuismathSulitAnswerCorrect(t *testing.T) {
	g := newTestGames()
	for i := 0; i < 60; i++ {
		prompt := g.StartKuismathDiff("k", DifficultySulit, 0)
		st := g.states["k"].(*kuismathState)
		if prompt == "" || st.answerText == "" {
			t.Fatalf("soal sulit kosong: %+v", st)
		}
		msg, done, won := g.AnswerKuismathText("k", st.answerText)
		if !done || !won || !strings.Contains(msg, "Benar") {
			t.Fatalf("jawaban %q untuk %q = %q, %v, %v", st.answerText, st.question, msg, done, won)
		}
	}
}

func TestKatlaSulitAttempts(t *testing.T) {
	g := newTestGames()
	g.StartKatlaDiff("k", DifficultySulit, 0)
	st := g.states["k"].(*katlaState)
	if st.maxAttempts != 4 {
		t.Fatalf("maxAttempts sulit = %d, mau 4", st.maxAttempts)
	}
	var done bool
	for i := 0; i < 4; i++ {
		_, done, _ = g.GuessKatla("k", "zzzzz")
	}
	if !done {
		t.Error("katla sulit harus selesai setelah 4 tebakan salah")
	}
}

func TestTebakEmojiSulitOneChance(t *testing.T) {
	g := newTestGames()
	g.StartTebakEmojiDiff("k", DifficultySulit, 0)
	_, done, won := g.AnswerTebakEmoji("k", "pasti salah")
	if !done || won {
		t.Errorf("emoji sulit harus selesai dalam 1 tebakan salah, done=%v won=%v", done, won)
	}
}

func TestHangmanAndTebakSulit(t *testing.T) {
	g := newTestGames()
	g.StartHangmanDiff("k", DifficultySulit, 0)
	if st := g.states["k"].(*hangmanState); st.maxWrong != 4 {
		t.Errorf("hangman sulit maxWrong = %d, mau 4", st.maxWrong)
	}
	g.StartTebakDiff("k", DifficultySulit, 0)
	st := g.states["k"].(*tebakState)
	if len([]rune(st.answer)) < 9 {
		t.Errorf("kata sulit terlalu pendek: %q", st.answer)
	}
}

func TestTTTSulitMinimax(t *testing.T) {
	g := newTestGames()
	// Bot harus memblokir kemenangan X.
	board := [9]byte{'X', 'X', 0, 0, 'O', 0, 0, 0, 0}
	if mv := g.tttBotMoveDiff(board, DifficultySulit); mv != 2 {
		t.Errorf("sulit harus blokir di 2, dapat %d", mv)
	}
	// Bot harus mengambil kemenangan untuk O.
	board = [9]byte{'O', 'O', 0, 'X', 'X', 0, 0, 0, 0}
	if mv := g.tttBotMoveDiff(board, DifficultySulit); mv != 2 {
		t.Errorf("sulit harus menang di 2, dapat %d", mv)
	}
	// Bot mudah tidak wajib memblokir; cukup langkah valid.
	board = [9]byte{'X', 'X', 0, 0, 'O', 0, 0, 0, 0}
	if mv := g.tttBotMoveDiff(board, DifficultyMudah); mv < 2 || board[mv] != 0 {
		t.Errorf("mudah harus langkah kosong valid, dapat %d", mv)
	}
}

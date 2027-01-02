package commands

import (
	"strings"
	"testing"
)

func TestCodingBankMin50AndGameplay(t *testing.T) {
	if len(codingBank) < 50 {
		t.Fatalf("len(codingBank) = %d, minimal 50 soal", len(codingBank))
	}
	for i, e := range codingBank {
		if e.question == "" || e.answer == "" || len(e.wrong) != 3 {
			t.Fatalf("entri coding #%d tidak valid: %+v", i, e)
		}
	}

	g := newTestGames()
	prompt := g.Start("k", "kuiscoding", DifficultyMudah, 0).Text
	if !strings.Contains(prompt, "Kuis coding") {
		t.Fatalf("prompt = %q", prompt)
	}
	st := g.states["k"].(*codingState)
	letter := string(rune('A' + st.answerIdx))
	msg, handled, done, won := g.Answer("k", letter)
	if !handled || !done || !won || !strings.Contains(msg, "Benar") {
		t.Fatalf("jawaban benar = %q handled=%v done=%v won=%v", msg, handled, done, won)
	}
}

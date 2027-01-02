package commands

import (
	"math"
	"math/rand"
	"strings"
	"testing"
)

func TestParseMathAnswer(t *testing.T) {
	good := map[string]float64{
		"12":     12,
		" 0,75 ": 0.75,
		"2.5":    2.5,
		"-3":     -3,
	}
	for in, want := range good {
		got, ok := ParseMathAnswer(in)
		if !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("ParseMathAnswer(%q) = %v, %v; mau %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "abc", "1/2", "NaN", "Inf", "12 km"} {
		if _, ok := ParseMathAnswer(in); ok {
			t.Errorf("ParseMathAnswer(%q) harus ditolak", in)
		}
	}
}

func TestFormatMathNumber(t *testing.T) {
	cases := map[float64]string{
		12:          "12",
		0.75:        "0.75",
		0.1 + 0.2:   "0.3",
		0.0625:      "0.0625",
		-2.5:        "-2.5",
		4.999999999: "5",
	}
	for in, want := range cases {
		if got := FormatMathNumber(in); got != want {
			t.Errorf("FormatMathNumber(%v) = %q, mau %q", in, got, want)
		}
	}
}

func TestMathProblemKindsCoverAllDifficulties(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for _, diff := range []Difficulty{DifficultyMudah, DifficultySedang, DifficultySulit} {
		seen := map[string]bool{}
		for i := 0; i < 400; i++ {
			p := newMathProblem(rng, diff)
			if p.Question == "" {
				t.Fatalf("%s: soal kosong", diff)
			}
			if math.IsNaN(p.Answer) || math.IsInf(p.Answer, 0) {
				t.Fatalf("%s: jawaban tidak valid untuk %q", diff, p.Question)
			}
			if !strings.HasSuffix(p.Question, "?") && !strings.Contains(p.Question, "? (") {
				t.Errorf("%s: soal tanpa tanda tanya: %q", diff, p.Question)
			}
			if _, ok := ParseMathAnswer(FormatMathNumber(p.Answer)); !ok {
				t.Errorf("%s: jawaban tidak bisa diparse: %v", diff, p.Answer)
			}
			seen[p.Kind] = true
		}
		for _, kind := range mathKinds {
			if !seen[kind] {
				t.Errorf("%s: jenis %q tidak pernah muncul", diff, kind)
			}
		}
	}
}

func TestMathArithmeticEasyMatchesOldFormat(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 50; i++ {
		p := mathArithmetic(rng, DifficultyMudah)
		if !strings.HasPrefix(p.Question, "Berapa ") || !strings.Contains(p.Question, "?") {
			t.Fatalf("format soal mudah berubah: %q", p.Question)
		}
		if strings.ContainsAny(p.Question, "x:") {
			t.Fatalf("aritmetika mudah hanya + dan -: %q", p.Question)
		}
		if p.Answer < 0 {
			t.Fatalf("jawaban mudah negatif: %+v", p)
		}
	}
}

func TestMathDecimalAnswerAccepted(t *testing.T) {
	g := newTestGames()
	g.mu.Lock()
	g.states["k"] = &kuismathState{
		question:   "Berapa 1/2 + 1/4? (tulis desimal)",
		answer:     0.75,
		answerText: "0.75",
		kind:       mathKindPecahan,
		upd:        g.now(),
	}
	g.active["k"] = "kuismath"
	g.mu.Unlock()

	msg, handled, done, won := g.Answer("k", "0,75")
	if !handled || !done || !won || !strings.Contains(msg, "Benar") {
		t.Errorf("jawaban desimal koma = %q, %v, %v, %v", msg, handled, done, won)
	}

	g.mu.Lock()
	g.states["k"] = &kuismathState{question: "q", answer: 0.75, answerText: "0.75", upd: g.now()}
	g.active["k"] = "kuismath"
	g.mu.Unlock()
	msg, done, won = g.AnswerCommand("k", "0.7")
	if !done || won || !strings.Contains(msg, "0.75") {
		t.Errorf("jawaban salah harus menyebut jawaban: %q, %v, %v", msg, done, won)
	}
}

func TestMathInvalidAnswerDoesNotDeleteState(t *testing.T) {
	g := newTestGames()
	g.Start("k", "kuismath", DifficultyMudah, 0)
	msg, done, won := g.AnswerKuismathText("k", "halo")
	if !done || won || !strings.Contains(msg, "angka") {
		t.Errorf("jawaban tidak valid = %q, %v, %v", msg, done, won)
	}
	if !g.Active("k") {
		t.Error("state harus tetap ada setelah jawaban tidak valid")
	}
}

func TestMathWordBankMin50(t *testing.T) {
	if len(mathWordBank) < 50 {
		t.Fatalf("len(mathWordBank) = %d, minimal 50 soal", len(mathWordBank))
	}
}

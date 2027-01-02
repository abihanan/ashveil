package commands

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"
)

// kimiaState adalah state solo .kuiskimia: soal hitungan angka atau
// pilihan ganda konsep, satu jawaban menentukan hasil.
type kimiaState struct {
	question   string
	options    []string
	answerIdx  int // -1 untuk soal angka
	numeric    float64
	isNumeric  bool
	answerText string
	upd        time.Time
}

func (s *kimiaState) updatedAt() time.Time { return s.upd }

type kimiaProblem struct {
	Question   string
	Options    []string
	AnswerIdx  int
	Numeric    float64
	IsNumeric  bool
	AnswerText string
	Kind       string
}

func (g *GameManager) StartKimiaDiff(key string, diff Difficulty, stake int64) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	p := newKimiaProblem(g.rng, diff)
	g.states[key] = &kimiaState{
		question:   p.Question,
		options:    p.Options,
		answerIdx:  p.AnswerIdx,
		numeric:    p.Numeric,
		isNumeric:  p.IsNumeric,
		answerText: p.AnswerText,
		upd:        g.now(),
	}
	g.setRewardLocked(key, diff, stake)
	return kimiaPromptText(p, diff)
}

func kimiaPromptText(p kimiaProblem, diff Difficulty) string {
	var sb strings.Builder
	if diff == DifficultySedang {
		sb.WriteString("⚗️ Kuis kimia: " + p.Question + "\n")
	} else {
		sb.WriteString(fmt.Sprintf("⚗️ Kuis kimia (%s): %s\n", diff, p.Question))
	}
	if p.IsNumeric {
		sb.WriteString("Jawab dengan angka (bulat/desimal).")
	} else {
		for i, opt := range p.Options {
			fmt.Fprintf(&sb, "%c. %s\n", rune('A'+i), opt)
		}
		sb.WriteString("Jawab dengan huruf A-D atau teks pilihan.")
	}
	return sb.String()
}

func matchKimiaNumeric(value, answer float64) bool {
	tol := math.Abs(answer) * 1e-4
	if tol < 1e-6 {
		tol = 1e-6
	}
	return math.Abs(value-answer) <= tol
}

// AnswerKimiaText memeriksa jawaban solo .kuiskimia (angka atau A-D/teks).
func (g *GameManager) AnswerKimiaText(key, text string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*kimiaState)
	if !ok {
		return "Belum ada kuis kimia. Mulai dengan .kuiskimia", true, false
	}
	s.upd = g.now()
	correctText := s.answerText
	if !s.isNumeric && s.answerIdx >= 0 && s.answerIdx < len(s.options) {
		correctText = string(rune('A'+s.answerIdx)) + ". " + s.options[s.answerIdx]
	}
	if s.isNumeric {
		value, valid := ParseMathAnswer(text)
		if !valid {
			return "Jawaban harus berupa angka (bulat atau desimal).", false, false
		}
		delete(g.states, key)
		if matchKimiaNumeric(value, s.numeric) {
			return "🎉 Benar!", true, true
		}
		return fmt.Sprintf("Salah. Jawabannya %s.", correctText), true, false
	}
	idx, valid := kuisOptionIndex(s.options, text)
	if !valid {
		return "Jawab dengan huruf A-D atau teks pilihan.", false, false
	}
	delete(g.states, key)
	if idx == s.answerIdx {
		return "🎉 Benar! Jawaban: " + correctText, true, true
	}
	return "❌ Salah. Jawaban yang benar: " + correctText, true, false
}

func newKimiaProblem(rng *rand.Rand, diff Difficulty) kimiaProblem {
	// Hitungan dibuat acak; konsep dari bank lokal. Peluang hitungan
	// lebih besar di level mudah supaya pemain latihan angka dulu.
	if rng.Intn(100) < 55 {
		return newKimiaNumericProblem(rng, diff)
	}
	return newKimiaConceptProblem(rng, diff)
}

func kimiaRange(rng *rand.Rand, diff Difficulty, mudah, sedang, sulit [2]float64) float64 {
	var r [2]float64
	switch diff {
	case DifficultyMudah:
		r = mudah
	case DifficultySulit:
		r = sulit
	default:
		r = sedang
	}
	span := r[1] - r[0]
	return r[0] + rng.Float64()*span
}

func newKimiaNumericProblem(rng *rand.Rand, diff Difficulty) kimiaProblem {
	kindsMudah := []string{"mol", "massa", "konsentrasi", "stp"}
	kindsSedang := []string{"mol", "massa", "konsentrasi", "stp", "ph", "encer", "persen"}
	kindsSulit := []string{"konsentrasi", "ph", "encer", "persen", "ruang", "mol"}
	var kinds []string
	switch diff {
	case DifficultyMudah:
		kinds = kindsMudah
	case DifficultySulit:
		kinds = kindsSulit
	default:
		kinds = kindsSedang
	}
	kind := kinds[rng.Intn(len(kinds))]
	mrList := []float64{18, 44, 32, 40, 58, 2, 28, 74}
	mr := mrList[rng.Intn(len(mrList))]
	switch kind {
	case "mol":
		massa := kimiaRange(rng, diff, [2]float64{1, 5}, [2]float64{2, 10}, [2]float64{5, 20}) * mr
		ans := massa / mr
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Berapa mol jika massa zat %s gram dan Mr = %s? (tulis desimal)", FormatMathNumber(massa), FormatMathNumber(mr)),
			Numeric:    ans,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(ans),
		}
	case "massa":
		mol := kimiaRange(rng, diff, [2]float64{0.5, 3}, [2]float64{1, 5}, [2]float64{2, 8})
		mol = math.Round(mol*2) / 2
		ans := mol * mr
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Berapa gram massa jika mol = %s dan Mr = %s?", FormatMathNumber(mol), FormatMathNumber(mr)),
			Numeric:    ans,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(ans),
		}
	case "konsentrasi", "ruang":
		mol := kimiaRange(rng, diff, [2]float64{0.5, 2}, [2]float64{1, 4}, [2]float64{2, 6})
		mol = math.Round(mol*2) / 2
		vol := kimiaRange(rng, diff, [2]float64{0.5, 1}, [2]float64{1, 2}, [2]float64{0.5, 2})
		vol = math.Round(vol*10) / 10
		if kind == "konsentrasi" {
			ans := mol / vol
			return kimiaProblem{
				Kind:       kind,
				Question:   fmt.Sprintf("Berapa konsentrasi (M) jika mol = %s dan volume = %s liter?", FormatMathNumber(mol), FormatMathNumber(vol)),
				Numeric:    ans,
				IsNumeric:  true,
				AnswerText: FormatMathNumber(ans),
			}
		}
		ans := mol / vol
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Berapa volume (liter) jika mol = %s dan konsentrasi = %s M?", FormatMathNumber(mol), FormatMathNumber(vol)),
			Numeric:    ans,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(ans),
		}
	case "stp":
		mol := kimiaRange(rng, diff, [2]float64{0.5, 3}, [2]float64{1, 5}, [2]float64{2, 8})
		mol = math.Round(mol*2) / 2
		ans := mol * 22.4
		unit := ""
		if rng.Intn(2) == 0 {
			unit = " (dalam satuan 10^23 partikel, 1 mol = 6,02 x 10^23)"
			// Soal partikel memakai satuan 10^23 supaya jawabannya pendek.
			ans = mol * 6.02
			return kimiaProblem{
				Kind:       kind,
				Question:   fmt.Sprintf("Berapa banyak partikel dalam %s mol?%s", FormatMathNumber(mol), unit),
				Numeric:    ans,
				IsNumeric:  true,
				AnswerText: FormatMathNumber(ans),
			}
		}
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Berapa volume gas (liter) pada STP jika mol = %s?", FormatMathNumber(mol)),
			Numeric:    ans,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(ans),
		}
	case "ph":
		// Asam/basa kuat satu valensi: pH = -log[H+] dengan konsentrasi
		// pangkat sepuluh sederhana supaya jawabannya bulat.
		conc := []float64{0.1, 0.01, 0.001, 0.0001}
		c := conc[rng.Intn(len(conc))]
		ph := -math.Log10(c)
		ph = math.Round(ph*100) / 100
		if rng.Intn(2) == 0 {
			return kimiaProblem{
				Kind:       kind,
				Question:   fmt.Sprintf("Berapa pH larutan asam kuat dengan [H+] = %s M?", FormatMathNumber(c)),
				Numeric:    ph,
				IsNumeric:  true,
				AnswerText: FormatMathNumber(ph),
			}
		}
		// Basa kuat: pOH = -log[OH-], pH = 14 - pOH.
		phAns := 14 - ph
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Berapa pH larutan basa kuat dengan [OH-] = %s M?", FormatMathNumber(c)),
			Numeric:    phAns,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(phAns),
		}
	case "encer":
		m1 := kimiaRange(rng, diff, [2]float64{1, 2}, [2]float64{2, 6}, [2]float64{4, 10})
		m1 = math.Round(m1*2) / 2
		v1 := float64(1 + rng.Intn(4))
		v2 := v1 * float64(2+rng.Intn(3))
		ans := m1 * v1 / v2
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Pengenceran: M1 = %s M, V1 = %s mL, V2 = %s mL. Berapa M2?", FormatMathNumber(m1), FormatMathNumber(v1), FormatMathNumber(v2)),
			Numeric:    ans,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(ans),
		}
	default: // persen
		total := kimiaRange(rng, diff, [2]float64{50, 100}, [2]float64{80, 200}, [2]float64{150, 300})
		total = math.Round(total/10) * 10
		pct := float64(5 + rng.Intn(6)*5)
		ans := total * pct / 100
		return kimiaProblem{
			Kind:       kind,
			Question:   fmt.Sprintf("Berapa gram zat terlarut jika %s%% massa dalam %s gram larutan?", FormatMathNumber(pct), FormatMathNumber(total)),
			Numeric:    ans,
			IsNumeric:  true,
			AnswerText: FormatMathNumber(ans),
		}
	}
}

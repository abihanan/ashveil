package commands

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
)

const (
	mathKindAritmetika = "aritmetika"
	mathKindAljabar    = "aljabar"
	mathKindGeometri   = "geometri"
	mathKindPersen     = "persen"
	mathKindKecepatan  = "kecepatan"
	mathKindRataRata   = "rata-rata"
	mathKindPecahan    = "pecahan"
)

type kuismathState struct {
	question   string
	answer     float64
	answerText string
	kind       string
	upd        time.Time
}

func (s *kuismathState) updatedAt() time.Time { return s.upd }

type mathProblem struct {
	Kind     string
	Question string
	Answer   float64
}

var mathKinds = []string{
	mathKindAritmetika,
	mathKindAljabar,
	mathKindGeometri,
	mathKindPersen,
	mathKindKecepatan,
	mathKindRataRata,
	mathKindPecahan,
	mathKindPangkat,
	mathKindDeret,
	mathKindPerbandingan,
	mathKindFPBKPK,
	mathKindSuhu,
}

// FormatMathNumber menampilkan angka jawaban tanpa nol berlebih dan tanpa
// artefak pembulatan floating point.
func FormatMathNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	rounded := math.Round(v*1e6) / 1e6
	if math.Abs(rounded-math.Round(rounded)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(rounded)), 10)
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// ParseMathAnswer membaca jawaban angka bulat atau desimal (koma atau titik).
func ParseMathAnswer(text string) (float64, bool) {
	s := strings.TrimSpace(text)
	s = strings.ReplaceAll(s, ",", ".")
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func newMathProblem(rng *rand.Rand, diff Difficulty) mathProblem {
	if rng.Intn(100) < 35 {
		return pickMathBankProblem(rng, diff)
	}
	kind := mathKinds[rng.Intn(len(mathKinds))]
	switch kind {
	case mathKindAritmetika:
		return mathArithmetic(rng, diff)
	case mathKindAljabar:
		return mathAlgebra(rng, diff)
	case mathKindGeometri:
		return mathGeometry(rng, diff)
	case mathKindPersen:
		return mathPercent(rng, diff)
	case mathKindKecepatan:
		return mathSpeed(rng, diff)
	case mathKindRataRata:
		return mathAverage(rng, diff)
	case mathKindPangkat:
		return mathPowerRoot(rng, diff)
	case mathKindDeret:
		return mathSequence(rng, diff)
	case mathKindPerbandingan:
		return mathRatio(rng, diff)
	case mathKindFPBKPK:
		return mathGCDLCM(rng, diff)
	case mathKindSuhu:
		return mathTemperature(rng, diff)
	default:
		return mathFraction(rng, diff)
	}
}

func randRange(rng *rand.Rand, lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + rng.Intn(hi-lo+1)
}

func mathArithmetic(rng *rand.Rand, diff Difficulty) mathProblem {
	lo, hi := 1, 20
	ops := []string{"+", "-"}
	switch diff {
	case DifficultySedang:
		ops = []string{"+", "-", "x", ":"}
	case DifficultySulit:
		ops = []string{"+", "-", "x", ":"}
		lo, hi = 11, 99
	}
	op := ops[rng.Intn(len(ops))]
	a := randRange(rng, lo, hi)
	b := randRange(rng, lo, hi)
	var answer float64
	switch op {
	case "+":
		answer = float64(a + b)
	case "-":
		if a < b {
			a, b = b, a
		}
		answer = float64(a - b)
	case "x":
		answer = float64(a * b)
	case ":":
		maxFactor := 11
		if diff == DifficultySulit {
			maxFactor = 12
		}
		b = randRange(rng, 2, maxFactor)
		answer = float64(randRange(rng, 2, maxFactor))
		a = b * int(answer)
	}
	return mathProblem{
		Kind:     mathKindAritmetika,
		Question: fmt.Sprintf("Berapa %d %s %d?", a, op, b),
		Answer:   answer,
	}
}

func mathAlgebra(rng *rand.Rand, diff Difficulty) mathProblem {
	switch diff {
	case DifficultyMudah:
		x := randRange(rng, 1, 20)
		a := randRange(rng, 1, 20)
		if rng.Intn(2) == 0 {
			return mathProblem{
				Kind:     mathKindAljabar,
				Question: fmt.Sprintf("Jika x + %d = %d, berapa nilai x?", a, x+a),
				Answer:   float64(x),
			}
		}
		a = randRange(rng, 1, x)
		return mathProblem{
			Kind:     mathKindAljabar,
			Question: fmt.Sprintf("Jika x - %d = %d, berapa nilai x?", a, x-a),
			Answer:   float64(x),
		}
	case DifficultySedang:
		x := randRange(rng, 1, 12)
		a := randRange(rng, 2, 6)
		b := randRange(rng, 1, 20)
		return mathProblem{
			Kind:     mathKindAljabar,
			Question: fmt.Sprintf("Jika %dx + %d = %d, berapa nilai x?", a, b, a*x+b),
			Answer:   float64(x),
		}
	default:
		x := randRange(rng, 2, 15)
		a := randRange(rng, 3, 9)
		b := randRange(rng, 1, 20)
		if rng.Intn(2) == 0 {
			if b >= a*x {
				b = randRange(rng, 1, a*x-1)
			}
			return mathProblem{
				Kind:     mathKindAljabar,
				Question: fmt.Sprintf("Jika %dx - %d = %d, berapa nilai x?", a, b, a*x-b),
				Answer:   float64(x),
			}
		}
		return mathProblem{
			Kind:     mathKindAljabar,
			Question: fmt.Sprintf("Jika %d(x + %d) = %d, berapa nilai x?", a, b, a*(x+b)),
			Answer:   float64(x),
		}
	}
}

func mathGeometry(rng *rand.Rand, diff Difficulty) mathProblem {
	switch diff {
	case DifficultyMudah:
		s := randRange(rng, 2, 12)
		if rng.Intn(2) == 0 {
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Luas persegi dengan sisi %d cm?", s),
				Answer:   float64(s * s),
			}
		}
		return mathProblem{
			Kind:     mathKindGeometri,
			Question: fmt.Sprintf("Keliling persegi dengan sisi %d cm?", s),
			Answer:   float64(4 * s),
		}
	case DifficultySedang:
		switch rng.Intn(3) {
		case 0:
			p := randRange(rng, 2, 20)
			l := randRange(rng, 2, 20)
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Luas persegi panjang dengan panjang %d cm dan lebar %d cm?", p, l),
				Answer:   float64(p * l),
			}
		case 1:
			p := randRange(rng, 2, 20)
			l := randRange(rng, 2, 20)
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Keliling persegi panjang dengan panjang %d cm dan lebar %d cm?", p, l),
				Answer:   float64(2 * (p + l)),
			}
		default:
			base := randRange(rng, 2, 20)
			height := randRange(rng, 2, 20)
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Luas segitiga dengan alas %d cm dan tinggi %d cm?", base, height),
				Answer:   float64(base*height) / 2,
			}
		}
	default:
		switch rng.Intn(3) {
		case 0:
			r := randRange(rng, 1, 4) * 7
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Luas lingkaran dengan jari-jari %d cm (π = 22/7)?", r),
				Answer:   float64(22 * r * r / 7),
			}
		case 1:
			r := randRange(rng, 1, 5) * 7
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Keliling lingkaran dengan jari-jari %d cm (π = 22/7)?", r),
				Answer:   float64(2 * 22 * r / 7),
			}
		default:
			p := randRange(rng, 3, 12)
			l := randRange(rng, 3, 12)
			t := randRange(rng, 3, 12)
			return mathProblem{
				Kind:     mathKindGeometri,
				Question: fmt.Sprintf("Volume balok dengan panjang %d cm, lebar %d cm, dan tinggi %d cm?", p, l, t),
				Answer:   float64(p * l * t),
			}
		}
	}
}

func mathPercent(rng *rand.Rand, diff Difficulty) mathProblem {
	switch diff {
	case DifficultyMudah:
		percent := []int{10, 20, 25, 50}[rng.Intn(4)]
		base := randRange(rng, 1, 20) * 10
		return mathProblem{
			Kind:     mathKindPersen,
			Question: fmt.Sprintf("Berapa %d%% dari %d?", percent, base),
			Answer:   float64(base*percent) / 100,
		}
	case DifficultySedang:
		price := randRange(rng, 2, 20) * 5000
		discount := []int{10, 15, 20, 25, 30, 50}[rng.Intn(6)]
		return mathProblem{
			Kind:     mathKindPersen,
			Question: fmt.Sprintf("Harga Rp%d didiskon %d%%. Berapa harga setelah diskon?", price, discount),
			Answer:   float64(price * (100 - discount) / 100),
		}
	default:
		price := randRange(rng, 2, 20) * 10000
		discount := []int{10, 20, 25, 30}[rng.Intn(4)]
		tax := []int{5, 10, 11, 12, 15}[rng.Intn(5)]
		afterDiscount := price * (100 - discount) / 100
		return mathProblem{
			Kind:     mathKindPersen,
			Question: fmt.Sprintf("Harga Rp%d didiskon %d%%, lalu dikenakan pajak %d%% dari harga setelah diskon. Berapa harga akhirnya?", price, discount, tax),
			Answer:   float64(afterDiscount * (100 + tax) / 100),
		}
	}
}

func mathSpeed(rng *rand.Rand, diff Difficulty) mathProblem {
	switch diff {
	case DifficultyMudah:
		speed := randRange(rng, 2, 10)
		hours := randRange(rng, 1, 5)
		return mathProblem{
			Kind:     mathKindKecepatan,
			Question: fmt.Sprintf("Kamu menempuh %d km dalam %d jam. Berapa kecepatanmu (km/jam)?", speed*hours, hours),
			Answer:   float64(speed),
		}
	case DifficultySedang:
		speed := randRange(rng, 2, 12) * 10
		hours := randRange(rng, 1, 6)
		if rng.Intn(2) == 0 {
			return mathProblem{
				Kind:     mathKindKecepatan,
				Question: fmt.Sprintf("Sebuah kendaraan menempuh %d km dalam %d jam. Berapa kecepatannya (km/jam)?", speed*hours, hours),
				Answer:   float64(speed),
			}
		}
		return mathProblem{
			Kind:     mathKindKecepatan,
			Question: fmt.Sprintf("Sebuah kendaraan melaju %d km/jam selama %d jam. Berapa jarak yang ditempuh (km)?", speed, hours),
			Answer:   float64(speed * hours),
		}
	default:
		pairs := [][2]int{
			{40, 15}, {60, 15}, {80, 15},
			{30, 20}, {60, 20}, {90, 20},
			{40, 45}, {60, 45}, {80, 45},
			{40, 30}, {60, 30}, {80, 30}, {90, 30},
			{60, 60}, {90, 60},
		}
		pair := pairs[rng.Intn(len(pairs))]
		speed, minutes := pair[0], pair[1]
		distance := speed * minutes / 60
		return mathProblem{
			Kind:     mathKindKecepatan,
			Question: fmt.Sprintf("Sebuah mobil menempuh %d km dalam %d menit. Berapa kecepatannya (km/jam)?", distance, minutes),
			Answer:   float64(speed),
		}
	}
}

func averageNumbers(rng *rand.Rand, count, lo, hi int) []int {
	nums := make([]int, count)
	sum := 0
	for i := 0; i < count-1; i++ {
		nums[i] = randRange(rng, lo, hi)
		sum += nums[i]
	}
	last := randRange(rng, lo, hi)
	if rem := (sum + last) % count; rem != 0 {
		last += count - rem
	}
	if last > hi {
		last -= count
	}
	if last < lo {
		last += count
	}
	nums[count-1] = last
	return nums
}

func joinInts(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func mathAverage(rng *rand.Rand, diff Difficulty) mathProblem {
	switch diff {
	case DifficultyMudah:
		nums := averageNumbers(rng, 3, 1, 12)
		sum := 0
		for _, n := range nums {
			sum += n
		}
		return mathProblem{
			Kind:     mathKindRataRata,
			Question: fmt.Sprintf("Berapa rata-rata dari %s?", joinInts(nums)),
			Answer:   float64(sum / 3),
		}
	case DifficultySedang:
		count := randRange(rng, 4, 5)
		nums := averageNumbers(rng, count, 5, 30)
		sum := 0
		for _, n := range nums {
			sum += n
		}
		return mathProblem{
			Kind:     mathKindRataRata,
			Question: fmt.Sprintf("Berapa rata-rata dari %s?", joinInts(nums)),
			Answer:   float64(sum / count),
		}
	default:
		avg := randRange(rng, 10, 30)
		a := randRange(rng, 5, avg)
		b := randRange(rng, 5, avg)
		c := randRange(rng, 5, avg)
		fourth := avg*4 - (a + b + c)
		return mathProblem{
			Kind:     mathKindRataRata,
			Question: fmt.Sprintf("Rata-rata dari 4 angka adalah %d. Tiga di antaranya %d, %d, dan %d. Berapa angka keempat?", avg, a, b, c),
			Answer:   float64(fourth),
		}
	}
}

func mathFraction(rng *rand.Rand, diff Difficulty) mathProblem {
	dens := []int{2, 4, 5, 10}
	switch diff {
	case DifficultyMudah:
		den := dens[rng.Intn(len(dens))]
		a := randRange(rng, 1, den-1)
		b := randRange(rng, 1, den-1)
		if rng.Intn(2) == 0 {
			return mathProblem{
				Kind:     mathKindPecahan,
				Question: fmt.Sprintf("Berapa %d/%d + %d/%d? (tulis desimal)", a, den, b, den),
				Answer:   float64(a+b) / float64(den),
			}
		}
		if a < b {
			a, b = b, a
		}
		return mathProblem{
			Kind:     mathKindPecahan,
			Question: fmt.Sprintf("Berapa %d/%d - %d/%d? (tulis desimal)", a, den, b, den),
			Answer:   float64(a-b) / float64(den),
		}
	case DifficultySedang:
		den1 := dens[rng.Intn(len(dens))]
		den2 := dens[rng.Intn(len(dens))]
		a := randRange(rng, 1, den1-1)
		c := randRange(rng, 1, den2-1)
		if rng.Intn(2) == 0 {
			return mathProblem{
				Kind:     mathKindPecahan,
				Question: fmt.Sprintf("Berapa %d/%d + %d/%d? (tulis desimal)", a, den1, c, den2),
				Answer:   float64(a)/float64(den1) + float64(c)/float64(den2),
			}
		}
		if a*den2 < c*den1 {
			a, den1, c, den2 = c, den2, a, den1
		}
		return mathProblem{
			Kind:     mathKindPecahan,
			Question: fmt.Sprintf("Berapa %d/%d - %d/%d? (tulis desimal)", a, den1, c, den2),
			Answer:   float64(a)/float64(den1) - float64(c)/float64(den2),
		}
	default:
		den1 := dens[rng.Intn(len(dens))]
		den2 := dens[rng.Intn(len(dens))]
		a := randRange(rng, 1, den1-1)
		if rng.Intn(2) == 0 {
			c := randRange(rng, 1, den2-1)
			return mathProblem{
				Kind:     mathKindPecahan,
				Question: fmt.Sprintf("Berapa %d/%d x %d/%d? (tulis desimal)", a, den1, c, den2),
				Answer:   (float64(a) / float64(den1)) * (float64(c) / float64(den2)),
			}
		}
		// Pembilang pembagi dibatasi 1, 2, atau 4 supaya hasil desimalnya berhenti.
		choices := []int{1, 2, 4}
		c := choices[rng.Intn(len(choices))]
		if c >= den2 {
			c = 1
		}
		return mathProblem{
			Kind:     mathKindPecahan,
			Question: fmt.Sprintf("Berapa %d/%d : %d/%d? (tulis desimal)", a, den1, c, den2),
			Answer:   (float64(a) / float64(den1)) / (float64(c) / float64(den2)),
		}
	}
}

// StartKuismathDiff memulai soal matematika per level; jenis soal mencakup
// aritmetika, aljabar, geometri, persen, kecepatan, rata-rata, dan pecahan.
func (g *GameManager) StartKuismathDiff(key string, diff Difficulty, stake int64) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	p := newMathProblem(g.rng, diff)
	g.states[key] = &kuismathState{
		question:   p.Question,
		answer:     p.Answer,
		answerText: FormatMathNumber(p.Answer),
		kind:       p.Kind,
		upd:        g.now(),
	}
	g.setRewardLocked(key, diff, stake)
	if diff == DifficultySedang {
		return "🧮 " + p.Question
	}
	return fmt.Sprintf("🧮 %s (%s)", p.Question, diff)
}

// AnswerKuismath menjawab soal dengan angka bulat (kompatibilitas pemanggil lama).
func (g *GameManager) AnswerKuismath(key string, answer int) (string, bool, bool) {
	return g.AnswerKuismathText(key, strconv.Itoa(answer))
}

// AnswerKuismathText menjawab soal dengan angka bulat atau desimal.
func (g *GameManager) AnswerKuismathText(key, text string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*kuismathState)
	if !ok {
		return "Belum ada soal. Mulai dengan .kuismath", true, false
	}
	value, valid := ParseMathAnswer(text)
	if !valid {
		return "Jawaban harus berupa angka (bulat atau desimal).", true, false
	}
	delete(g.states, key)
	if math.Abs(value-s.answer) <= 1e-6 {
		return "🎉 Benar!", true, true
	}
	return fmt.Sprintf("Salah. Jawabannya %s.", s.answerText), true, false
}

package commands

import (
	"fmt"
	"math/rand"
)

const (
	mathKindPangkat      = "pangkat"
	mathKindDeret        = "deret"
	mathKindPerbandingan = "perbandingan"
	mathKindFPBKPK       = "fpb-kpk"
	mathKindSuhu         = "suhu"
)

type mathBankEntry struct {
	Question string
	Answer   float64
	Level    Difficulty
}

var mathWordBank = []mathBankEntry{
	// Mudah (18)
	{"Berapa hasil dari 12^2?", 144, DifficultyMudah},
	{"Berapa akar kuadrat dari 196?", 14, DifficultyMudah},
	{"Sebuah persegi memiliki sisi 9 cm. Berapa luasnya (cm^2)?", 81, DifficultyMudah},
	{"Keliling persegi panjang dengan panjang 12 cm dan lebar 8 cm adalah?", 40, DifficultyMudah},
	{"Harga buku Rp40.000 didiskon 25%. Berapa ribu rupiah harga setelah diskon?", 30, DifficultyMudah},
	{"Berapa 15% dari 200?", 30, DifficultyMudah},
	{"Jika 3x = 27, berapa nilai x?", 9, DifficultyMudah},
	{"Jumlah sudut dalam segitiga adalah berapa derajat?", 180, DifficultyMudah},
	{"Berapa hasil dari 2^5?", 32, DifficultyMudah},
	{"KPK dari 6 dan 8 adalah?", 24, DifficultyMudah},
	{"FPB dari 18 dan 24 adalah?", 6, DifficultyMudah},
	{"2,5 jam sama dengan berapa menit?", 150, DifficultyMudah},
	{"Sebuah toko menjual 4 pensil seharga Rp12.000. Berapa ribu harga 7 pensil?", 21, DifficultyMudah},
	{"Rata-rata dari 10, 20, dan 30 adalah?", 20, DifficultyMudah},
	{"Berapa hasil dari (15 + 5) x 3 - 10?", 50, DifficultyMudah},
	{"Suhu 25 derajat Celsius sama dengan berapa derajat Kelvin?", 298, DifficultyMudah},
	{"Sebuah kubus memiliki rusuk 4 cm. Berapa volumenya (cm^3)?", 64, DifficultyMudah},
	{"Jika sebuah dadu dilempar, ada berapa sisi angka genap?", 3, DifficultyMudah},

	// Sedang (20)
	{"Suku ke-10 dari barisan aritmetika 3, 7, 11, 15, ... adalah?", 39, DifficultySedang},
	{"Berapa hasil dari 3^4 - 2^5?", 49, DifficultySedang},
	{"Sebuah segitiga siku-siku memiliki sisi siku 6 cm dan 8 cm. Berapa sisi miringnya (cm)?", 10, DifficultySedang},
	{"Jika 2x + 5 = 19, berapa nilai x?", 7, DifficultySedang},
	{"Sebuah mobil melaju 80 km/jam selama 2,5 jam. Berapa km jaraknya?", 200, DifficultySedang},
	{"Berapa banyak himpunan bagian dari himpunan {1, 2, 3, 4}?", 16, DifficultySedang},
	{"Nilai dari log2(64) adalah?", 6, DifficultySedang},
	{"Sebuah lingkaran berjari-jari 7 cm (pi = 22/7). Berapa kelilingnya (cm)?", 44, DifficultySedang},
	{"Jika perbandingan uang A : B = 3 : 5 dan totalnya 160, berapa uang B?", 100, DifficultySedang},
	{"Harga barang naik dari 50 menjadi 65. Berapa persen kenaikannya?", 30, DifficultySedang},
	{"Berapa nilai 5! (5 faktorial)?", 120, DifficultySedang},
	{"Suku ke-6 dari barisan geometri 2, 6, 18, ... adalah?", 486, DifficultySedang},
	{"Sebuah balok berukuran 5 x 4 x 3 cm. Berapa luas permukaannya (cm^2)?", 94, DifficultySedang},
	{"Jika f(x) = 3x^2 - 2, berapa nilai f(4)?", 46, DifficultySedang},
	{"KPK dari 12, 15, dan 20 adalah?", 60, DifficultySedang},
	{"FPB dari 36 dan 48 adalah?", 12, DifficultySedang},
	{"Suhu 68 derajat Fahrenheit sama dengan berapa derajat Celsius?", 20, DifficultySedang},
	{"Median dari data 4, 9, 2, 7, 11 adalah?", 7, DifficultySedang},
	{"Pekerjaan selesai dalam 12 hari oleh 4 orang. Berapa hari jika dikerjakan 6 orang?", 8, DifficultySedang},
	{"Berapa hasil dari sqrt(225) + sqrt(169)?", 28, DifficultySedang},

	// Sulit (17)
	{"Jumlah 10 suku pertama deret aritmetika 2 + 5 + 8 + ... adalah?", 155, DifficultySulit},
	{"Akar-akar x^2 - 7x + 12 = 0 adalah p dan q. Berapa nilai p^2 + q^2?", 25, DifficultySulit},
	{"Berapa banyak cara memilih 3 orang dari 6 orang (kombinasi C(6,3))?", 20, DifficultySulit},
	{"Jika 2^(x+1) = 128, berapa nilai x?", 6, DifficultySulit},
	{"Sebuah kerucut berjari-jari 7 cm dan tinggi 12 cm (pi = 22/7). Berapa volumenya (cm^3)?", 616, DifficultySulit},
	{"Nilai dari log10(1000) + log3(81) adalah?", 7, DifficultySulit},
	{"Gradien garis yang melalui titik (2, 3) dan (6, 15) adalah?", 3, DifficultySulit},
	{"Tabungan Rp1.000.000 berbunga majemuk 10%/tahun. Setelah 2 tahun jadi berapa ribu?", 1210, DifficultySulit},
	{"Jika x + y = 14 dan x - y = 4, berapa nilai x * y?", 45, DifficultySulit},
	{"Determinan matriks [[5, 3], [2, 4]] adalah?", 14, DifficultySulit},
	{"Jumlah tak hingga deret geometri 16 + 8 + 4 + 2 + ... adalah?", 32, DifficultySulit},
	{"Sebuah segitiga siku-siku memiliki sisi siku 5 cm dan 12 cm. Berapa kelilingnya (cm)?", 30, DifficultySulit},
	{"Berapa banyak permutasi 4 huruf berbeda (4!)?", 24, DifficultySulit},
	{"Turunan f(x) = x^3 + 2x^2 di x = 3 adalah f'(3). Berapa nilainya?", 39, DifficultySulit},
	{"Integral tentu 0 sampai 4 dari 2x dx adalah?", 16, DifficultySulit},
	{"Nilai dari sin(30°) + cos(60°) adalah?", 1, DifficultySulit},
	{"Jika log5(x) = 3, berapa nilai x?", 125, DifficultySulit},
}

func pickMathBankProblem(rng *rand.Rand, diff Difficulty) mathProblem {
	var pool []mathBankEntry
	for _, e := range mathWordBank {
		if e.Level == diff {
			pool = append(pool, e)
		}
	}
	if len(pool) == 0 {
		pool = mathWordBank
	}
	picked := pool[rng.Intn(len(pool))]
	return mathProblem{
		Kind:     "bank",
		Question: picked.Question,
		Answer:   picked.Answer,
	}
}

func mathPowerRoot(rng *rand.Rand, diff Difficulty) mathProblem {
	if rng.Intn(2) == 0 {
		base := randRange(rng, 2, 12)
		exp := 2
		if diff == DifficultySulit {
			base = randRange(rng, 2, 6)
			exp = randRange(rng, 3, 4)
		} else if diff == DifficultySedang {
			base = randRange(rng, 5, 18)
		}
		ans := 1
		for i := 0; i < exp; i++ {
			ans *= base
		}
		return mathProblem{
			Kind:     mathKindPangkat,
			Question: fmt.Sprintf("Berapa hasil dari %d^%d?", base, exp),
			Answer:   float64(ans),
		}
	}
	root := randRange(rng, 3, 15)
	if diff == DifficultySulit {
		root = randRange(rng, 12, 30)
	}
	return mathProblem{
		Kind:     mathKindPangkat,
		Question: fmt.Sprintf("Berapa akar kuadrat dari %d?", root*root),
		Answer:   float64(root),
	}
}

func mathSequence(rng *rand.Rand, diff Difficulty) mathProblem {
	a1 := randRange(rng, 2, 10)
	d := randRange(rng, 2, 7)
	n := randRange(rng, 5, 8)
	if diff == DifficultySulit {
		n = randRange(rng, 9, 15)
		d = randRange(rng, 3, 12)
	}
	ans := a1 + (n-1)*d
	return mathProblem{
		Kind:     mathKindDeret,
		Question: fmt.Sprintf("Suku ke-%d dari barisan aritmetika %d, %d, %d, ... adalah?", n, a1, a1+d, a1+2*d),
		Answer:   float64(ans),
	}
}

func mathRatio(rng *rand.Rand, diff Difficulty) mathProblem {
	a := randRange(rng, 2, 5)
	b := randRange(rng, 3, 7)
	if a == b {
		b++
	}
	mult := randRange(rng, 4, 15)
	if diff == DifficultySulit {
		mult = randRange(rng, 10, 30)
	}
	total := (a + b) * mult
	return mathProblem{
		Kind:     mathKindPerbandingan,
		Question: fmt.Sprintf("Perbandingan A : B = %d : %d. Jika A + B = %d, berapa nilai B?", a, b, total),
		Answer:   float64(b * mult),
	}
}

func gcdInt(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func mathGCDLCM(rng *rand.Rand, diff Difficulty) mathProblem {
	g := randRange(rng, 2, 6)
	if diff == DifficultySulit {
		g = randRange(rng, 4, 12)
	}
	x := g * randRange(rng, 2, 5)
	y := g * randRange(rng, 3, 7)
	if x == y {
		y += g
	}
	if rng.Intn(2) == 0 {
		return mathProblem{
			Kind:     mathKindFPBKPK,
			Question: fmt.Sprintf("Berapa FPB dari %d dan %d?", x, y),
			Answer:   float64(gcdInt(x, y)),
		}
	}
	lcm := (x / gcdInt(x, y)) * y
	return mathProblem{
		Kind:     mathKindFPBKPK,
		Question: fmt.Sprintf("Berapa KPK dari %d dan %d?", x, y),
		Answer:   float64(lcm),
	}
}

func mathTemperature(rng *rand.Rand, diff Difficulty) mathProblem {
	c := randRange(rng, 1, 12) * 5
	if diff == DifficultySulit {
		c = randRange(rng, 5, 25) * 5
	}
	if rng.Intn(2) == 0 {
		return mathProblem{
			Kind:     mathKindSuhu,
			Question: fmt.Sprintf("%d°C sama dengan berapa °F? (rumus: C x 9/5 + 32)", c),
			Answer:   float64(c*9/5 + 32),
		}
	}
	return mathProblem{
		Kind:     mathKindSuhu,
		Question: fmt.Sprintf("%d°C sama dengan berapa Kelvin?", c),
		Answer:   float64(c + 273),
	}
}

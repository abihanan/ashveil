package commands

import (
	"fmt"
	"math/rand"
)

type kimiaElement struct {
	name   string
	symbol string
}

// Unsur umum; daftar ini menggantikan bank tebakkimia lama untuk soal konsep.
var kimiaElements = []kimiaElement{
	{"Hidrogen", "H"}, {"Helium", "He"}, {"Litium", "Li"}, {"Karbon", "C"},
	{"Nitrogen", "N"}, {"Oksigen", "O"}, {"Fluor", "F"}, {"Natrium", "Na"},
	{"Magnesium", "Mg"}, {"Aluminium", "Al"}, {"Silikon", "Si"}, {"Fosfor", "P"},
	{"Belerang", "S"}, {"Klor", "Cl"}, {"Kalium", "K"}, {"Kalsium", "Ca"},
	{"Besi", "Fe"}, {"Tembaga", "Cu"}, {"Seng", "Zn"}, {"Perak", "Ag"},
	{"Emas", "Au"}, {"Raksa", "Hg"}, {"Iodin", "I"}, {"Barium", "Ba"},
	{"Timah", "Sn"}, {"Timbal", "Pb"}, {"Krom", "Cr"}, {"Mangan", "Mn"},
	{"Nikel", "Ni"}, {"Kobalt", "Co"}, {"Argon", "Ar"}, {"Neon", "Ne"},
}

type kimiaConceptEntry struct {
	question string
	answer   string
	wrong    []string
	level    Difficulty // kosong = semua level
}

var kimiaConceptBank = []kimiaConceptEntry{
	// Rumus senyawa umum.
	{"Rumus kimia air adalah?", "H2O", []string{"CO2", "H2O2", "O2"}, DifficultyMudah},
	{"Rumus kimia garam dapur adalah?", "NaCl", []string{"KCl", "NaOH", "HCl"}, DifficultyMudah},
	{"Rumus kimia glukosa adalah?", "C6H12O6", []string{"C6H12O5", "CH4", "C12H22O11"}, DifficultySedang},
	{"Rumus kimia karbon dioksida adalah?", "CO2", []string{"CO", "O2", "C2O"}, DifficultyMudah},
	{"Senyawa H2SO4 dikenal sebagai asam?", "Sulfat", []string{"Klorida", "Nitrat", "Asetat"}, DifficultySedang},
	// Ikatan.
	{"Ikatan antara Na dan Cl dalam NaCl adalah ikatan?", "Ionik", []string{"Kovalen", "Logam", "Hidrogen"}, DifficultySedang},
	{"Ikatan antara dua atom oksigen dalam O2 adalah ikatan?", "Kovalen", []string{"Ionik", "Logam", "Koordinasi"}, DifficultySedang},
	{"Ikatan yang terjadi di antara atom logam adalah ikatan?", "Logam", []string{"Ionik", "Kovalen polar", "Hidrogen"}, DifficultySulit},
	// Asam-basa.
	{"HCl dalam air bersifat?", "Asam", []string{"Basa", "Netral", "Garam"}, DifficultyMudah},
	{"NaOH dalam air bersifat?", "Basa", []string{"Asam", "Netral", "Oksida"}, DifficultyMudah},
	{"Zat dengan pH 3 bersifat?", "Asam", []string{"Basa kuat", "Netral", "Basa lemah"}, DifficultyMudah},
	{"Indikator lakmus biru berubah merah jika dicelupkan ke larutan?", "Asam", []string{"Basa", "Garam netral", "Air murni"}, DifficultySedang},
	// Reaksi.
	{"Reaksi 2H2 + O2 -> 2H2O termasuk reaksi?", "Pembentukan", []string{"Penguraian", "Pertukaran", "Netralisasi"}, DifficultySulit},
	{"Reaksi asam + basa menghasilkan garam + air disebut reaksi?", "Netralisasi", []string{"Pembakaran", "Penguraian", "Redoks"}, DifficultySedang},
	{"Reaksi pembakaran sempurna metana menghasilkan CO2 dan?", "H2O", []string{"CO", "H2", "O2"}, DifficultySedang},
	// Bilangan oksidasi.
	{"Bilangan oksidasi oksigen dalam H2O adalah?", "-2", []string{"-1", "+2", "0"}, DifficultySulit},
	{"Bilangan oksidasi H dalam senyawa umumnya adalah?", "+1", []string{"-1", "+2", "0"}, DifficultySedang},
	{"Bilangan oksidasi Na dalam NaCl adalah?", "+1", []string{"-1", "+2", "0"}, DifficultySedang},
	// Konfigurasi elektron.
	{"Konfigurasi elektron atom Na (nomor atom 11) pada kulit terluar berisi?", "1 elektron", []string{"2 elektron", "3 elektron", "8 elektron"}, DifficultySulit},
	{"Jumlah elektron atom karbon (nomor atom 6) adalah?", "6", []string{"4", "8", "12"}, DifficultyMudah},
	// Sifat unsur/golongan.
	{"Unsur gas mulia yang paling ringan adalah?", "Helium", []string{"Neon", "Argon", "Hidrogen"}, DifficultySedang},
	{"Unsur terbanyak di atmosfer Bumi adalah?", "Nitrogen", []string{"Oksigen", "Karbon dioksida", "Argon"}, DifficultySedang},
	{"Logam cair pada suhu ruang adalah?", "Raksa", []string{"Besi", "Tembaga", "Emas"}, DifficultySedang},
	{"Unsur penghantar listrik terbaik di rumah tangga umumnya adalah?", "Tembaga", []string{"Besi", "Aluminium murni", "Seng"}, DifficultySedang},
}

func kimiaShuffledOptions(rng *rand.Rand, answer string, wrong []string) ([]string, int) {
	opts := append([]string{answer}, wrong...)
	rng.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
	idx := -1
	for i, o := range opts {
		if o == answer {
			idx = i
			break
		}
	}
	return opts, idx
}

func newKimiaConceptProblem(rng *rand.Rand, diff Difficulty) kimiaProblem {
	// Seperempat soal konsep memakai unsur (pengganti tebakkimia).
	if rng.Intn(4) == 0 {
		e := kimiaElements[rng.Intn(len(kimiaElements))]
		if rng.Intn(2) == 0 {
			wrong := pickKimiaWrongSymbols(rng, e.symbol)
			opts, idx := kimiaShuffledOptions(rng, e.symbol, wrong)
			return kimiaProblem{
				Kind:       "unsur-simbol",
				Question:   fmt.Sprintf("Lambang unsur %s adalah?", e.name),
				Options:    opts,
				AnswerIdx:  idx,
				AnswerText: e.symbol,
			}
		}
		wrong := pickKimiaWrongNames(rng, e.name)
		opts, idx := kimiaShuffledOptions(rng, e.name, wrong)
		return kimiaProblem{
			Kind:       "unsur-nama",
			Question:   fmt.Sprintf("Unsur dengan lambang %s adalah?", e.symbol),
			Options:    opts,
			AnswerIdx:  idx,
			AnswerText: e.name,
		}
	}
	var pool []kimiaConceptEntry
	for _, e := range kimiaConceptBank {
		if e.level == "" || e.level == diff {
			pool = append(pool, e)
		}
	}
	if len(pool) == 0 {
		pool = kimiaConceptBank
	}
	e := pool[rng.Intn(len(pool))]
	opts, idx := kimiaShuffledOptions(rng, e.answer, e.wrong)
	return kimiaProblem{
		Kind:       "konsep",
		Question:   e.question,
		Options:    opts,
		AnswerIdx:  idx,
		AnswerText: e.answer,
	}
}

func pickKimiaWrongSymbols(rng *rand.Rand, answer string) []string {
	var out []string
	seen := map[string]bool{answer: true}
	for len(out) < 3 {
		e := kimiaElements[rng.Intn(len(kimiaElements))]
		if seen[e.symbol] {
			continue
		}
		seen[e.symbol] = true
		out = append(out, e.symbol)
	}
	return out
}

func pickKimiaWrongNames(rng *rand.Rand, answer string) []string {
	var out []string
	seen := map[string]bool{answer: true}
	for len(out) < 3 {
		e := kimiaElements[rng.Intn(len(kimiaElements))]
		if seen[e.name] {
			continue
		}
		seen[e.name] = true
		out = append(out, e.name)
	}
	return out
}

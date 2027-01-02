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
	// Tambahan senyawa & tata nama.
	{"Rumus kimia amonia adalah?", "NH3", []string{"NH4", "NO3", "N2H4"}, DifficultyMudah},
	{"Rumus kimia metana (komponen utama gas alam) adalah?", "CH4", []string{"C2H6", "CH3OH", "CO"}, DifficultyMudah},
	{"Rumus kimia asam cuka (asam asetat) adalah?", "CH3COOH", []string{"HCOOH", "C2H5OH", "H2CO3"}, DifficultySedang},
	{"Nama senyawa Fe2O3 adalah?", "Besi(III) oksida", []string{"Besi(II) oksida", "Feri hidroksida", "Ferro sulfida"}, DifficultySulit},
	{"Senyawa CaCO3 merupakan komponen utama?", "Batu kapur", []string{"Garam dapur", "Gula pasir", "Amonia"}, DifficultyMudah},
	{"Rumus kimia etanol (alkohol) adalah?", "C2H5OH", []string{"CH3OH", "CH3COOH", "C6H6"}, DifficultySedang},
	{"Rumus kimia ozon adalah?", "O3", []string{"O2", "O4", "H2O2"}, DifficultyMudah},
	{"Rumus kimia hidrogen peroksida adalah?", "H2O2", []string{"H2O", "HO2", "OH-"}, DifficultyMudah},
	// Struktur atom & tabel periodik.
	{"Partikel subatom yang bermuatan negatif adalah?", "Elektron", []string{"Proton", "Neutron", "Positron"}, DifficultyMudah},
	{"Partikel subatom yang tidak bermuatan (netral) adalah?", "Neutron", []string{"Proton", "Elektron", "Kation"}, DifficultyMudah},
	{"Nomor atom suatu unsur menunjukkan jumlah?", "Proton", []string{"Neutron", "Nukleon", "Isotop"}, DifficultyMudah},
	{"Atom-atom dengan nomor atom sama tetapi nomor massa berbeda disebut?", "Isotop", []string{"Isobar", "Isoton", "Isomer"}, DifficultySedang},
	{"Golongan VIIA pada tabel periodik dikenal sebagai golongan?", "Halogen", []string{"Alkali", "Gas mulia", "Kalkogen"}, DifficultySedang},
	{"Golongan IA (selain H) pada tabel periodik disebut logam?", "Alkali", []string{"Alkali tanah", "Transisi", "Lantanida"}, DifficultySedang},
	{"Unsur dengan keelektronegatifan paling tinggi di tabel periodik adalah?", "Fluor", []string{"Oksigen", "Klor", "Neon"}, DifficultySulit},
	{"Orbital s dapat menampung maksimal berapa elektron?", "2 elektron", []string{"6 elektron", "10 elektron", "14 elektron"}, DifficultySedang},
	{"Orbital p dapat menampung maksimal berapa elektron?", "6 elektron", []string{"2 elektron", "10 elektron", "14 elektron"}, DifficultySedang},
	{"Orbital d dapat menampung maksimal berapa elektron?", "10 elektron", []string{"6 elektron", "14 elektron", "8 elektron"}, DifficultySulit},
	// Ikatan, bentuk molekul, & gaya antarmolekul.
	{"Bentuk molekul CH4 menurut teori VSEPR adalah?", "Tetrahedral", []string{"Linear", "Trigonal planar", "Oktahedral"}, DifficultySulit},
	{"Bentuk molekul CO2 adalah?", "Linear", []string{"Bengkok (V)", "Tetrahedral", "Piramida trigonal"}, DifficultySulit},
	{"Gaya antarmolekul yang paling kuat di antara air (H2O) adalah?", "Ikatan hidrogen", []string{"Gaya London", "Dipol sesaat", "Ikatan logam"}, DifficultySedang},
	{"Senyawa yang terbentuk dari unsur nonlogam dan nonlogam umumnya berikatan?", "Kovalen", []string{"Ionik", "Logam", "Elektrostatis"}, DifficultyMudah},
	// Termokimia, laju reaksi, & kesetimbangan.
	{"Reaksi kimia yang melepaskan kalor ke lingkungan disebut reaksi?", "Eksoterm", []string{"Endoterm", "Isoterm", "Adiabatik"}, DifficultyMudah},
	{"Zat yang mempercepat laju reaksi tanpa ikut bereaksi secara permanen disebut?", "Katalis", []string{"Inhibitor", "Reaktan", "Solven"}, DifficultyMudah},
	{"Katalis mempercepat reaksi dengan cara?", "Menurunkan energi aktivasi", []string{"Menaikkan entalpi", "Mengubah suhu", "Menambah massa produk"}, DifficultySulit},
	{"Asas pergeseran kesetimbangan kimia dikemukakan oleh?", "Le Chatelier", []string{"Lavoisier", "Avogadro", "Dalton"}, DifficultySedang},
	// Redoks & elektrokimia.
	{"Dalam reaksi redoks, peristiwa pelepasan elektron disebut?", "Oksidasi", []string{"Reduksi", "Netralisasi", "Hidrolisis"}, DifficultySedang},
	{"Dalam sel volta, elektroda tempat terjadinya reaksi reduksi adalah?", "Katoda", []string{"Anoda", "Jembatan garam", "Elektrolit"}, DifficultySulit},
	{"Bilangan oksidasi unsur bebas (seperti Fe, O2, Cl2) adalah?", "0", []string{"+1", "-1", "+2"}, DifficultySedang},
	{"Peristiwa perkaratan besi (Fe) merupakan contoh reaksi?", "Oksidasi", []string{"Polimerisasi", "Saponifikasi", "Sublimasi"}, DifficultyMudah},
	// Larutan, koligatif, & kimia organik.
	{"Larutan dengan pH = 7 pada suhu 25°C bersifat?", "Netral", []string{"Asam kuat", "Basa lemah", "Penyangga"}, DifficultyMudah},
	{"Larutan yang dapat mempertahankan pH saat ditambah sedikit asam/basa disebut?", "Larutan penyangga (buffer)", []string{"Larutan jenuh", "Larutan elektrolit", "Koloid"}, DifficultySedang},
	{"Hidrokarbon jenuh dengan ikatan tunggal seluruhnya disebut?", "Alkana", []string{"Alkena", "Alkuna", "Aromatik"}, DifficultySedang},
	{"Gugus fungsi -OH merupakan ciri khas golongan senyawa?", "Alkohol", []string{"Aldehida", "Keton", "Ester"}, DifficultySedang},
	{"Hukum kekekalan massa dalam reaksi kimia dikemukakan oleh?", "Antoine Lavoisier", []string{"John Dalton", "Niels Bohr", "Dmitri Mendeleev"}, DifficultySedang},
	{"Tetapan Avogadro bernilai sekitar?", "6,02 x 10^23", []string{"3,14 x 10^23", "9,80 x 10^22", "1,60 x 10^19"}, DifficultySulit},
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

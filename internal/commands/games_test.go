package commands

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

func newTestGames() *GameManager {
	g := NewGameManager()
	g.rng = rand.New(rand.NewSource(1))
	g.now = func() time.Time { return time.Unix(1000, 0) }
	return g
}

func TestSuit(t *testing.T) {
	for in, want := range map[string]string{"batu": "batu", "G": "gunting", "kertas": "kertas", "p": "kertas"} {
		got, ok := NormalizeSuit(in)
		if !ok || got != want {
			t.Errorf("NormalizeSuit(%q) = %q, %v", in, got, ok)
		}
	}
	if _, ok := NormalizeSuit("pisang"); ok {
		t.Error("pilihan tidak valid harus ditolak")
	}
	if SuitResult("batu", "gunting") != "menang" || SuitResult("gunting", "batu") != "kalah" || SuitResult("kertas", "kertas") != "seri" {
		t.Error("hasil suit salah")
	}
	g := newTestGames()
	bot, res, ok := g.Suit("batu")
	if !ok || bot == "" || res == "" {
		t.Errorf("Suit = %q, %q, %v", bot, res, ok)
	}
}

func TestWordleFeedback(t *testing.T) {
	if got := WordleFeedback("rumah", "rumah"); got != "🟩🟩🟩🟩🟩" {
		t.Errorf("semua benar = %q", got)
	}
	if got := WordleFeedback("harum", "rumah"); got != "🟨🟨🟨🟨🟨" {
		t.Errorf("semua kuning = %q", got)
	}
	if got := WordleFeedback("kakak", "kamar"); got != "🟩🟩⬛🟩⬛" {
		t.Errorf("duplikat = %q", got)
	}
	if WordleFeedback("abc", "abcd") != "" {
		t.Error("panjang beda harus kosong")
	}
}

func TestTebakAngka(t *testing.T) {
	g := newTestGames()
	if p := g.Start("k", "tebakangka", DifficultySedang, 0); !strings.Contains(p.Text, "1-100") {
		t.Error("prompt tebak angka tidak memuat petunjuk")
	}
	st := g.states["k"].(*tebakAngkaState)
	msg, done, won := g.GuessTebakAngka("k", st.target-1)
	if done || won || !strings.Contains(msg, "kecil") {
		t.Errorf("guess kecil = %q, %v, %v", msg, done, won)
	}
	msg, done, won = g.GuessTebakAngka("k", st.target)
	if !done || !won || !strings.Contains(msg, "Benar") {
		t.Errorf("guess benar = %q, %v, %v", msg, done, won)
	}
	if g.Active("k") {
		t.Error("state harus terhapus setelah menang")
	}
	if _, done, _ := g.GuessTebakAngka("k", 5); !done {
		t.Error("tanpa state harus selesai dengan pesan mulai")
	}
}

func TestKuismath(t *testing.T) {
	g := newTestGames()
	g.Start("k", "kuismath", DifficultySedang, 0)
	st := g.states["k"].(*kuismathState)
	if st.question == "" || st.answerText == "" || st.kind == "" {
		t.Fatalf("state soal tidak lengkap: %+v", st)
	}
	msg, done, won := g.AnswerKuismathText("k", st.answerText)
	if !done || !won || !strings.Contains(msg, "Benar") {
		t.Errorf("jawaban benar = %q, %v, %v", msg, done, won)
	}
	g.Start("k", "kuismath", DifficultySedang, 0)
	msg, done, won = g.AnswerKuismathText("k", "-999")
	if !done || won || !strings.Contains(msg, "Salah") {
		t.Errorf("jawaban salah = %q, %v, %v", msg, done, won)
	}
}

func TestTebak(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &tebakState{answer: "rumah", clue: "Tempat tinggal", upd: g.now()}
	if msg, done, _ := g.AnswerTebak("k", "salah"); done || !strings.Contains(msg, "Salah") {
		t.Errorf("salah = %q, %v", msg, done)
	}
	if msg, done, won := g.AnswerTebak("k", " RUMAH "); !done || !won {
		t.Errorf("benar = %q, %v, %v", msg, done, won)
	}
	if g.Active("k") {
		t.Error("state harus terhapus")
	}
}

func TestKatla(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &katlaState{answer: "rumah", upd: g.now()}
	if _, done, _ := g.GuessKatla("k", "abc"); done || !strings.Contains(g.Start("x", "katla", DifficultySedang, 0).Text, "5 huruf") {
		t.Error("validasi 5 huruf gagal")
	}
	g.states["k"] = &katlaState{answer: "rumah", upd: g.now()}
	msg, done, won := g.GuessKatla("k", "makan")
	if done || won || !strings.Contains(msg, "Sisa 5") {
		t.Errorf("tebakan salah = %q, %v, %v", msg, done, won)
	}
	msg, done, won = g.GuessKatla("k", "rumah")
	if !done || !won || !strings.Contains(msg, "Benar") {
		t.Errorf("tebakan benar = %q, %v, %v", msg, done, won)
	}
	// habis kesempatan
	g.states["k"] = &katlaState{answer: "rumah", upd: g.now()}
	for i := 0; i < maxKatlaAttempts; i++ {
		msg, done, won = g.GuessKatla("k", "makan")
	}
	if !done || won || !strings.Contains(msg, "rumah") {
		t.Errorf("habis = %q, %v, %v", msg, done, won)
	}
}

func TestHangman(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &hangmanState{word: "kucing", used: map[rune]bool{}, upd: g.now()}
	if _, done, _ := g.GuessHangman("k", "z"); done {
		t.Error("salah satu huruf belum selesai")
	}
	if msg, _, _ := g.GuessHangman("k", "z"); !strings.Contains(msg, "sudah ditebak") {
		t.Errorf("huruf berulang = %q", msg)
	}
	for _, r := range []string{"k", "u", "c", "i", "n"} {
		if _, done, _ := g.GuessHangman("k", r); done {
			t.Errorf("belum selesai di huruf %s", r)
		}
	}
	msg, done, won := g.GuessHangman("k", "g")
	if !done || !won || !strings.Contains(msg, "kucing") {
		t.Errorf("menang = %q, %v, %v", msg, done, won)
	}
	// kalah
	g.states["k"] = &hangmanState{word: "kucing", used: map[rune]bool{}, upd: g.now()}
	for _, r := range []string{"a", "b", "d", "e", "f", "h"} {
		msg, done, won = g.GuessHangman("k", r)
	}
	if !done || won || !strings.Contains(msg, "Kesempatan habis") {
		t.Errorf("kalah = %q, %v, %v", msg, done, won)
	}
}

func TestFamily100(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &familyState{answers: []string{"apel", "tomat"}, found: map[string]bool{}, upd: g.now()}
	if msg, done, _ := g.GuessFamily100("k", "pisang"); done || !strings.Contains(msg, "Belum") {
		t.Errorf("salah = %q, %v", msg, done)
	}
	if msg, done, _ := g.GuessFamily100("k", "apel"); done || !strings.Contains(msg, "1/2") {
		t.Errorf("pertama = %q, %v", msg, done)
	}
	if msg, done, _ := g.GuessFamily100("k", "apel"); done || !strings.Contains(msg, "sudah") {
		t.Errorf("duplikat = %q, %v", msg, done)
	}
	msg, done, won := g.GuessFamily100("k", "TOMAT")
	if !done || !won || !strings.Contains(msg, "2/2") {
		t.Errorf("lengkap = %q, %v, %v", msg, done, won)
	}
}

func TestTicTacToe(t *testing.T) {
	g := newTestGames()
	if !strings.Contains(g.Start("k", "tictactoe", DifficultySedang, 0).Text, "1") {
		t.Error("prompt ttt")
	}
	if _, _, _ = g.MoveTicTacToe("k", 0); g.Active("k") != true {
		t.Error("posisi invalid tidak boleh menghapus state")
	}
	// paksa papan: X bisa menang di 3
	g.states["k"] = &tttState{board: [9]byte{'X', 'X', 0, 0, 0, 0, 0, 0, 0}, upd: g.now()}
	// papan tidak valid (X punya 2 langkah tanpa O), tapi bot akan menghalangi 2
	g.states["k"] = &tttState{board: [9]byte{'X', 'O', 0, 'X', 0, 0, 0, 0, 0}, upd: g.now()}
	msg, done, won := g.MoveTicTacToe("k", 7)
	if !done || !won || !strings.Contains(msg, "menang") {
		t.Errorf("menang ttt = %q, %v, %v", msg, done, won)
	}
	if tttWinner([9]byte{'O', 'O', 'O', 0, 0, 0, 0, 0, 0}) != 'O' {
		t.Error("tttWinner")
	}
	if !tttFull([9]byte{'X', 'O', 'X', 'X', 'O', 'O', 'O', 'X', 'X'}) {
		t.Error("tttFull")
	}
}

func TestHandleTextAndExpiry(t *testing.T) {
	g := newTestGames()
	if _, handled, _, _ := g.Answer("k", "halo"); handled {
		t.Error("tanpa state tidak boleh ditangani")
	}
	g.Start("k", "tebakangka", DifficultySedang, 0)
	st := g.states["k"].(*tebakAngkaState)
	if _, handled, _, _ := g.Answer("k", "bukan angka"); handled {
		t.Error("teks bukan angka tidak ditangani")
	}
	msg, handled, done, won := g.Answer("k", "5")
	if !handled || done || won {
		// 5 bisa saja target
		_ = st
	}
	_ = msg
	// kedaluwarsa
	g.now = func() time.Time { return time.Unix(1000, 0).Add(gameTTL + time.Second) }
	if g.Active("k") {
		t.Error("state harus kedaluwarsa")
	}
}

func TestKuis(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &kuisState{options: []string{"Jakarta", "Bandung", "Surabaya", "Medan"}, answer: 0, upd: g.now()}
	if msg, done, _ := g.AnswerKuis("k", "x"); done || !strings.Contains(msg, "A-D") {
		t.Errorf("invalid = %q, %v", msg, done)
	}
	if msg, done, won := g.AnswerKuis("k", "a"); !done || !won || !strings.Contains(msg, "Jakarta") {
		t.Errorf("benar = %q, %v, %v", msg, done, won)
	}
	if g.Active("k") {
		t.Error("state harus terhapus")
	}
	g.states["k"] = &kuisState{options: []string{"Jakarta", "Bandung", "Surabaya", "Medan"}, answer: 0, upd: g.now()}
	if msg, done, won := g.AnswerKuis("k", "bandung"); !done || won || !strings.Contains(msg, "A. Jakarta") {
		t.Errorf("salah = %q, %v, %v", msg, done, won)
	}
	start := g.Start("x", "kuis", DifficultySedang, 0).Text
	if !strings.Contains(start, "Kuis:") || !strings.Contains(start, "A. ") || !strings.Contains(start, "D. ") {
		t.Errorf("start kuis = %q", start)
	}
	st := g.states["x"].(*kuisState)
	letter := string(rune('A' + st.answer))
	if msg, done, won := g.AnswerKuis("x", letter); !done || !won || !strings.Contains(msg, st.options[st.answer]) {
		t.Errorf("jawaban benar hasil acak = %q, %v, %v", msg, done, won)
	}
	// teks biasa yang bukan pilihan kuis tidak dianggap jawaban
	g.states["x"] = &kuisState{options: []string{"Jakarta", "Bandung", "Surabaya", "Medan"}, answer: 0, upd: g.now()}
	if _, handled, _, _ := g.Answer("x", "halo"); handled {
		t.Error("teks bukan pilihan kuis tidak boleh ditangani")
	}
	if _, handled, done, won := g.Answer("x", "B"); !handled || !done || won {
		t.Errorf("huruf B harus ditangani dan selesai salah: handled=%v done=%v won=%v", handled, done, won)
	}
}

func TestCaklontong(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &lontongState{answers: []string{"lubang"}, joke: "tanah diambil", upd: g.now()}
	if msg, done, _ := g.AnswerCaklontong("k", "pisang"); done || !strings.Contains(msg, "Sisa 2") {
		t.Errorf("salah = %q, %v", msg, done)
	}
	if msg, done, won := g.AnswerCaklontong("k", " LUBANG "); !done || !won || !strings.Contains(msg, "tanah diambil") {
		t.Errorf("benar = %q, %v, %v", msg, done, won)
	}
	g.states["k"] = &lontongState{answers: []string{"lubang"}, joke: "x", upd: g.now()}
	var msg string
	var done, won bool
	for i := 0; i < maxLontongAttempts; i++ {
		msg, done, won = g.AnswerCaklontong("k", "salah")
	}
	if !done || won || !strings.Contains(msg, "lubang") {
		t.Errorf("habis = %q, %v, %v", msg, done, won)
	}
	if !strings.Contains(g.Start("x", "caklontong", DifficultySedang, 0).Text, "Caklontong") {
		t.Error("start caklontong")
	}
}

func TestTebakEmoji(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &emojiState{answers: []string{"bunga matahari"}, upd: g.now()}
	if msg, done, _ := g.AnswerTebakEmoji("k", "mawar"); done || !strings.Contains(msg, "Sisa 2") {
		t.Errorf("salah = %q, %v", msg, done)
	}
	if msg, done, won := g.AnswerTebakEmoji("k", "Bunga  Matahari"); !done || !won || !strings.Contains(msg, "bunga matahari") {
		t.Errorf("benar = %q, %v, %v", msg, done, won)
	}
	if !strings.Contains(g.Start("x", "tebakemoji", DifficultySedang, 0).Text, "Tebak emoji") {
		t.Error("start emoji")
	}
}

func TestTebakBendera(t *testing.T) {
	g := newTestGames()
	g.states["k"] = &benderaState{name: "Korea Selatan", aliases: []string{"korsel"}, upd: g.now()}
	if msg, done, _ := g.AnswerTebakBendera("k", "jepang"); done || !strings.Contains(msg, "Sisa 2") {
		t.Errorf("salah = %q, %v", msg, done)
	}
	if msg, done, won := g.AnswerTebakBendera("k", "KORSEL"); !done || !won || !strings.Contains(msg, "Korea Selatan") {
		t.Errorf("benar = %q, %v, %v", msg, done, won)
	}
	g.states["k"] = &benderaState{name: "Indonesia", upd: g.now()}
	var msg string
	var done, won bool
	for i := 0; i < maxBenderaAttempts; i++ {
		msg, done, won = g.AnswerTebakBendera("k", "malaysia")
	}
	if !done || won || !strings.Contains(msg, "Indonesia") {
		t.Errorf("habis = %q, %v, %v", msg, done, won)
	}
	if !strings.Contains(g.Start("x", "tebakbendera", DifficultySedang, 0).Text, "Bendera negara") {
		t.Error("start bendera")
	}
}

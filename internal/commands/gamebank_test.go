package commands

import (
	"strings"
	"testing"
)

func TestGameBanksLoaded(t *testing.T) {
	for _, name := range gameBankFiles {
		entries := bankEntries(name)
		if len(entries) == 0 {
			t.Errorf("bank %s kosong", name)
			continue
		}
		// Setiap entri minimal punya satu field jawaban/title/lambang.
		ok := false
		for _, e := range entries[:min(20, len(entries))] {
			if len(bankAnswers(e, "jawaban", "answer", "title", "lambang")) > 0 {
				ok = true
				break
			}
		}
		if !ok {
			t.Errorf("bank %s tidak punya jawaban di sampel awal", name)
		}
	}
}

func TestParseDifficultyGenMathAliases(t *testing.T) {
	if ParseDifficulty("noob") != DifficultyMudah {
		t.Error("noob harus mudah")
	}
	if ParseDifficulty("impossible2") != DifficultySulit {
		t.Error("impossible2 harus sulit")
	}
	if ParseDifficulty("impossible") != DifficultySulit {
		t.Error("impossible harus sulit")
	}
}

func TestStartBankGames(t *testing.T) {
	g := newTestGames()
	keys := []string{
		"tebakkata", "tebakkalimat", "tebaklagu", "tebaktebakan", "tekateki",
		"asahotak", "siapakahaku", "susunkata",
	}
	for _, gameKey := range keys {
		prompt := g.Start("k", gameKey, DifficultySulit, 0)
		st, ok := g.states["k"].(*bankGameState)
		if !ok || len(st.answers) == 0 || prompt.Text == "" || prompt.ImageURL != "" {
			t.Errorf("%s: state/prompt tidak valid (prompt=%+v)", gameKey, prompt)
			continue
		}
		if st.maxTries != 1 {
			t.Errorf("%s sulit maxTries = %d, mau 1", gameKey, st.maxTries)
		}
		if got := g.Reward("k"); got != 25 {
			t.Errorf("%s sulit Reward = %d, mau 25", gameKey, got)
		}
		// Satu tebakan salah di level sulit langsung selesai.
		_, done, won := g.AnswerCommand("k", "pasti salah xyz")
		if !done || won {
			t.Errorf("%s sulit harus selesai setelah 1 salah", gameKey)
		}
	}
}

func TestStartTebakGambarAndKabupaten(t *testing.T) {
	g := newTestGames()
	prompt := g.Start("k", "tebakgambar", DifficultySedang, 0)
	if prompt.ImageURL == "" || !strings.HasPrefix(prompt.ImageURL, "http") || prompt.Caption == "" {
		t.Errorf("tebakgambar = %+v", prompt)
	}
	if st := g.states["k"].(*bankGameState); len(st.answers) == 0 {
		t.Error("tebakgambar tanpa jawaban")
	}
	prompt = g.Start("k", "tebakkabupaten", DifficultyMudah, 0)
	if prompt.ImageURL == "" || !strings.HasPrefix(prompt.ImageURL, "http") || prompt.Caption == "" {
		t.Errorf("tebakkabupaten = %+v", prompt)
	}
	st := g.states["k"].(*bankGameState)
	// Jawaban tanpa awalan Kabupaten/Kota juga harus diterima.
	plain := strings.TrimPrefix(st.answers[0], "Kabupaten ")
	plain = strings.TrimPrefix(plain, "Kota ")
	found := false
	for _, a := range st.answers {
		if a == plain {
			found = true
		}
	}
	if !found {
		t.Errorf("jawaban kabupaten tanpa awalan tidak ada: %v", st.answers)
	}
}

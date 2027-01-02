package commands

import (
	"sort"
	"strconv"
	"testing"
)

// expectedGames adalah semua game yang bisa dimulai lewat perintah .<nama>.
var expectedGames = []string{
	"asahotak", "caklontong", "family100", "hangman", "katla", "kuis", "kuiscoding", "kuiskimia", "kuismath",
	"siapakahaku", "susunkata", "tebak", "tebakangka", "tebakbendera", "tebakemoji",
	"tebakgambar", "tebakkalimat", "tebakkabupaten", "tebakkata",
	"tebaklagu", "tebaktebakan", "tekateki", "tictactoe",
}

func TestGameTableKeysCompleteAndUnique(t *testing.T) {
	got := GameKeys()
	want := append([]string(nil), expectedGames...)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("GameKeys = %d (%v), mau %d", len(got), got, len(want))
	}
	seen := map[string]bool{}
	for i, k := range got {
		if seen[k] {
			t.Errorf("kunci game ganda: %q", k)
		}
		seen[k] = true
		if k != want[i] {
			t.Errorf("GameKeys[%d] = %q, mau %q", i, k, want[i])
		}
	}
}

func TestGameTableStartProducesPrompt(t *testing.T) {
	for _, gameKey := range expectedGames {
		g := newTestGames()
		prompt := g.Start("k", gameKey, DifficultySedang, 0)
		if prompt.ImageURL != "" {
			if prompt.Caption == "" {
				t.Errorf("%s: prompt gambar tanpa caption", gameKey)
			}
		} else if prompt.Text == "" {
			t.Errorf("%s: prompt teks kosong", gameKey)
		}
		if !g.Active("k") {
			t.Errorf("%s: game harus aktif setelah Start", gameKey)
		}
	}
}

func TestGameTableUnknownKey(t *testing.T) {
	g := newTestGames()
	prompt := g.Start("k", "tidakada", DifficultySedang, 0)
	if prompt.Text != "Game tidak dikenal." {
		t.Errorf("prompt game tak dikenal = %q", prompt.Text)
	}
	if g.Active("k") {
		t.Error("game tak dikenal tidak boleh membuat state")
	}
	if _, handled, _, _ := g.Answer("k", "halo"); handled {
		t.Error("tanpa state tidak boleh menangani jawaban")
	}
}

// nextWinningAnswer membaca state game berjalan dan menghasilkan jawaban yang
// paling mungkin menyelesaikan game.
func nextWinningAnswer(g *GameManager, key string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch s := g.getLocked(key).(type) {
	case *tebakAngkaState:
		return strconv.Itoa(s.target), true
	case *kuismathState:
		return s.answerText, true
	case *kimiaState:
		if s.isNumeric {
			return s.answerText, true
		}
		return string(rune('A' + s.answerIdx)), true
	case *tebakState:
		return s.answer, true
	case *katlaState:
		return s.answer, true
	case *hangmanState:
		return s.word, true
	case *familyState:
		for _, a := range s.answers {
			if !s.found[a] {
				return a, true
			}
		}
		return "", false
	case *tttState:
		for i := 0; i < 9; i++ {
			if s.board[i] != 0 {
				continue
			}
			s.board[i] = 'X'
			win := tttWinner(s.board) == 'X'
			s.board[i] = 0
			if win {
				return strconv.Itoa(i + 1), true
			}
		}
		for i := 0; i < 9; i++ {
			if s.board[i] == 0 {
				return strconv.Itoa(i + 1), true
			}
		}
		return "", false
	case *kuisState:
		return string(rune('A' + s.answer)), true
	case *lontongState:
		return s.answers[0], true
	case *emojiState:
		return s.answers[0], true
	case *benderaState:
		return s.name, true
	case *bankGameState:
		return s.answers[0], true
	}
	return "", false
}

func TestGameTableAnswerReachesDone(t *testing.T) {
	for _, gameKey := range expectedGames {
		g := newTestGames()
		g.Start("k", gameKey, DifficultyMudah, 0)
		done := false
		handled := false
		for i := 0; i < 30 && !done; i++ {
			ans, ok := nextWinningAnswer(g, "k")
			if !ok {
				break
			}
			var reply string
			reply, handled, done, _ = g.Answer("k", ans)
			if !handled {
				t.Errorf("%s: jawaban %q tidak ditangani (reply=%q)", gameKey, ans, reply)
				break
			}
		}
		if !handled {
			t.Errorf("%s: tidak ada jawaban yang ditangani", gameKey)
		}
		if !done {
			t.Errorf("%s: Answer tidak pernah mengembalikan done=true", gameKey)
		}
		if g.Active("k") {
			t.Errorf("%s: state harus terhapus setelah selesai", gameKey)
		}
	}
}

func TestSurrenderEndsAnySoloGameAsLoss(t *testing.T) {
	for _, gameKey := range expectedGames {
		g := newTestGames()
		g.Start("k", gameKey, DifficultySedang, 0)
		reply, done, won := g.AnswerCommand("k", "nyerah")
		if !done || won {
			t.Errorf("%s: nyerah harus done=true won=false, dapat done=%v won=%v reply=%q", gameKey, done, won, reply)
		}
		if g.Active("k") {
			t.Errorf("%s: state harus hilang setelah nyerah", gameKey)
		}
	}
	// Teks bebas "nyerah" juga berhenti, bukan diteruskan ke AI.
	g := newTestGames()
	g.Start("k", "tebakangka", DifficultySedang, 0)
	reply, handled, done, won := g.Answer("k", "Nyerah")
	if !handled || !done || won || reply == "" {
		t.Errorf("Answer nyerah = %q handled=%v done=%v won=%v", reply, handled, done, won)
	}
	if _, ok := g.Surrender("k"); ok {
		t.Error("Surrender kedua harus gagal karena game sudah berakhir")
	}
}

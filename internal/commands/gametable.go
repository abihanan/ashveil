package commands

import (
	"sort"
	"strconv"
	"strings"
)

// gameFuncs membungkus method-method GameManager lama jadi implementasi Game,
// supaya tiap game cukup mendaftarkan kunci dan fungsi mulai/answer-nya.
type gameFuncs struct {
	key    string
	start  func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt
	answer func(g *GameManager, key, text string) (string, bool, bool)
}

func (f gameFuncs) Key() string { return f.key }

func (f gameFuncs) Start(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
	return f.start(g, key, diff, stake)
}

func (f gameFuncs) Answer(g *GameManager, key, text string) (string, bool, bool) {
	return f.answer(g, key, text)
}

// gameTable adalah daftar game teks yang dimulai lewat GameManager.Start dan
// dijawab lewat GameManager.Answer / AnswerCommand.
var gameTable = []Game{
	gameFuncs{
		key: "tebakangka",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartTebakAngkaDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			n, err := strconv.Atoi(text)
			if err != nil {
				return "Tebakan harus berupa angka.", false, false
			}
			return g.GuessTebakAngka(key, n)
		},
	},
	gameFuncs{
		key: "kuismath",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartKuismathDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			n, err := strconv.Atoi(text)
			if err != nil {
				return "Jawaban harus berupa angka.", false, false
			}
			return g.AnswerKuismath(key, n)
		},
	},
	gameFuncs{
		key: "tebak",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartTebakDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.AnswerTebak(key, text)
		},
	},
	gameFuncs{
		key: "katla",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartKatlaDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.GuessKatla(key, text)
		},
	},
	gameFuncs{
		key: "hangman",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartHangmanDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.GuessHangman(key, text)
		},
	},
	gameFuncs{
		key: "family100",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartFamily100Diff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.GuessFamily100(key, text)
		},
	},
	gameFuncs{
		key: "tictactoe",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartTicTacToeDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			n, err := strconv.Atoi(text)
			if err != nil {
				return "Posisi harus angka 1-9.", false, false
			}
			return g.MoveTicTacToe(key, n)
		},
	},
	gameFuncs{
		key: "kuis",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartKuisDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.AnswerKuis(key, text)
		},
	},
	gameFuncs{
		key: "caklontong",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartCaklontongDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.AnswerCaklontong(key, text)
		},
	},
	gameFuncs{
		key: "tebakemoji",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartTebakEmojiDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.AnswerTebakEmoji(key, text)
		},
	},
	gameFuncs{
		key: "tebakbendera",
		start: func(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
			return GamePrompt{Text: g.StartTebakBenderaDiff(key, diff, stake)}
		},
		answer: func(g *GameManager, key, text string) (string, bool, bool) {
			return g.AnswerTebakBendera(key, text)
		},
	},
}

var gameLookup = func() map[string]Game {
	m := make(map[string]Game, len(gameTable)+len(bankGames))
	for _, gm := range gameTable {
		m[gm.Key()] = gm
	}
	for _, bg := range bankGames {
		m[bg.Key()] = bg
	}
	return m
}()

// GameKeys mengembalikan semua kunci game yang terdaftar, terurut.
func GameKeys() []string {
	keys := make([]string, 0, len(gameLookup))
	for k := range gameLookup {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Start memulai game gameKey untuk pemain key dengan level dan taruhan.
func (g *GameManager) Start(key, gameKey string, diff Difficulty, stake int64) GamePrompt {
	gm, ok := gameLookup[gameKey]
	if !ok {
		return GamePrompt{Text: "Game tidak dikenal."}
	}
	prompt := gm.Start(g, key, diff, stake)
	g.mu.Lock()
	if _, exists := g.states[key]; exists {
		g.active[key] = gameKey
	}
	g.mu.Unlock()
	return prompt
}

// gameForLocked mengembalikan implementasi Game untuk state yang sedang
// berjalan. gameKey disimpan di peta active; fallback tipe dipakai untuk state
// yang diisi langsung (mis. di tes).
func (g *GameManager) gameForLocked(key string, state gameState) (Game, bool) {
	if gm, ok := gameLookup[g.active[key]]; ok {
		return gm, true
	}
	var fallback string
	switch state.(type) {
	case *tebakAngkaState:
		fallback = "tebakangka"
	case *kuismathState:
		fallback = "kuismath"
	case *tebakState:
		fallback = "tebak"
	case *katlaState:
		fallback = "katla"
	case *hangmanState:
		fallback = "hangman"
	case *familyState:
		fallback = "family100"
	case *tttState:
		fallback = "tictactoe"
	case *kuisState:
		fallback = "kuis"
	case *lontongState:
		fallback = "caklontong"
	case *emojiState:
		fallback = "tebakemoji"
	case *benderaState:
		fallback = "tebakbendera"
	case *bankGameState:
		fallback = "tebakkata"
	default:
		return nil, false
	}
	gm, ok := gameLookup[fallback]
	return gm, ok
}

// Answer memproses teks bebas sebagai jawaban game yang sedang berjalan.
// Aturan validasi teks bebas (sama seperti lama) berlaku di sini; handled=false
// berarti teks bukan jawaban game yang sedang berjalan.
func (g *GameManager) Answer(key, text string) (reply string, handled, done, won bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false, false, false
	}
	g.mu.Lock()
	state := g.getLocked(key)
	g.mu.Unlock()
	if state == nil {
		return "", false, false, false
	}
	switch state.(type) {
	case *tebakAngkaState:
		if _, err := strconv.Atoi(text); err != nil {
			return "", false, false, false
		}
	case *kuismathState:
		if _, err := strconv.Atoi(text); err != nil {
			return "", false, false, false
		}
	case *tebakState, *familyState, *lontongState, *emojiState, *benderaState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
	case *katlaState:
		if !isFiveLetters(normalizeWord(text)) {
			return "", false, false, false
		}
	case *hangmanState:
		if len([]rune(text)) > 30 {
			return "", false, false, false
		}
	case *tttState:
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 9 {
			return "", false, false, false
		}
	case *kuisState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		if _, valid := kuisIndex(state.(*kuisState), text); !valid {
			return "", false, false, false
		}
	case *bankGameState:
		if len([]rune(text)) > 80 {
			return "", false, false, false
		}
	default:
		return "", false, false, false
	}
	g.mu.Lock()
	gm, ok := g.gameForLocked(key, state)
	g.mu.Unlock()
	if !ok {
		return "", false, false, false
	}
	reply, done, won = gm.Answer(g, key, text)
	return reply, true, done, won
}

// AnswerCommand memproses argumen perintah game (mis. .tebak <jawaban>) untuk
// game yang sedang berjalan di key, tanpa validasi teks bebas.
func (g *GameManager) AnswerCommand(key, text string) (reply string, done, won bool) {
	text = strings.TrimSpace(text)
	g.mu.Lock()
	state := g.getLocked(key)
	if state == nil {
		g.mu.Unlock()
		return "Belum ada game berjalan. Mulai dengan perintah gamenya.", false, false
	}
	gm, ok := g.gameForLocked(key, state)
	g.mu.Unlock()
	if !ok {
		return "Belum ada game berjalan. Mulai dengan perintah gamenya.", false, false
	}
	return gm.Answer(g, key, text)
}

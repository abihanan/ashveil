package commands

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Bank soal tebak* tersimpan lokal (diunduh sekali dari database publik
// BochilTeam) supaya bot tidak perlu mengambilnya live setiap permainan.
//
//go:embed gamedata/tebakgambar.json gamedata/tebakkata.json gamedata/tebakkalimat.json gamedata/tebaklirik.json gamedata/tebaktebakan.json gamedata/tebakkabupaten.json gamedata/tebakkimia.json gamedata/asahotak.json gamedata/siapakahaku.json gamedata/susunkata.json gamedata/tekateki.json
var gameBankFS embed.FS

var gameBanksOnce sync.Once
var gameBanks map[string][]map[string]string

var gameBankFiles = []string{
	"tebakgambar", "tebakkata", "tebakkalimat", "tebaklirik", "tebaktebakan",
	"tebakkabupaten", "tebakkimia", "asahotak", "siapakahaku", "susunkata", "tekateki",
}

func loadGameBanks() map[string][]map[string]string {
	gameBanksOnce.Do(func() {
		gameBanks = map[string][]map[string]string{}
		for _, name := range gameBankFiles {
			data, err := gameBankFS.ReadFile("gamedata/" + name + ".json")
			if err != nil {
				continue
			}
			var raw []map[string]any
			if err := json.Unmarshal(data, &raw); err != nil {
				continue
			}
			entries := make([]map[string]string, 0, len(raw))
			for _, r := range raw {
				e := make(map[string]string, len(r))
				for k, v := range r {
					e[strings.ToLower(k)] = bankValueString(v)
				}
				entries = append(entries, e)
			}
			if len(entries) > 0 {
				gameBanks[name] = entries
			}
		}
	})
	return gameBanks
}

func bankValueString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			if s := bankValueString(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "|")
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func bankEntries(name string) []map[string]string {
	return loadGameBanks()[name]
}

func bankField(e map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(e[k]); v != "" {
			return v
		}
	}
	return ""
}

// bankAnswers mengumpulkan jawaban dari field-field tertentu; nilai bertanda
// "|" (dari JSON array) dipecah menjadi beberapa jawaban yang diterima.
func bankAnswers(e map[string]string, keys ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range keys {
		for _, part := range strings.Split(e[k], "|") {
			part = strings.TrimSpace(part)
			if part == "" || seen[strings.ToLower(part)] {
				continue
			}
			seen[strings.ToLower(part)] = true
			out = append(out, part)
		}
	}
	return out
}

type bankGameState struct {
	answers  []string
	note     string
	tries    int
	maxTries int
	upd      time.Time
}

func (s *bankGameState) updatedAt() time.Time { return s.upd }

// startBankGame memilih satu entri acak dari bank, menyimpan state jawaban,
// lalu prompt dibangun dari entri terpilih.
func (g *GameManager) startBankGame(key, bank string, diff Difficulty, stake int64, answerKeys []string, prompt func(map[string]string) string) string {
	entries := bankEntries(bank)
	if len(entries) == 0 {
		return "Bank soal game ini sedang kosong."
	}
	maxTries := attemptsForDifficulty(diff, 5, 3, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := entries[g.rng.Intn(len(entries))]
	g.states[key] = &bankGameState{
		answers:  bankAnswers(e, answerKeys...),
		note:     bankField(e, "deskripsi"),
		maxTries: maxTries,
		upd:      g.now(),
	}
	g.rewards[key] = gamePayout(diff, stake)
	return prompt(e)
}

func (g *GameManager) startBankImageGame(key, bank string, diff Difficulty, stake int64, answerKeys []string, caption func(map[string]string) string) (string, string, bool) {
	entries := bankEntries(bank)
	if len(entries) == 0 {
		return "", "Bank soal game ini sedang kosong.", false
	}
	maxTries := attemptsForDifficulty(diff, 5, 3, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := entries[g.rng.Intn(len(entries))]
	answers := bankAnswers(e, answerKeys...)
	if bank == "tebakkabupaten" {
		// Pemain cukup menjawab nama tempatnya, tanpa awalan Kabupaten/Kota.
		for _, a := range append([]string(nil), answers...) {
			for _, prefix := range []string{"Kabupaten ", "Kota "} {
				if strings.HasPrefix(a, prefix) && strings.TrimSpace(a[len(prefix):]) != "" {
					answers = append(answers, strings.TrimSpace(a[len(prefix):]))
				}
			}
		}
	}
	g.states[key] = &bankGameState{
		answers:  answers,
		note:     bankField(e, "deskripsi"),
		maxTries: maxTries,
		upd:      g.now(),
	}
	g.rewards[key] = gamePayout(diff, stake)
	return bankField(e, "img", "url", "image"), caption(e), true
}

// AnswerBankGame memeriksa jawaban untuk game bank soal generik.
func (g *GameManager) AnswerBankGame(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*bankGameState)
	if !ok {
		return "Belum ada game berjalan. Mulai dengan perintah gamenya.", true, false
	}
	return g.answerBankLocked(key, s, answer)
}

func (g *GameManager) answerBankLocked(key string, s *bankGameState, answer string) (string, bool, bool) {
	s.upd = g.now()
	s.tries++
	maxTries := s.maxTries
	if maxTries <= 0 {
		maxTries = 3
	}
	note := ""
	if strings.TrimSpace(s.note) != "" {
		note = "\n💡 " + strings.TrimSpace(s.note)
	}
	if matchGuess(answer, s.answers) {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Jawabannya: %s.%s", s.answers[0], note), true, true
	}
	if s.tries >= maxTries {
		delete(g.states, key)
		return fmt.Sprintf("Kesempatan habis. Jawabannya: %s.%s", s.answers[0], note), true, false
	}
	return fmt.Sprintf("❌ Belum tepat! Sisa %d kesempatan.", maxTries-s.tries), false, false
}

func bankPrompt(diff Difficulty, sedang, nonSedang string) string {
	if diff == DifficultySedang {
		return sedang
	}
	return nonSedang
}

// bankGame adalah satu implementasi untuk semua game bank soal: teks maupun
// bergambar, cukup beda konfigurasi bank, field jawaban, dan teks prompt.
type bankGame struct {
	key        string
	bank       string
	answerKeys []string
	image      bool
	prompt     func(diff Difficulty, e map[string]string) string
}

func (bg bankGame) Key() string { return bg.key }

func (bg bankGame) Start(g *GameManager, key string, diff Difficulty, stake int64) GamePrompt {
	if bg.image {
		imgURL, caption, ok := g.startBankImageGame(key, bg.bank, diff, stake, bg.answerKeys, func(e map[string]string) string {
			return bg.prompt(diff, e)
		})
		if !ok {
			return GamePrompt{Text: caption}
		}
		return GamePrompt{ImageURL: imgURL, Caption: caption}
	}
	return GamePrompt{Text: g.startBankGame(key, bg.bank, diff, stake, bg.answerKeys, func(e map[string]string) string {
		return bg.prompt(diff, e)
	})}
}

func (bg bankGame) Answer(g *GameManager, key, text string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*bankGameState)
	if !ok {
		return "Belum ada game berjalan. Mulai dengan perintah gamenya.", true, false
	}
	reply, done, won := g.answerBankLocked(key, s, text)
	return reply, done, won
}

var bankGames = []bankGame{
	{
		key: "tebakkata", bank: "tebakkata", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			return bankPrompt(diff,
				fmt.Sprintf("🔤 Tebak kata: %s\nKirim jawabanmu!", q),
				fmt.Sprintf("🔤 Tebak kata (%s): %s\nKirim jawabanmu!", diff, q))
		},
	},
	{
		key: "tebakkalimat", bank: "tebakkalimat", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			return bankPrompt(diff,
				fmt.Sprintf("💬 Tebak kalimat: %s\nLengkapi kalimat itu!", q),
				fmt.Sprintf("💬 Tebak kalimat (%s): %s\nLengkapi kalimat itu!", diff, q))
		},
	},
	{
		key: "tebaklagu", bank: "tebaklirik", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "lirik", "question")
			return bankPrompt(diff,
				fmt.Sprintf("🎵 Tebak lagu! Lirik:\n%s\nJudul lagunya apa?", q),
				fmt.Sprintf("🎵 Tebak lagu (%s)! Lirik:\n%s\nJudul lagunya apa?", diff, q))
		},
	},
	{
		key: "tebaktebakan", bank: "tebaktebakan", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			return bankPrompt(diff,
				fmt.Sprintf("🤔 Tebak-tebakan: %s\nKirim jawabanmu!", q),
				fmt.Sprintf("🤔 Tebak-tebakan (%s): %s\nKirim jawabanmu!", diff, q))
		},
	},
	{
		key: "tekateki", bank: "tekateki", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			return bankPrompt(diff,
				fmt.Sprintf("🧩 Teka-teki: %s\nKirim jawabanmu!", q),
				fmt.Sprintf("🧩 Teka-teki (%s): %s\nKirim jawabanmu!", diff, q))
		},
	},
	{
		key: "asahotak", bank: "asahotak", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			return bankPrompt(diff,
				fmt.Sprintf("🧠 Asah otak: %s\nKirim jawabanmu!", q),
				fmt.Sprintf("🧠 Asah otak (%s): %s\nKirim jawabanmu!", diff, q))
		},
	},
	{
		key: "siapakahaku", bank: "siapakahaku", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			return bankPrompt(diff,
				fmt.Sprintf("🕵️ Siapakah aku? %s\nKirim jawabanmu!", q),
				fmt.Sprintf("🕵️ Siapakah aku (%s)? %s", diff, q))
		},
	},
	{
		key: "susunkata", bank: "susunkata", answerKeys: []string{"jawaban", "answer"},
		prompt: func(diff Difficulty, e map[string]string) string {
			q := bankField(e, "soal", "question")
			t := bankField(e, "tipe")
			suffix := ""
			if t != "" {
				suffix = fmt.Sprintf("\nTipe: %s", t)
			}
			return bankPrompt(diff,
				fmt.Sprintf("🔀 Susun kata: %s%s\nSusun jadi kata yang benar!", q, suffix),
				fmt.Sprintf("🔀 Susun kata (%s): %s%s\nSusun jadi kata yang benar!", diff, q, suffix))
		},
	},
	{
		key: "tebakkimia", bank: "tebakkimia", answerKeys: []string{"lambang", "symbol", "jawaban"},
		prompt: func(diff Difficulty, e map[string]string) string {
			unsur := bankField(e, "unsur", "name", "element")
			return bankPrompt(diff,
				fmt.Sprintf("⚗️ Tebak kimia: lambang unsur %s?\nKirim lambangnya (mis. Au).", unsur),
				fmt.Sprintf("⚗️ Tebak kimia (%s): lambang unsur %s?\nKirim lambangnya (mis. Au).", diff, unsur))
		},
	},
	{
		key: "tebakgambar", bank: "tebakgambar", answerKeys: []string{"jawaban", "answer"}, image: true,
		prompt: func(diff Difficulty, e map[string]string) string {
			maxTries := attemptsForDifficulty(diff, 5, 3, 1)
			return bankPrompt(diff,
				fmt.Sprintf("🖼️ Tebak gambar! Apa ini? (maks. %d kesempatan)", maxTries),
				fmt.Sprintf("🖼️ Tebak gambar (%s)! Apa ini? (maks. %d kesempatan)", diff, maxTries))
		},
	},
	{
		key: "tebakkabupaten", bank: "tebakkabupaten", answerKeys: []string{"title", "name", "jawaban"}, image: true,
		prompt: func(diff Difficulty, e map[string]string) string {
			maxTries := attemptsForDifficulty(diff, 5, 3, 1)
			return bankPrompt(diff,
				fmt.Sprintf("🏛️ Kabupaten/Kota apa ini? (maks. %d kesempatan)", maxTries),
				fmt.Sprintf("🏛️ Kabupaten/Kota apa ini? (%s) (maks. %d kesempatan)", diff, maxTries))
		},
	},
}

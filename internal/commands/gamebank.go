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
func (g *GameManager) startBankGame(key, bank string, diff Difficulty, stake int64, prompt func(map[string]string) string) string {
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
		answers:  bankAnswers(e, "jawaban", "answer"),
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

func (g *GameManager) StartTebakKata(key string) string {
	return g.StartTebakKataDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartTebakKataDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "tebakkata", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		return bankPrompt(diff,
			fmt.Sprintf("🔤 Tebak kata: %s\nKirim jawabanmu!", q),
			fmt.Sprintf("🔤 Tebak kata (%s): %s\nKirim jawabanmu!", diff, q))
	})
}

func (g *GameManager) StartTebakKalimat(key string) string {
	return g.StartTebakKalimatDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartTebakKalimatDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "tebakkalimat", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		return bankPrompt(diff,
			fmt.Sprintf("💬 Tebak kalimat: %s\nLengkapi kalimat itu!", q),
			fmt.Sprintf("💬 Tebak kalimat (%s): %s\nLengkapi kalimat itu!", diff, q))
	})
}

func (g *GameManager) StartTebakLirik(key string) string {
	return g.StartTebakLirikDiff(key, DifficultySedang, 0)
}

// StartTebakLirikDiff memulai .tebaklagu: potongan lirik, jawaban judul lagu.
func (g *GameManager) StartTebakLirikDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "tebaklirik", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "lirik", "question")
		return bankPrompt(diff,
			fmt.Sprintf("🎵 Tebak lagu! Lirik:\n%s\nJudul lagunya apa?", q),
			fmt.Sprintf("🎵 Tebak lagu (%s)! Lirik:\n%s\nJudul lagunya apa?", diff, q))
	})
}

func (g *GameManager) StartTebaktebakan(key string) string {
	return g.StartTebaktebakanDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartTebaktebakanDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "tebaktebakan", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		return bankPrompt(diff,
			fmt.Sprintf("🤔 Tebak-tebakan: %s\nKirim jawabanmu!", q),
			fmt.Sprintf("🤔 Tebak-tebakan (%s): %s\nKirim jawabanmu!", diff, q))
	})
}

func (g *GameManager) StartTekateki(key string) string {
	return g.StartTekatekiDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartTekatekiDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "tekateki", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		return bankPrompt(diff,
			fmt.Sprintf("🧩 Teka-teki: %s\nKirim jawabanmu!", q),
			fmt.Sprintf("🧩 Teka-teki (%s): %s\nKirim jawabanmu!", diff, q))
	})
}

func (g *GameManager) StartAsahOtak(key string) string {
	return g.StartAsahOtakDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartAsahOtakDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "asahotak", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		return bankPrompt(diff,
			fmt.Sprintf("🧠 Asah otak: %s\nKirim jawabanmu!", q),
			fmt.Sprintf("🧠 Asah otak (%s): %s\nKirim jawabanmu!", diff, q))
	})
}

func (g *GameManager) StartSiapakahAku(key string) string {
	return g.StartSiapakahAkuDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartSiapakahAkuDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "siapakahaku", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		return bankPrompt(diff,
			fmt.Sprintf("🕵️ Siapakah aku? %s\nKirim jawabanmu!", q),
			fmt.Sprintf("🕵️ Siapakah aku (%s)? %s", diff, q))
	})
}

func (g *GameManager) StartSusunKata(key string) string {
	return g.StartSusunKataDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartSusunKataDiff(key string, diff Difficulty, stake int64) string {
	return g.startBankGame(key, "susunkata", diff, stake, func(e map[string]string) string {
		q := bankField(e, "soal", "question")
		t := bankField(e, "tipe")
		suffix := ""
		if t != "" {
			suffix = fmt.Sprintf("\nTipe: %s", t)
		}
		return bankPrompt(diff,
			fmt.Sprintf("🔀 Susun kata: %s%s\nSusun jadi kata yang benar!", q, suffix),
			fmt.Sprintf("🔀 Susun kata (%s): %s%s\nSusun jadi kata yang benar!", diff, q, suffix))
	})
}

func (g *GameManager) StartTebakKimia(key string) string {
	return g.StartTebakKimiaDiff(key, DifficultySedang, 0)
}

// StartTebakKimiaDiff memulai tebak kimia: unsur ditampilkan, jawaban lambangnya.
func (g *GameManager) StartTebakKimiaDiff(key string, diff Difficulty, stake int64) string {
	entries := bankEntries("tebakkimia")
	if len(entries) == 0 {
		return "Bank soal game ini sedang kosong."
	}
	maxTries := attemptsForDifficulty(diff, 5, 3, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := entries[g.rng.Intn(len(entries))]
	answers := bankAnswers(e, "lambang", "symbol", "jawaban")
	g.states[key] = &bankGameState{answers: answers, maxTries: maxTries, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	unsur := bankField(e, "unsur", "name", "element")
	if diff == DifficultySedang {
		return fmt.Sprintf("⚗️ Tebak kimia: lambang unsur %s?\nKirim lambangnya (mis. Au).", unsur)
	}
	return fmt.Sprintf("⚗️ Tebak kimia (%s): lambang unsur %s?\nKirim lambangnya (mis. Au).", diff, unsur)
}

func (g *GameManager) StartTebakGambar(key string) (string, string, bool) {
	return g.StartTebakGambarDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartTebakGambarDiff(key string, diff Difficulty, stake int64) (string, string, bool) {
	maxTries := attemptsForDifficulty(diff, 5, 3, 1)
	return g.startBankImageGame(key, "tebakgambar", diff, stake, []string{"jawaban", "answer"}, func(e map[string]string) string {
		return bankPrompt(diff,
			fmt.Sprintf("🖼️ Tebak gambar! Apa ini? (maks. %d kesempatan)", maxTries),
			fmt.Sprintf("🖼️ Tebak gambar (%s)! Apa ini? (maks. %d kesempatan)", diff, maxTries))
	})
}

func (g *GameManager) StartTebakKabupaten(key string) (string, string, bool) {
	return g.StartTebakKabupatenDiff(key, DifficultySedang, 0)
}

func (g *GameManager) StartTebakKabupatenDiff(key string, diff Difficulty, stake int64) (string, string, bool) {
	maxTries := attemptsForDifficulty(diff, 5, 3, 1)
	return g.startBankImageGame(key, "tebakkabupaten", diff, stake, []string{"title", "name", "jawaban"}, func(e map[string]string) string {
		return bankPrompt(diff,
			fmt.Sprintf("🏛️ Kabupaten/Kota apa ini? (maks. %d kesempatan)", maxTries),
			fmt.Sprintf("🏛️ Kabupaten/Kota apa ini? (%s) (maks. %d kesempatan)", diff, maxTries))
	})
}

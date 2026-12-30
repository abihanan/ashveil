package commands

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	gameTTL            = 15 * time.Minute
	maxGameStates      = 500
	maxGameAttempts    = 7
	maxHangmanWrong    = 6
	maxKatlaAttempts   = 6
	maxLontongAttempts = 3
	maxEmojiAttempts   = 3
	maxBenderaAttempts = 3
)

// Difficulty adalah level kesulitan game (dipilih saat memulai game, mis.
// .tebakangka sulit). Tanpa pilihan berarti sedang (perilaku lama).
type Difficulty string

const (
	DifficultyMudah  Difficulty = "mudah"
	DifficultySedang Difficulty = "sedang"
	DifficultySulit  Difficulty = "sulit"
)

// ParseDifficulty memetakan teks level ke Difficulty; tidak dikenal = sedang.
func ParseDifficulty(s string) Difficulty {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mudah", "gampang", "easy", "ringan", "noob", "pemula", "1":
		return DifficultyMudah
	case "sulit", "hard", "expert", "susah", "impossible", "impossible2", "dewa", "3":
		return DifficultySulit
	default:
		return DifficultySedang
	}
}

// RewardCoins adalah hadiah koin sekali menang per level (tanpa taruhan).
func (d Difficulty) RewardCoins() int64 {
	switch d {
	case DifficultyMudah:
		return 5
	case DifficultySulit:
		return 25
	default:
		return GameReward
	}
}

// PayoutMultiplier adalah pengali taruhan saat menang per level.
func (d Difficulty) PayoutMultiplier() int64 {
	switch d {
	case DifficultyMudah:
		return 2
	case DifficultySulit:
		return 5
	default:
		return 3
	}
}

// MaxGameBet adalah taruhan maksimum untuk satu game teks.
const MaxGameBet int64 = 1000

func gamePayout(diff Difficulty, stake int64) int64 {
	if stake > 0 {
		return stake * diff.PayoutMultiplier()
	}
	return diff.RewardCoins()
}

// attemptsForDifficulty memilih batas kesempatan per level untuk game tebak.
func attemptsForDifficulty(diff Difficulty, mudah, sedang, sulit int) int {
	switch diff {
	case DifficultyMudah:
		return mudah
	case DifficultySulit:
		return sulit
	default:
		return sedang
	}
}

type gameState interface {
	updatedAt() time.Time
}

type tebakAngkaState struct {
	target, tries int
	maxRange      int
	maxTries      int
	upd           time.Time
}

func (s *tebakAngkaState) updatedAt() time.Time { return s.upd }

type kuismathState struct {
	a, b, answer int
	op           string
	upd          time.Time
}

func (s *kuismathState) updatedAt() time.Time { return s.upd }

type tebakState struct {
	answer, clue string
	upd          time.Time
}

func (s *tebakState) updatedAt() time.Time { return s.upd }

type katlaState struct {
	answer      string
	guesses     []string
	maxAttempts int
	upd         time.Time
}

func (s *katlaState) updatedAt() time.Time { return s.upd }

type hangmanState struct {
	word     string
	used     map[rune]bool
	wrong    []string
	maxWrong int
	upd      time.Time
}

func (s *hangmanState) updatedAt() time.Time { return s.upd }

type familyState struct {
	answers  []string
	found    map[string]bool
	maxWrong int // 0 = tebakan salah tidak dibatasi
	wrong    int
	upd      time.Time
}

func (s *familyState) updatedAt() time.Time { return s.upd }

type tttState struct {
	board [9]byte
	diff  Difficulty
	upd   time.Time
}

func (s *tttState) updatedAt() time.Time { return s.upd }

type kuisState struct {
	options []string
	answer  int
	upd     time.Time
}

func (s *kuisState) updatedAt() time.Time { return s.upd }

type lontongState struct {
	answers  []string
	joke     string
	tries    int
	maxTries int
	upd      time.Time
}

func (s *lontongState) updatedAt() time.Time { return s.upd }

type emojiState struct {
	answers  []string
	tries    int
	maxTries int
	upd      time.Time
}

func (s *emojiState) updatedAt() time.Time { return s.upd }

type benderaState struct {
	name     string
	aliases  []string
	tries    int
	maxTries int
	upd      time.Time
}

func (s *benderaState) updatedAt() time.Time { return s.upd }

// GameManager menyimpan state game per pemain (key = chat|pengirim) di memori.
type GameManager struct {
	mu      sync.Mutex
	states  map[string]gameState
	rewards map[string]int64
	rng     *rand.Rand
	now     func() time.Time
}

func NewGameManager() *GameManager {
	return &GameManager{
		states:  map[string]gameState{},
		rewards: map[string]int64{},
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
		now:     time.Now,
	}
}

func (g *GameManager) cleanupLocked() {
	if g.rewards == nil {
		g.rewards = map[string]int64{}
	}
	now := g.now()
	for k, s := range g.states {
		if now.Sub(s.updatedAt()) > gameTTL {
			delete(g.states, k)
		}
	}
	for k := range g.rewards {
		if _, ok := g.states[k]; !ok {
			delete(g.rewards, k)
		}
	}
	if len(g.states) >= maxGameStates {
		var oldestKey string
		var oldest time.Time
		for k, s := range g.states {
			if oldestKey == "" || s.updatedAt().Before(oldest) {
				oldestKey, oldest = k, s.updatedAt()
			}
		}
		if oldestKey != "" {
			delete(g.states, oldestKey)
		}
	}
}

func (g *GameManager) getLocked(key string) gameState {
	g.cleanupLocked()
	s, ok := g.states[key]
	if !ok {
		return nil
	}
	if g.now().Sub(s.updatedAt()) > gameTTL {
		delete(g.states, key)
		return nil
	}
	return s
}

// Active true kalau pemain punya game berjalan.
func (g *GameManager) Active(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.getLocked(key) != nil
}

// GameReward adalah hadiah koin untuk satu kemenangan game.
const GameReward int64 = 10

// Reward mengembalikan hadiah koin per level kalau pemain sedang punya
// game berjalan; panggil sebelum jawaban diproses (state dihapus setelahnya).
func (g *GameManager) Reward(key string) int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.getLocked(key) == nil {
		return 0
	}
	if r, ok := g.rewards[key]; ok && r > 0 {
		return r
	}
	return GameReward
}

var suitChoices = []string{"batu", "gunting", "kertas"}

// NormalizeSuit memetakan input ke batu/gunting/kertas.
func NormalizeSuit(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "batu", "b", "rock", "r":
		return "batu", true
	case "gunting", "g", "scissors", "s":
		return "gunting", true
	case "kertas", "k", "paper", "p":
		return "kertas", true
	}
	return "", false
}

// SuitResult mengembalikan "menang", "kalah", atau "seri".
func SuitResult(player, bot string) string {
	if player == bot {
		return "seri"
	}
	if (player == "batu" && bot == "gunting") || (player == "gunting" && bot == "kertas") || (player == "kertas" && bot == "batu") {
		return "menang"
	}
	return "kalah"
}

// Suit memainkan suit melawan bot.
func (g *GameManager) Suit(player string) (bot, result string, ok bool) {
	p, ok := NormalizeSuit(player)
	if !ok {
		return "", "", false
	}
	g.mu.Lock()
	b := suitChoices[g.rng.Intn(len(suitChoices))]
	g.mu.Unlock()
	return b, SuitResult(p, b), true
}

func (g *GameManager) StartTebakAngka(key string) string {
	return g.StartTebakAngkaDiff(key, DifficultySedang, 0)
}

// StartTebakAngkaDiff memulai tebak angka dengan rentang dan percobaan per level:
// mudah 1-50 (10x), sedang 1-100 (7x), sulit 1-1000 (10x).
func (g *GameManager) StartTebakAngkaDiff(key string, diff Difficulty, stake int64) string {
	maxRange, maxTries := 100, maxGameAttempts
	switch diff {
	case DifficultyMudah:
		maxRange, maxTries = 50, 10
	case DifficultySulit:
		maxRange, maxTries = 1000, 10
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	target := g.rng.Intn(maxRange) + 1
	g.states[key] = &tebakAngkaState{target: target, maxRange: maxRange, maxTries: maxTries, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	return fmt.Sprintf("🎲 Tebak angka 1-%d (%s)! Kirim angkamu (maks. %d percobaan).", maxRange, diff, maxTries)
}

func (g *GameManager) GuessTebakAngka(key string, guess int) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*tebakAngkaState)
	if !ok {
		return "Belum ada game tebak angka. Mulai dengan .tebakangka", true, false
	}
	s.tries++
	s.upd = g.now()
	maxTries := s.maxTries
	if maxTries <= 0 {
		maxTries = maxGameAttempts
	}
	switch {
	case guess == s.target:
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Angkanya %d (%d percobaan).", s.target, s.tries), true, true
	case s.tries >= maxTries:
		delete(g.states, key)
		return fmt.Sprintf("Kesempatan habis! Angkanya %d.", s.target), true, false
	case guess < s.target:
		return fmt.Sprintf("Terlalu kecil! (percobaan %d/%d)", s.tries, maxTries), false, false
	default:
		return fmt.Sprintf("Terlalu besar! (percobaan %d/%d)", s.tries, maxTries), false, false
	}
}

func (g *GameManager) StartKuismath(key string) string {
	return g.StartKuismathDiff(key, DifficultySedang, 0)
}

// StartKuismathDiff memulai soal matematika per level: mudah hanya + dan -
// (angka 1-20), sedang +,-,x (angka 1-20), sulit +,-,x,: (angka lebih besar,
// pembagian selalu pas).
func (g *GameManager) StartKuismathDiff(key string, diff Difficulty, stake int64) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	ops := []string{"+", "-", "x"}
	lo, hi := 1, 20
	switch diff {
	case DifficultyMudah:
		ops = []string{"+", "-"}
	case DifficultySulit:
		ops = []string{"+", "-", "x", ":"}
		lo, hi = 11, 99
	}
	op := ops[g.rng.Intn(len(ops))]
	a := lo + g.rng.Intn(hi-lo+1)
	b := lo + g.rng.Intn(hi-lo+1)
	answer := 0
	switch op {
	case "+":
		answer = a + b
	case "-":
		if a < b {
			a, b = b, a
		}
		answer = a - b
	case "x":
		answer = a * b
	case ":":
		b = g.rng.Intn(11) + 2
		answer = g.rng.Intn(11) + 2
		a = b * answer
	}
	g.states[key] = &kuismathState{a: a, b: b, op: op, answer: answer, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🧮 Berapa %d %s %d?", a, op, b)
	}
	return fmt.Sprintf("🧮 Berapa %d %s %d? (%s)", a, op, b, diff)
}

func (g *GameManager) AnswerKuismath(key string, answer int) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*kuismathState)
	if !ok {
		return "Belum ada soal. Mulai dengan .kuismath", true, false
	}
	delete(g.states, key)
	if answer == s.answer {
		return "🎉 Benar!", true, true
	}
	return fmt.Sprintf("Salah. Jawabannya %d.", s.answer), true, false
}

type tebakEntry struct {
	clue string
	word string
}

var tebakBank = []tebakEntry{
	{"Tempat tinggal", "rumah"},
	{"Kendaraan roda dua", "sepeda"},
	{"Cahaya di langit malam", "bulan"},
	{"Hewan yang mengeong", "kucing"},
	{"Alat untuk menulis", "pensil"},
	{"Tempat menyimpan buku", "rak"},
	{"Air yang turun dari langit", "hujan"},
	{"Raja hutan", "singa"},
	{"Buah berwarna kuning", "pisang"},
	{"Ibu dari ayah dan ibu", "nenek"},
}

var tebakBankMedium = []tebakEntry{
	{"Alat elektronik untuk bekerja", "komputer"},
	{"Tempat belajar murid", "sekolah"},
	{"Ibu kota Indonesia", "jakarta"},
	{"Lengkungan warna-warni setelah hujan", "pelangi"},
	{"Orang yang menangkap ikan", "nelayan"},
	{"Mainan yang diterbangkan pakai tali", "layangan"},
	{"Kegiatan gerak badan", "olahraga"},
	{"Anggota keluarga besar", "keluarga"},
	{"Bintang di pagi hari", "matahari"},
	{"Alat transportasi roda empat", "mobil"},
	{"Tempat menonton dokter gigi", "klinik"},
	{"Buah yang bisa dibuat jus jeruk", "jeruk"},
}

var tebakBankHard = []tebakEntry{
	{"Ilmu tentang bilangan dan hitungan", "matematika"},
	{"Negara kepulauan terbesar di Asia Tenggara", "indonesia"},
	{"Tempat banyak buku untuk dibaca", "perpustakaan"},
	{"Keadaan tetap seimbang", "keseimbangan"},
	{"Pengalaman hidup yang berharga", "pengalaman"},
	{"Perasaan sangat senang dan bahagia", "kebahagiaan"},
	{"Perjalanan penuh petualangan seru", "petualangan"},
	{"Rancangan bangunan oleh arsitek", "arsitektur"},
	{"Ruangan untuk riset ilmiah", "laboratorium"},
	{"Rencana rahasia yang disusun diam-diam", "konspirasi"},
	{"Pemberontakan melawan kekuasaan", "pemberontakan"},
	{"Kecerdasan buatan yang canggih", "kecerdasan"},
}

func (g *GameManager) StartTebak(key string) string {
	return g.StartTebakDiff(key, DifficultySedang, 0)
}

// StartTebakDiff memulai tebak kata dengan bank kata per level: mudah kata
// pendek (bank lama), sedang kata menengah, sulit kata panjang.
func (g *GameManager) StartTebakDiff(key string, diff Difficulty, stake int64) string {
	bank := tebakBank
	switch diff {
	case DifficultyMudah:
		bank = tebakBank
	case DifficultySulit:
		bank = tebakBankHard
	default:
		bank = tebakBankMedium
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := bank[g.rng.Intn(len(bank))]
	letters := []rune(e.word)
	g.rng.Shuffle(len(letters), func(i, j int) { letters[i], letters[j] = letters[j], letters[i] })
	g.states[key] = &tebakState{answer: e.word, clue: e.clue, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🔤 Tebak kata: %s\nPetunjuk: %s\nKirim jawabanmu (atau .tebak <jawaban>).", string(letters), e.clue)
	}
	return fmt.Sprintf("🔤 Tebak kata (%s): %s\nPetunjuk: %s\nKirim jawabanmu (atau .tebak <jawaban>).", diff, string(letters), e.clue)
}

func normalizeWord(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func (g *GameManager) AnswerTebak(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*tebakState)
	if !ok {
		return "Belum ada game tebak kata. Mulai dengan .tebak", true, false
	}
	s.upd = g.now()
	if normalizeWord(answer) == s.answer {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Jawabannya %s.", s.answer), true, true
	}
	return "❌ Salah, coba lagi!", false, false
}

var katlaWords = []string{
	"rumah", "makan", "minum", "jalan", "tulis", "bunga", "hujan", "bulan", "kamar", "pintu",
	"kursi", "teman", "kakak", "sabun", "angin", "pasir", "manis", "pahit", "pedas", "hijau",
	"merah", "putih", "hitam", "malam", "siang", "waktu", "tahun", "detik", "menit", "cepat",
	"besar", "kecil", "lebar", "berat", "lemah", "takut", "sedih", "marah", "tidur", "duduk",
	"murid", "kelas", "kertas", "papan", "angka", "huruf", "musik", "suara", "warna", "garis",
	"bulat", "kotak", "harga", "pasar", "masak", "dapur", "gelas", "garpu", "pisau", "taman",
	"pohon", "tanah", "danau", "bukit", "pulau", "singa", "gajah", "katak", "mulut", "kulit",
	"darah", "badan", "tubuh", "ayam", "kuda",
}

func isFiveLetters(s string) bool {
	if len(s) != 5 {
		return false
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// WordleFeedback memberi umpan balik katla: 🟩 tepat, 🟨 ada di posisi lain, ⬛ tidak ada.
func WordleFeedback(guess, answer string) string {
	guessR := []rune(guess)
	ansR := []rune(answer)
	if len(guessR) != len(ansR) {
		return ""
	}
	out := make([]rune, len(guessR))
	counts := map[rune]int{}
	for i, r := range ansR {
		if guessR[i] == r {
			out[i] = '🟩'
		} else {
			counts[r]++
		}
	}
	for i, r := range guessR {
		if out[i] == '🟩' {
			continue
		}
		if counts[r] > 0 {
			out[i] = '🟨'
			counts[r]--
		} else {
			out[i] = '⬛'
		}
	}
	return string(out)
}

func (g *GameManager) StartKatla(key string) string {
	return g.StartKatlaDiff(key, DifficultySedang, 0)
}

// StartKatlaDiff memulai katla dengan kesempatan per level: mudah 8,
// sedang 6, sulit 4.
func (g *GameManager) StartKatlaDiff(key string, diff Difficulty, stake int64) string {
	maxAttempts := maxKatlaAttempts
	switch diff {
	case DifficultyMudah:
		maxAttempts = 8
	case DifficultySulit:
		maxAttempts = 4
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	word := katlaWords[g.rng.Intn(len(katlaWords))]
	g.states[key] = &katlaState{answer: word, maxAttempts: maxAttempts, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🟩 Katla: tebak kata 5 huruf dalam %d kesempatan.\nKirim tebakanmu (atau .katla <kata>).", maxAttempts)
	}
	return fmt.Sprintf("🟩 Katla (%s): tebak kata 5 huruf dalam %d kesempatan.\nKirim tebakanmu (atau .katla <kata>).", diff, maxAttempts)
}

func (g *GameManager) GuessKatla(key, word string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*katlaState)
	if !ok {
		return "Belum ada game katla. Mulai dengan .katla", true, false
	}
	w := normalizeWord(word)
	if !isFiveLetters(w) {
		return "Kata harus 5 huruf (a-z).", false, false
	}
	s.upd = g.now()
	s.guesses = append(s.guesses, w)
	var sb strings.Builder
	for _, guess := range s.guesses {
		sb.WriteString(WordleFeedback(guess, s.answer))
		sb.WriteByte('\n')
	}
	maxAttempts := s.maxAttempts
	if maxAttempts <= 0 {
		maxAttempts = maxKatlaAttempts
	}
	if w == s.answer {
		delete(g.states, key)
		return sb.String() + "🎉 Benar!", true, true
	}
	if len(s.guesses) >= maxAttempts {
		delete(g.states, key)
		return sb.String() + fmt.Sprintf("Kesempatan habis. Jawabannya %s.", s.answer), true, false
	}
	return sb.String() + fmt.Sprintf("Sisa %d kesempatan.", maxAttempts-len(s.guesses)), false, false
}

var hangmanWords = []string{
	"komputer", "sekolah", "belajar", "indonesia", "jakarta", "matematika", "olahraga", "keluarga",
	"teman", "kucing", "anjing", "burung", "sepeda", "kendaraan", "pantai", "gunung", "sungai",
	"bintang", "mentari", "pelangi", "gitar", "layangan", "perahu", "nelayan", "petani",
}

var hangmanWordsEasy = []string{
	"teman", "kucing", "anjing", "burung", "pantai", "gunung", "sungai", "gitar",
	"perahu", "petani", "bulan", "matahari", "sekolah",
}

var hangmanWordsHard = []string{
	"matematika", "indonesia", "perpustakaan", "keseimbangan", "petualangan",
	"laboratorium", "pemberontakan", "olahraga", "keluarga", "kendaraan",
	"kecerdasan", "arsitektur",
}

func maskWord(word string, used map[rune]bool) string {
	out := make([]rune, 0, len(word)*2)
	for _, r := range word {
		if used[r] {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
		out = append(out, ' ')
	}
	return strings.TrimSpace(string(out))
}

func (g *GameManager) StartHangman(key string) string {
	return g.StartHangmanDiff(key, DifficultySedang, 0)
}

// StartHangmanDiff memulai hangman dengan kata dan batas salah per level:
// mudah kata pendek (8 salah), sedang (6 salah), sulit kata panjang (4 salah).
func (g *GameManager) StartHangmanDiff(key string, diff Difficulty, stake int64) string {
	bank := hangmanWords
	maxWrong := maxHangmanWrong
	switch diff {
	case DifficultyMudah:
		bank, maxWrong = hangmanWordsEasy, 8
	case DifficultySulit:
		bank, maxWrong = hangmanWordsHard, 4
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	word := bank[g.rng.Intn(len(bank))]
	g.states[key] = &hangmanState{word: word, used: map[rune]bool{}, maxWrong: maxWrong, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🎯 Hangman: %s\nKirim satu huruf (atau .hangman <huruf/kata>). Kesempatan salah %d.", maskWord(word, map[rune]bool{}), maxWrong)
	}
	return fmt.Sprintf("🎯 Hangman (%s): %s\nKirim satu huruf (atau .hangman <huruf/kata>). Kesempatan salah %d.", diff, maskWord(word, map[rune]bool{}), maxWrong)
}

func (g *GameManager) GuessHangman(key, guess string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*hangmanState)
	if !ok {
		return "Belum ada game hangman. Mulai dengan .hangman", true, false
	}
	in := []rune(strings.ToLower(strings.TrimSpace(guess)))
	if len(in) == 0 {
		return "Kirim satu huruf atau kata.", false, false
	}
	s.upd = g.now()
	if len(in) == 1 {
		r := in[0]
		if !unicode.IsLetter(r) {
			return "Kirim huruf yang valid.", false, false
		}
		if s.used[r] {
			return "Huruf itu sudah ditebak.", false, false
		}
		s.used[r] = true
		if !strings.ContainsRune(s.word, r) {
			s.wrong = append(s.wrong, string(r))
		}
	} else {
		word := string(in)
		if word == s.word {
			delete(g.states, key)
			return fmt.Sprintf("🎉 Benar! Katanya %s.", s.word), true, true
		}
		s.wrong = append(s.wrong, word)
	}

	if allRevealed(s.word, s.used) {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Katanya %s.", s.word), true, true
	}
	maxWrong := s.maxWrong
	if maxWrong <= 0 {
		maxWrong = maxHangmanWrong
	}
	if len(s.wrong) >= maxWrong {
		delete(g.states, key)
		return fmt.Sprintf("Kesempatan habis. Jawabannya %s.", s.word), true, false
	}
	status := fmt.Sprintf("🎯 %s\nSalah: %s (%d/%d)", maskWord(s.word, s.used), strings.Join(s.wrong, " "), len(s.wrong), maxWrong)
	return status, false, false
}

func allRevealed(word string, used map[rune]bool) bool {
	for _, r := range word {
		if !used[r] {
			return false
		}
	}
	return true
}

type familyEntry struct {
	question string
	answers  []string
}

var familyBank = []familyEntry{
	{"Sebutkan warna dasar", []string{"merah", "biru", "kuning", "hijau", "putih", "hitam"}},
	{"Sebutkan buah berwarna merah", []string{"apel", "semangka", "stroberi", "tomat", "ceri"}},
	{"Sebutkan hewan peliharaan", []string{"kucing", "anjing", "ikan", "burung", "kelinci"}},
	{"Sebutkan alat tulis", []string{"pensil", "pulpen", "penghapus", "penggaris", "buku"}},
	{"Sebutkan makanan khas Indonesia", []string{"rendang", "sate", "nasi goreng", "soto", "bakso"}},
}

func (g *GameManager) StartFamily100(key string) string {
	return g.StartFamily100Diff(key, DifficultySedang, 0)
}

// StartFamily100Diff memulai family100 per level; sulit membatasi jawaban
// salah (5 meleset = kalah), mudah/sedang tanpa batas salah seperti dulu.
func (g *GameManager) StartFamily100Diff(key string, diff Difficulty, stake int64) string {
	maxWrong := 0
	if diff == DifficultySulit {
		maxWrong = 5
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := familyBank[g.rng.Intn(len(familyBank))]
	g.states[key] = &familyState{answers: e.answers, found: map[string]bool{}, maxWrong: maxWrong, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("👨‍👩‍👧‍👦 Family 100: %s\nAda %d jawaban. Kirim jawabanmu!", e.question, len(e.answers))
	}
	return fmt.Sprintf("👨‍👩‍👧‍👦 Family 100 (%s): %s\nAda %d jawaban. Kirim jawabanmu!", diff, e.question, len(e.answers))
}

func (g *GameManager) GuessFamily100(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*familyState)
	if !ok {
		return "Belum ada game family100. Mulai dengan .family100", true, false
	}
	a := normalizeWord(answer)
	s.upd = g.now()
	matched := false
	for _, want := range s.answers {
		if a == want {
			matched = true
			break
		}
	}
	if !matched {
		s.wrong++
		if s.maxWrong > 0 && s.wrong >= s.maxWrong {
			delete(g.states, key)
			return fmt.Sprintf("Kesempatan habis! Jawaban yang belum ketemu: %s", strings.Join(s.answers, ", ")), true, false
		}
		if s.maxWrong > 0 {
			return fmt.Sprintf("❌ Belum tepat! Sisa %d kesempatan salah.", s.maxWrong-s.wrong), false, false
		}
		return "❌ Belum tepat, coba lagi!", false, false
	}
	if s.found[a] {
		return "sudah disebut sebelumnya.", false, false
	}
	s.found[a] = true
	if len(s.found) == len(s.answers) {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Semua jawaban ditemukan (%d/%d)!", len(s.found), len(s.answers)), true, true
	}
	var names []string
	for _, want := range s.answers {
		if s.found[want] {
			names = append(names, want)
		}
	}
	return fmt.Sprintf("✅ Benar! (%d/%d)\nDitemukan: %s", len(s.found), len(s.answers), strings.Join(names, ", ")), false, false
}

func renderTTT(b [9]byte) string {
	cell := func(i int) string {
		if b[i] == 0 {
			return strconv.Itoa(i + 1)
		}
		return string(b[i])
	}
	rows := [3]string{
		fmt.Sprintf(" %s | %s | %s", cell(0), cell(1), cell(2)),
		fmt.Sprintf(" %s | %s | %s", cell(3), cell(4), cell(5)),
		fmt.Sprintf(" %s | %s | %s", cell(6), cell(7), cell(8)),
	}
	return rows[0] + "\n---+---+---\n" + rows[1] + "\n---+---+---\n" + rows[2]
}

var tttLines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

func tttWinner(b [9]byte) byte {
	for _, l := range tttLines {
		if b[l[0]] != 0 && b[l[0]] == b[l[1]] && b[l[1]] == b[l[2]] {
			return b[l[0]]
		}
	}
	return 0
}

func tttFull(b [9]byte) bool {
	for _, c := range b {
		if c == 0 {
			return false
		}
	}
	return true
}

func (g *GameManager) StartTicTacToe(key string) string {
	return g.StartTicTacToeDiff(key, DifficultySedang, 0)
}

// StartTicTacToeDiff memulai tic-tac-toe per level: mudah bot acak, sedang
// bot heuristik (menang/blokir/tengah), sulit bot minimax (tidak terkalahkan).
func (g *GameManager) StartTicTacToeDiff(key string, diff Difficulty, stake int64) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	s := &tttState{diff: diff, upd: g.now()}
	g.states[key] = s
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return "❌⭕ Tic-tac-toe melawan bot. Kamu X.\n" + renderTTT(s.board) + "\nKirim posisi 1-9 (atau .ttc <1-9>)."
	}
	return fmt.Sprintf("❌⭕ Tic-tac-toe melawan bot (%s). Kamu X.\n%s\nKirim posisi 1-9 (atau .ttc <1-9>).", diff, renderTTT(s.board))
}

func (g *GameManager) MoveTicTacToe(key string, pos int) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*tttState)
	if !ok {
		return "Belum ada game tic-tac-toe. Mulai dengan .tictactoe", true, false
	}
	idx := pos - 1
	if idx < 0 || idx > 8 || s.board[idx] != 0 {
		return "Posisi tidak valid atau sudah terisi. Pilih 1-9 yang kosong.", false, false
	}
	s.upd = g.now()
	s.board[idx] = 'X'
	if tttWinner(s.board) == 'X' {
		delete(g.states, key)
		return renderTTT(s.board) + "\n🎉 Kamu menang!", true, true
	}
	if tttFull(s.board) {
		delete(g.states, key)
		return renderTTT(s.board) + "\n🤝 Seri!", true, false
	}
	bot := g.tttBotMoveDiff(s.board, s.diff)
	s.board[bot] = 'O'
	if tttWinner(s.board) == 'O' {
		delete(g.states, key)
		return renderTTT(s.board) + "\n😢 Bot menang!", true, false
	}
	if tttFull(s.board) {
		delete(g.states, key)
		return renderTTT(s.board) + "\n🤝 Seri!", true, false
	}
	return renderTTT(s.board) + "\nGiliranmu (X): .ttc <1-9>", false, false
}

func (g *GameManager) tttBotMove(b [9]byte) int {
	return g.tttBotMoveDiff(b, DifficultySedang)
}

func (g *GameManager) tttBotMoveDiff(b [9]byte, diff Difficulty) int {
	switch diff {
	case DifficultyMudah:
		var free []int
		for i, c := range b {
			if c == 0 {
				free = append(free, i)
			}
		}
		return free[g.rng.Intn(len(free))]
	case DifficultySulit:
		return tttBestMove(b)
	}
	// cari langkah menang untuk O
	for i := 0; i < 9; i++ {
		if b[i] != 0 {
			continue
		}
		b[i] = 'O'
		win := tttWinner(b) == 'O'
		b[i] = 0
		if win {
			return i
		}
	}
	// cegah X menang
	for i := 0; i < 9; i++ {
		if b[i] != 0 {
			continue
		}
		b[i] = 'X'
		win := tttWinner(b) == 'X'
		b[i] = 0
		if win {
			return i
		}
	}
	if b[4] == 0 {
		return 4
	}
	var free []int
	for i, c := range b {
		if c == 0 {
			free = append(free, i)
		}
	}
	return free[g.rng.Intn(len(free))]
}

// tttMinimax mengevaluasi papan dari sisi O (bot): menang cepat lebih baik.
func tttMinimax(b [9]byte, depth int, isMax bool) int {
	w := tttWinner(b)
	if w == 'O' {
		return 10 - depth
	}
	if w == 'X' {
		return depth - 10
	}
	if tttFull(b) {
		return 0
	}
	if isMax {
		best := -100
		for i := 0; i < 9; i++ {
			if b[i] != 0 {
				continue
			}
			b[i] = 'O'
			best = max(best, tttMinimax(b, depth+1, false))
			b[i] = 0
		}
		return best
	}
	best := 100
	for i := 0; i < 9; i++ {
		if b[i] != 0 {
			continue
		}
		b[i] = 'X'
		best = min(best, tttMinimax(b, depth+1, true))
		b[i] = 0
	}
	return best
}

func tttBestMove(b [9]byte) int {
	bestScore, bestIdx := -100, -1
	for i := 0; i < 9; i++ {
		if b[i] != 0 {
			continue
		}
		b[i] = 'O'
		score := tttMinimax(b, 0, false)
		b[i] = 0
		if score > bestScore {
			bestScore, bestIdx = score, i
		}
	}
	return bestIdx
}

// normalizeGuess merapikan jawaban teks: huruf kecil dan spasi dirapatkan.
func normalizeGuess(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func matchGuess(got string, answers []string) bool {
	g := normalizeGuess(got)
	for _, a := range answers {
		if g == normalizeGuess(a) {
			return true
		}
	}
	return false
}

type kuisEntry struct {
	question string
	options  []string
	answer   int
}

var kuisBank = []kuisEntry{
	{"Ibu kota Indonesia?", []string{"Jakarta", "Bandung", "Surabaya", "Medan"}, 0},
	{"Planet terdekat dari Matahari?", []string{"Merkurius", "Venus", "Bumi", "Mars"}, 0},
	{"Berapa hasil 7 x 8?", []string{"54", "56", "64", "48"}, 1},
	{"Hewan yang dikenal sebagai raja hutan?", []string{"Singa", "Harimau", "Gajah", "Serigala"}, 0},
	{"Mata uang Jepang?", []string{"Yen", "Won", "Yuan", "Baht"}, 0},
	{"Gunung tertinggi di dunia?", []string{"Everest", "Kilimanjaro", "Fuji", "Rinjani"}, 0},
	{"Organ tubuh yang memompa darah?", []string{"Jantung", "Paru-paru", "Hati", "Ginjal"}, 0},
	{"Bahasa pemrograman yang dibuat Google?", []string{"Go", "Java", "Ruby", "PHP"}, 0},
	{"Benua terluas di dunia?", []string{"Asia", "Afrika", "Eropa", "Amerika"}, 0},
	{"Proklamasi kemerdekaan Indonesia dibacakan tahun?", []string{"1945", "1944", "1946", "1949"}, 0},
	{"Alat musik angklung berasal dari daerah?", []string{"Jawa Barat", "Jawa Tengah", "Bali", "Sumatra Barat"}, 0},
	{"Jumlah pemain sepak bola dalam satu tim di lapangan?", []string{"11", "10", "12", "9"}, 0},
	{"Warna campuran biru dan kuning?", []string{"Hijau", "Ungu", "Oranye", "Cokelat"}, 0},
	{"Sungai terpanjang di dunia?", []string{"Nil", "Amazon", "Yangtze", "Mississippi"}, 0},
	{"Bahan utama pembuatan kertas?", []string{"Kayu", "Kapas", "Plastik", "Kaca"}, 0},
}

var kuisBankEasy = []kuisEntry{
	{"Warna langit yang cerah?", []string{"Biru", "Merah", "Hijau", "Kuning"}, 0},
	{"Hewan yang menggonggong?", []string{"Anjing", "Kucing", "Semut", "Ikan"}, 0},
	{"Berapa hasil 2 + 2?", []string{"3", "4", "5", "6"}, 1},
	{"Buah kuning yang melengkung?", []string{"Apel", "Pisang", "Anggur", "Jeruk"}, 1},
	{"Lawan dari kata panas?", []string{"Dingin", "Hangat", "Terik", "Panas"}, 0},
	{"Burung yang tidak bisa terbang?", []string{"Elang", "Penguin", "Merpati", "Gagak"}, 1},
	{"Air yang membeku menjadi?", []string{"Es", "Uap", "Kabut", "Hujan"}, 0},
	{"Ibu kota Jawa Barat?", []string{"Semarang", "Bandung", "Surabaya", "Yogyakarta"}, 1},
	{"Jumlah hari seminggu?", []string{"5", "6", "7", "8"}, 2},
	{"Hewan berkantung dari Australia?", []string{"Koala", "Kangguru", "Panda", "Beruang"}, 1},
}

var kuisBankHard = []kuisEntry{
	{"Planet dengan cincin paling mencolok?", []string{"Saturnus", "Jupiter", "Uranus", "Neptunus"}, 0},
	{"Simbol kimia untuk emas?", []string{"Au", "Ag", "Fe", "Cu"}, 0},
	{"Jumlah sisi segi enam (heksagon)?", []string{"6", "5", "7", "8"}, 0},
	{"Ibu kota Australia?", []string{"Canberra", "Sydney", "Melbourne", "Perth"}, 0},
	{"Gas yang diserap tumbuhan untuk fotosintesis?", []string{"Karbon dioksida", "Oksigen", "Nitrogen", "Hidrogen"}, 0},
	{"Berapa hasil 15 x 16?", []string{"240", "230", "250", "224"}, 0},
	{"Selat antara Jawa dan Sumatra?", []string{"Selat Sunda", "Selat Bali", "Selat Lombok", "Selat Karimata"}, 0},
	{"Unsur kimia dengan simbol O?", []string{"Oksigen", "Osmium", "Uranium", "Timbal"}, 0},
	{"Tahun runtuhnya Tembok Berlin?", []string{"1989", "1991", "1985", "1979"}, 0},
	{"Penemu bola lampu pijar yang dipatenkan?", []string{"Thomas Edison", "Nikola Tesla", "Alexander Graham Bell", "Guglielmo Marconi"}, 0},
}

func (g *GameManager) StartKuis(key string) string {
	return g.StartKuisDiff(key, DifficultySedang, 0)
}

// StartKuisDiff memulai kuis dengan bank soal per level.
func (g *GameManager) StartKuisDiff(key string, diff Difficulty, stake int64) string {
	bank := kuisBank
	switch diff {
	case DifficultyMudah:
		bank = kuisBankEasy
	case DifficultySulit:
		bank = kuisBankHard
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := bank[g.rng.Intn(len(bank))]
	order := g.rng.Perm(len(e.options))
	options := make([]string, len(e.options))
	answer := 0
	for i, idx := range order {
		options[i] = e.options[idx]
		if idx == e.answer {
			answer = i
		}
	}
	g.states[key] = &kuisState{options: options, answer: answer, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	var sb strings.Builder
	if diff == DifficultySedang {
		sb.WriteString("❓ Kuis: " + e.question + "\n")
	} else {
		sb.WriteString(fmt.Sprintf("❓ Kuis (%s): %s\n", diff, e.question))
	}
	for i, opt := range options {
		fmt.Fprintf(&sb, "%c. %s\n", rune('A'+i), opt)
	}
	sb.WriteString("Jawab dengan huruf (A-D) atau .kuis <jawaban>.")
	return sb.String()
}

func kuisIndex(s *kuisState, text string) (int, bool) {
	t := strings.ToUpper(strings.TrimSpace(text))
	if len(t) == 1 {
		if t[0] >= 'A' && t[0] <= 'Z' && int(t[0]-'A') < len(s.options) {
			return int(t[0] - 'A'), true
		}
		if t[0] >= '1' && t[0] <= '9' && int(t[0]-'1') < len(s.options) {
			return int(t[0] - '1'), true
		}
	}
	for i, opt := range s.options {
		if normalizeGuess(opt) == normalizeGuess(text) {
			return i, true
		}
	}
	return 0, false
}

func (g *GameManager) AnswerKuis(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*kuisState)
	if !ok {
		return "Belum ada kuis. Mulai dengan .kuis", true, false
	}
	idx, valid := kuisIndex(s, answer)
	if !valid {
		return "Jawab dengan huruf A-D.", false, false
	}
	s.upd = g.now()
	delete(g.states, key)
	correct := string(rune('A'+s.answer)) + ". " + s.options[s.answer]
	if idx == s.answer {
		return "🎉 Benar! Jawaban: " + correct, true, true
	}
	return "❌ Salah. Jawaban yang benar: " + correct, true, false
}

type lontongEntry struct {
	question string
	answers  []string
	joke     string
}

var lontongBank = []lontongEntry{
	{"Bulan apa yang punya 28 hari?", []string{"semua"}, "Semua bulan punya tanggal 28, ada yang sampai 30 atau 31."},
	{"Apa yang terus naik tapi tidak pernah turun?", []string{"umur"}, "Umur terus bertambah, tidak pernah turun."},
	{"Makin banyak diambil, makin besar. Apa itu?", []string{"lubang"}, "Tanah yang diambil meninggalkan lubang yang makin besar."},
	{"Huruf apa yang ada di tengah kata 'bulan'?", []string{"l", "huruf l"}, "B-U-L-A-N, huruf tengahnya L."},
	{"Apa yang bisa dipecahkan tapi tidak bisa dipegang?", []string{"rekor"}, "Rekor bisa dipecahkan."},
	{"Apa yang selalu di depanmu tapi tidak bisa kamu lihat?", []string{"masa depan"}, "Masa depan selalu di depan."},
	{"Apa yang basah saat mengeringkan?", []string{"handuk"}, "Handuk mengeringkan badan dengan cara menjadi basah."},
	{"Apa yang punya banyak gigi tapi tidak bisa menggigit?", []string{"sisir"}, "Sisir punya banyak gigi."},
	{"Apa yang berjalan tapi tidak punya kaki?", []string{"jam"}, "Jam terus berjalan tanpa kaki."},
	{"Apa yang punya kepala dan ekor tapi tidak punya badan?", []string{"koin"}, "Koin punya sisi kepala dan ekor."},
	{"Apa yang selalu datang tapi tidak pernah tiba?", []string{"besok"}, "Besok selalu datang, tapi tidak pernah benar-benar tiba."},
	{"Apa yang bisa pecah tanpa disentuh?", []string{"janji"}, "Janji bisa pecah."},
	{"Apa yang semakin terbakar semakin kecil?", []string{"lilin"}, "Lilin makin pendek saat terbakar."},
}

func (g *GameManager) StartCaklontong(key string) string {
	return g.StartCaklontongDiff(key, DifficultySedang, 0)
}

// StartCaklontongDiff memulai caklontong dengan kesempatan per level:
// mudah 5, sedang 3, sulit 1.
func (g *GameManager) StartCaklontongDiff(key string, diff Difficulty, stake int64) string {
	maxTries := attemptsForDifficulty(diff, 5, maxLontongAttempts, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := lontongBank[g.rng.Intn(len(lontongBank))]
	g.states[key] = &lontongState{answers: e.answers, joke: e.joke, maxTries: maxTries, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🤔 Caklontong: %s\nKirim jawabanmu (maks. %d kesempatan) atau .caklontong <jawaban>.", e.question, maxTries)
	}
	return fmt.Sprintf("🤔 Caklontong (%s): %s\nKirim jawabanmu (maks. %d kesempatan) atau .caklontong <jawaban>.", diff, e.question, maxTries)
}

func (g *GameManager) AnswerCaklontong(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*lontongState)
	if !ok {
		return "Belum ada game caklontong. Mulai dengan .caklontong", true, false
	}
	s.upd = g.now()
	s.tries++
	maxTries := s.maxTries
	if maxTries <= 0 {
		maxTries = maxLontongAttempts
	}
	if matchGuess(answer, s.answers) {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Jawabannya: %s\n😆 %s", s.answers[0], s.joke), true, true
	}
	if s.tries >= maxTries {
		delete(g.states, key)
		return fmt.Sprintf("Kesempatan habis. Jawabannya: %s\n😆 %s", s.answers[0], s.joke), true, false
	}
	return fmt.Sprintf("❌ Belum tepat! Sisa %d kesempatan.", maxTries-s.tries), false, false
}

type emojiEntry struct {
	clue    string
	answers []string
}

var emojiBank = []emojiEntry{
	{"☀️🌻", []string{"bunga matahari"}},
	{"🌧️🏹", []string{"pelangi"}},
	{"🧊🏔️", []string{"gunung es"}},
	{"🦁🌊", []string{"singa laut"}},
	{"🐝🍯", []string{"madu", "sarang madu"}},
	{"🍚🍳", []string{"nasi goreng"}},
	{"🐄🥛", []string{"susu sapi", "susu"}},
	{"🌋🔥", []string{"gunung berapi", "gunung api"}},
	{"👑🦁", []string{"raja hutan", "singa"}},
	{"🍋🍵", []string{"teh lemon", "lemon tea"}},
	{"🌳🏠", []string{"rumah pohon"}},
	{"🥚🍳", []string{"telur dadar", "telur goreng"}},
	{"🐔🍗", []string{"ayam goreng", "ayam"}},
}

func (g *GameManager) StartTebakEmoji(key string) string {
	return g.StartTebakEmojiDiff(key, DifficultySedang, 0)
}

// StartTebakEmojiDiff memulai tebak emoji dengan kesempatan per level:
// mudah 5, sedang 3, sulit 1.
func (g *GameManager) StartTebakEmojiDiff(key string, diff Difficulty, stake int64) string {
	maxTries := attemptsForDifficulty(diff, 5, maxEmojiAttempts, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := emojiBank[g.rng.Intn(len(emojiBank))]
	g.states[key] = &emojiState{answers: e.answers, maxTries: maxTries, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🧩 Tebak emoji: %s\nKirim jawabanmu (maks. %d kesempatan) atau .tebakemoji <jawaban>.", e.clue, maxTries)
	}
	return fmt.Sprintf("🧩 Tebak emoji (%s): %s\nKirim jawabanmu (maks. %d kesempatan) atau .tebakemoji <jawaban>.", diff, e.clue, maxTries)
}

func (g *GameManager) AnswerTebakEmoji(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*emojiState)
	if !ok {
		return "Belum ada game tebak emoji. Mulai dengan .tebakemoji", true, false
	}
	s.upd = g.now()
	s.tries++
	maxTries := s.maxTries
	if maxTries <= 0 {
		maxTries = maxEmojiAttempts
	}
	if matchGuess(answer, s.answers) {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Jawabannya: %s.", s.answers[0]), true, true
	}
	if s.tries >= maxTries {
		delete(g.states, key)
		return fmt.Sprintf("Kesempatan habis. Jawabannya: %s.", s.answers[0]), true, false
	}
	return fmt.Sprintf("❌ Belum tepat! Sisa %d kesempatan.", maxTries-s.tries), false, false
}

type benderaEntry struct {
	flag    string
	name    string
	aliases []string
}

var benderaBank = []benderaEntry{
	{"🇮🇩", "Indonesia", nil},
	{"🇯🇵", "Jepang", []string{"japan"}},
	{"🇰🇷", "Korea Selatan", []string{"korsel", "korea", "south korea"}},
	{"🇮🇳", "India", nil},
	{"🇦🇺", "Australia", nil},
	{"🇧🇷", "Brasil", []string{"brazil"}},
	{"🇬🇧", "Inggris", []string{"uk", "britania raya", "united kingdom"}},
	{"🇫🇷", "Prancis", []string{"perancis", "france"}},
	{"🇩🇪", "Jerman", []string{"germany"}},
	{"🇮🇹", "Italia", []string{"italy"}},
	{"🇪🇸", "Spanyol", []string{"spain"}},
	{"🇳🇱", "Belanda", []string{"netherlands", "holland"}},
	{"🇸🇦", "Arab Saudi", []string{"saudi", "saudi arabia"}},
	{"🇪🇬", "Mesir", []string{"egypt"}},
	{"🇹🇷", "Turki", []string{"turkey"}},
	{"🇹🇭", "Thailand", nil},
	{"🇻🇳", "Vietnam", nil},
	{"🇵🇭", "Filipina", []string{"philippines"}},
	{"🇲🇾", "Malaysia", nil},
	{"🇸🇬", "Singapura", []string{"singapore"}},
	{"🇺🇸", "Amerika Serikat", []string{"amerika", "usa", "us", "as", "united states"}},
	{"🇨🇦", "Kanada", []string{"canada"}},
	{"🇲🇽", "Meksiko", []string{"mexico"}},
	{"🇷🇺", "Rusia", []string{"russia"}},
	{"🇨🇳", "China", []string{"tiongkok", "cina"}},
	{"🇬🇷", "Yunani", []string{"greece"}},
	{"🇸🇪", "Swedia", []string{"sweden"}},
	{"🇵🇹", "Portugal", nil},
	{"🇦🇷", "Argentina", nil},
	{"🇳🇿", "Selandia Baru", []string{"new zealand"}},
}

func (g *GameManager) StartTebakBendera(key string) string {
	return g.StartTebakBenderaDiff(key, DifficultySedang, 0)
}

// StartTebakBenderaDiff memulai tebak bendera dengan kesempatan per level:
// mudah 5, sedang 3, sulit 1.
func (g *GameManager) StartTebakBenderaDiff(key string, diff Difficulty, stake int64) string {
	maxTries := attemptsForDifficulty(diff, 5, maxBenderaAttempts, 1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()
	e := benderaBank[g.rng.Intn(len(benderaBank))]
	g.states[key] = &benderaState{name: e.name, aliases: e.aliases, maxTries: maxTries, upd: g.now()}
	g.rewards[key] = gamePayout(diff, stake)
	if diff == DifficultySedang {
		return fmt.Sprintf("🚩 Bendera negara apa ini? %s\nKirim nama negaranya (maks. %d kesempatan) atau .tebakbendera <nama>.", e.flag, maxTries)
	}
	return fmt.Sprintf("🚩 Bendera negara apa ini? %s (%s)\nKirim nama negaranya (maks. %d kesempatan) atau .tebakbendera <nama>.", e.flag, diff, maxTries)
}

func (g *GameManager) AnswerTebakBendera(key, answer string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*benderaState)
	if !ok {
		return "Belum ada game tebak bendera. Mulai dengan .tebakbendera", true, false
	}
	s.upd = g.now()
	s.tries++
	maxTries := s.maxTries
	if maxTries <= 0 {
		maxTries = maxBenderaAttempts
	}
	if matchGuess(answer, append([]string{s.name}, s.aliases...)) {
		delete(g.states, key)
		return fmt.Sprintf("🎉 Benar! Itu bendera %s.", s.name), true, true
	}
	if s.tries >= maxTries {
		delete(g.states, key)
		return fmt.Sprintf("Kesempatan habis. Itu bendera %s.", s.name), true, false
	}
	return fmt.Sprintf("❌ Bukan, coba lagi! Sisa %d kesempatan.", maxTries-s.tries), false, false
}

// HandleText memproses jawaban game berupa teks biasa. handled=false berarti
// teks bukan jawaban game yang sedang berjalan.
func (g *GameManager) HandleText(key, text string) (reply string, handled, done, won bool) {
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
		n, err := strconv.Atoi(text)
		if err != nil {
			return "", false, false, false
		}
		reply, done, won = g.GuessTebakAngka(key, n)
		return reply, true, done, won
	case *kuismathState:
		n, err := strconv.Atoi(text)
		if err != nil {
			return "", false, false, false
		}
		reply, done, won = g.AnswerKuismath(key, n)
		return reply, true, done, won
	case *tebakState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		reply, done, won = g.AnswerTebak(key, text)
		return reply, true, done, won
	case *katlaState:
		w := normalizeWord(text)
		if !isFiveLetters(w) {
			return "", false, false, false
		}
		reply, done, won = g.GuessKatla(key, text)
		return reply, true, done, won
	case *hangmanState:
		r := []rune(text)
		if len(r) > 30 {
			return "", false, false, false
		}
		reply, done, won = g.GuessHangman(key, text)
		return reply, true, done, won
	case *familyState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		reply, done, won = g.GuessFamily100(key, text)
		return reply, true, done, won
	case *tttState:
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 9 {
			return "", false, false, false
		}
		reply, done, won = g.MoveTicTacToe(key, n)
		return reply, true, done, won
	case *kuisState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		if _, valid := kuisIndex(state.(*kuisState), text); !valid {
			return "", false, false, false
		}
		reply, done, won = g.AnswerKuis(key, text)
		return reply, true, done, won
	case *lontongState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		reply, done, won = g.AnswerCaklontong(key, text)
		return reply, true, done, won
	case *emojiState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		reply, done, won = g.AnswerTebakEmoji(key, text)
		return reply, true, done, won
	case *benderaState:
		if len([]rune(text)) > 40 {
			return "", false, false, false
		}
		reply, done, won = g.AnswerTebakBendera(key, text)
		return reply, true, done, won
	case *bankGameState:
		if len([]rune(text)) > 80 {
			return "", false, false, false
		}
		reply, done, won = g.AnswerBankGame(key, text)
		return reply, true, done, won
	}
	return "", false, false, false
}

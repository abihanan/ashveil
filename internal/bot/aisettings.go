package bot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"ashveil/internal/ai"
	"ashveil/internal/config"
	"ashveil/internal/db"
	"ashveil/internal/search"
)

const (
	settingAIChat          = "aichat"
	settingAIChatTTS       = "aichat_tts"
	settingAINames         = "ainames"
	settingAIPersonalities = "aipersonalities"

	maxAINames            = 5
	maxAINameRunes        = 20
	maxAIPersonalityRunes = 300

	personalityDirPath      = "personalities"
	personalityLegacyPath   = "personalities.md"
	personalityFileExt      = ".md"
	maxFilePersonalityRunes = 12000
	personalityDisplayRunes = 300
)

// aiSettings adalah satu-satunya modul untuk setting AI, nama AI, kepribadian,
// profiles, dan menyerahkan konfigurasi lengkap ke ai.Client lewat Configure.
type aiSettings struct {
	cfg            config.Config
	settings       db.SettingsStore
	profiles       db.ProfileStore
	searcher       search.Searcher
	reader         search.PageReader
	personalityDir string // kosong = folder personalities di folder kerja/binary
	legacyPersona  string // kosong = personalities.md di folder kerja/binary
}

func newAISettings(cfg config.Config, settings db.SettingsStore, profiles db.ProfileStore) *aiSettings {
	return &aiSettings{cfg: cfg, settings: settings, profiles: profiles}
}

// chatEnabled default-nya on; hanya setting "off" yang mematikan chat AI.
func (s *aiSettings) chatEnabled() bool {
	if s == nil || s.settings == nil {
		return true
	}
	v, err := s.settings.GetSetting(settingAIChat)
	if err != nil {
		fmt.Println("[error] baca setting aichat:", err)
		return true
	}
	return v != "off"
}

func (s *aiSettings) setChatEnabled(on bool) error {
	return s.settings.SetSetting(settingAIChat, onOff(on))
}

// chatTTS default-nya off; hanya setting "on" yang mengirim balasan chat AI
// sebagai pesan suara.
func (s *aiSettings) chatTTS() bool {
	if s == nil || s.settings == nil {
		return false
	}
	v, err := s.settings.GetSetting(settingAIChatTTS)
	if err != nil {
		fmt.Println("[error] baca setting aichat_tts:", err)
		return false
	}
	return v == "on"
}

func (s *aiSettings) setChatTTS(on bool) error {
	return s.settings.SetSetting(settingAIChatTTS, onOff(on))
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func (s *aiSettings) defaultAIName() string {
	if s != nil {
		if n := strings.TrimSpace(s.cfg.NamaBot); n != "" {
			return n
		}
	}
	return config.DefaultNamaBot
}

// names mengembalikan nama AI aktif; default-nya NAMABOT.
func (s *aiSettings) names() []string {
	if s != nil && s.settings != nil {
		v, err := s.settings.GetSetting(settingAINames)
		if err != nil {
			fmt.Println("[error] baca setting ainames:", err)
		} else if names, nerr := normalizeAINames(v); nerr == nil {
			return names
		}
	}
	return []string{s.defaultAIName()}
}

func (s *aiSettings) saveNames(names []string) error {
	return s.settings.SetSetting(settingAINames, strings.Join(names, ","))
}

func (s *aiSettings) resetNames() error {
	return s.settings.SetSetting(settingAINames, "")
}

// normalizeAINames merapikan daftar nama AI (dipisah koma/titik koma/baris baru),
// membuang duplikat tanpa peduli huruf besar-kecil, dan membatasi jumlahnya.
func normalizeAINames(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		name := strings.Join(strings.Fields(p), " ")
		if name == "" {
			continue
		}
		if strings.HasPrefix(name, ".") {
			return nil, fmt.Errorf("nama AI tidak boleh diawali titik")
		}
		if utf8.RuneCountInString(name) > maxAINameRunes {
			return nil, fmt.Errorf("nama AI maksimal %d karakter", maxAINameRunes)
		}
		hasWord := false
		for _, r := range name {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				hasWord = true
				break
			}
		}
		if !hasWord {
			return nil, fmt.Errorf("nama AI harus memuat huruf atau angka")
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nama AI kosong")
	}
	if len(out) > maxAINames {
		return nil, fmt.Errorf("maksimal %d nama AI", maxAINames)
	}
	return out, nil
}

func normalizePersonalityText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// personalities membaca peta nama AI (huruf kecil) -> kepribadian dari setting.
func (s *aiSettings) personalities() map[string]string {
	out := map[string]string{}
	if s == nil || s.settings == nil {
		return out
	}
	raw, err := s.settings.GetSetting(settingAIPersonalities)
	if err != nil {
		fmt.Println("[error] baca setting aipersonalities:", err)
		return out
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	var stored map[string]string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		fmt.Println("[error] format setting aipersonalities rusak:", err)
		return out
	}
	return cleanPersonalities(stored)
}

func cleanPersonalities(items map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range items {
		key := strings.ToLower(strings.TrimSpace(k))
		val := normalizePersonalityText(v)
		if key != "" && val != "" {
			out[key] = val
		}
	}
	return out
}

func (s *aiSettings) savePersonalities(items map[string]string) error {
	clean := cleanPersonalities(items)
	if len(clean) == 0 {
		return s.settings.SetSetting(settingAIPersonalities, "")
	}
	data, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	return s.settings.SetSetting(settingAIPersonalities, string(data))
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// personalityDirPath mencari folder personalities di folder kerja lalu di
// samping binary, supaya systemd dengan working directory lain tetap menemukannya.
func (s *aiSettings) personalityDirPath() string {
	if s != nil && s.personalityDir != "" {
		return s.personalityDir
	}
	if dirExists(personalityDirPath) {
		return personalityDirPath
	}
	if exe, err := os.Executable(); err == nil {
		if candidate := filepath.Join(filepath.Dir(exe), personalityDirPath); dirExists(candidate) {
			return candidate
		}
	}
	return personalityDirPath
}

// legacyPersonalityPath mengembalikan lokasi personalities.md lama sebagai
// cadangan kalau folder personalities/ belum punya file untuk nama tersebut.
func (s *aiSettings) legacyPersonalityPath() string {
	if s != nil && s.legacyPersona != "" {
		return s.legacyPersona
	}
	if fileExists(personalityLegacyPath) {
		return personalityLegacyPath
	}
	if exe, err := os.Executable(); err == nil {
		if candidate := filepath.Join(filepath.Dir(exe), personalityLegacyPath); fileExists(candidate) {
			return candidate
		}
	}
	return personalityLegacyPath
}

// personalitySlug memetakan nama AI ke nama file yang aman: huruf kecil,
// spasi/garis bawah jadi tanda hubung, karakter lain dibuang.
func personalitySlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '\t' || r == '-' || r == '_':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func findPersonalityFile(dir, slug string) string {
	if slug == "" {
		return ""
	}
	exact := filepath.Join(dir, slug+personalityFileExt)
	if fileExists(exact) {
		return exact
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(e.Name(), slug+personalityFileExt) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func normalizePersonalityFileContent(content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	lines := strings.Split(content, "\n")
	if len(lines) > 0 {
		first := strings.TrimSpace(strings.TrimLeft(lines[0], " \t"))
		if strings.HasPrefix(first, "# ") {
			heading := strings.TrimSpace(strings.TrimRight(strings.TrimPrefix(first, "# "), "# "))
			if i := strings.Index(heading, " - "); i >= 0 && strings.EqualFold(strings.TrimSpace(heading[:i]), "personalities.md") {
				content = strings.Join(lines[1:], "\n")
			}
		}
	}
	return strings.TrimSpace(content)
}

func personalitySourcePaths(sources map[string]string) string {
	seen := map[string]bool{}
	var list []string
	for _, p := range sources {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		list = append(list, p)
	}
	sort.Strings(list)
	return strings.Join(list, ", ")
}

func (s *aiSettings) hasPersonalityFiles() bool {
	if fileExists(s.legacyPersonalityPath()) {
		return true
	}
	entries, err := os.ReadDir(s.personalityDirPath())
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), personalityFileExt) {
			return true
		}
	}
	return false
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func truncateRunesEllipsis(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
}

// parsePersonalityMarkdown memetakan personalities.md ke kepribadian per nama AI (kunci huruf kecil)
// dengan format "# PERSONALITIES.md - Nama" atau "## Nama"; nama yang tidak aktif diabaikan.
func parsePersonalityMarkdown(content string, names []string) map[string]string {
	out := map[string]string{}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	current := ""
	mode := "" // "h1" (## = isi) atau "h2" (## harus nama AI)
	var buf []string
	flush := func() {
		if current == "" {
			return
		}
		if text := strings.TrimSpace(strings.Join(buf, "\n")); text != "" {
			out[current] = truncateRunes(text, maxFilePersonalityRunes)
		}
		buf = buf[:0]
	}
	headingText := func(trimmed, prefix string) string {
		return strings.TrimRight(strings.TrimSpace(strings.TrimPrefix(trimmed, prefix)), "# ")
	}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		switch {
		case trimmed == "#" || strings.HasPrefix(trimmed, "# "):
			flush()
			heading := headingText(trimmed, "#")
			if i := strings.Index(heading, " - "); i >= 0 && strings.EqualFold(strings.TrimSpace(heading[:i]), "personalities.md") {
				heading = strings.TrimSpace(heading[i+3:])
			}
			current, mode = "", ""
			if name := findAIName(heading, names); name != "" {
				current, mode = strings.ToLower(name), "h1"
			}
			continue
		case trimmed == "##" || strings.HasPrefix(trimmed, "## "):
			heading := headingText(trimmed, "##")
			if name := findAIName(heading, names); name != "" {
				flush()
				current, mode = strings.ToLower(name), "h2"
				continue
			}
			if mode == "h1" && current != "" {
				buf = append(buf, line)
				continue
			}
			flush()
			current, mode = "", ""
			continue
		}
		if current != "" {
			buf = append(buf, line)
		}
	}
	flush()
	return out
}

// loadPersonalityBodies membaca satu file per nama AI di folder personalities/
// lalu personalities.md lama sebagai cadangan. File di folder menimpa cadangan,
// dan hanya nama AI aktif yang dibaca.
func (s *aiSettings) loadPersonalityBodies() (map[string]string, map[string]string) {
	bodies := map[string]string{}
	sources := map[string]string{}
	names := s.names()
	if legacy := s.legacyPersonalityPath(); fileExists(legacy) {
		data, err := os.ReadFile(legacy)
		if err != nil {
			fmt.Println("[error] baca personalities.md:", err)
		} else {
			for k, v := range parsePersonalityMarkdown(string(data), names) {
				bodies[k] = v
				sources[k] = legacy
			}
		}
	}
	dir := s.personalityDirPath()
	for _, name := range names {
		key := strings.ToLower(strings.TrimSpace(name))
		path := findPersonalityFile(dir, personalitySlug(name))
		if key == "" || path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Println("[error] baca kepribadian:", path, err)
			continue
		}
		body := normalizePersonalityFileContent(string(data))
		if body == "" {
			continue
		}
		if utf8.RuneCountInString(body) > maxFilePersonalityRunes {
			fmt.Printf("[warn] kepribadian %s melebihi %d rune, dipotong\n", name, maxFilePersonalityRunes)
		}
		bodies[key] = truncateRunes(body, maxFilePersonalityRunes)
		sources[key] = path
	}
	return bodies, sources
}

// loadPersonalityMarkdown adalah pembungkus isi kepribadian per nama.
func (s *aiSettings) loadPersonalityMarkdown() map[string]string {
	bodies, _ := s.loadPersonalityBodies()
	return bodies
}

// effectivePersonalities menggabungkan kepribadian dari perintah dengan file
// kepribadian; isi file menimpa nama yang sama.
func (s *aiSettings) effectivePersonalities() map[string]string {
	out := s.personalities()
	for k, v := range s.loadPersonalityMarkdown() {
		out[k] = v
	}
	return out
}

var defaultAIPersonalities = map[string]string{
	"ashveil": "Detektif tajam dan tenang ala Honkai: Star Rail. Suka menganalisis detail, logis, agak misterius, dan sesekali menyelipkan pengamatan cerdas layaknya penyelidik kasus.",
	"jarvis":  "Asisten AI elegan, sopan, dan presisi ala J.A.R.V.I.S. dari Iron Man. Berbicara rapi dengan humor kering khas Inggris, sigap membantu, dan memanggil pengguna dengan hormat (mis. Tuan/Nona/Bos).",
}

// ensureDefaultPersonas mengisi nama (Ashveil, Jarvis) dan kepribadian bawaan
// jika belum pernah diatur di database.
func (s *aiSettings) ensureDefaultPersonas() {
	if s == nil || s.settings == nil {
		return
	}
	if v, err := s.settings.GetSetting(settingAINames); err == nil && strings.TrimSpace(v) == "" {
		if err := s.settings.SetSetting(settingAINames, "Ashveil,Jarvis"); err != nil {
			fmt.Println("[error] simpan nama AI default:", err)
		}
	}
	if v, err := s.settings.GetSetting(settingAIPersonalities); err == nil && strings.TrimSpace(v) == "" {
		if err := s.savePersonalities(defaultAIPersonalities); err != nil {
			fmt.Println("[error] simpan kepribadian AI default:", err)
		}
	}
}

// prunePersonalities membuang kepribadian untuk nama yang sudah tidak aktif.
func prunePersonalities(items map[string]string, names []string) map[string]string {
	keep := make(map[string]bool, len(names))
	for _, n := range names {
		keep[strings.ToLower(strings.TrimSpace(n))] = true
	}
	out := make(map[string]string, len(items))
	for k, v := range items {
		if keep[k] {
			out[k] = v
		}
	}
	return out
}

// syncWithNames membuang kepribadian milik nama yang sudah tidak aktif.
func (s *aiSettings) syncWithNames() {
	personas := s.personalities()
	pruned := prunePersonalities(personas, s.names())
	if len(pruned) != len(personas) {
		if err := s.savePersonalities(pruned); err != nil {
			fmt.Println("[error] simpan kepribadian setelah ganti nama:", err)
		}
	}
}

func findAIName(raw string, names []string) string {
	for _, n := range names {
		if strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(raw)) {
			return strings.TrimSpace(n)
		}
	}
	return ""
}

// matchAINamePrefix mencocokkan nama AI di awal argumen (bisa terdiri dari
// beberapa kata) dan mengembalikan sisa teks setelahnya.
func matchAINamePrefix(raw string, names []string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	runes := []rune(trimmed)
	best := ""
	bestLen := 0
	for _, n := range names {
		nr := []rune(strings.TrimSpace(n))
		if len(nr) == 0 || len(nr) > len(runes) {
			continue
		}
		if !strings.EqualFold(string(runes[:len(nr)]), string(nr)) {
			continue
		}
		if len(nr) < len(runes) && !unicode.IsSpace(runes[len(nr)]) {
			continue
		}
		if len(nr) > bestLen {
			best = strings.TrimSpace(n)
			bestLen = len(nr)
		}
	}
	if best == "" {
		return "", ""
	}
	return best, strings.TrimSpace(string(runes[bestLen:]))
}

// buildConfig menyusun konfigurasi AI lengkap dari setting yang tersimpan.
func (s *aiSettings) buildConfig(menu, menuSummary string) ai.Config {
	return ai.Config{
		Menu:          menu,
		MenuSummary:   menuSummary,
		DataFile:      "data.md",
		Names:         s.names(),
		Personalities: s.personalities(),
		Bodies:        s.loadPersonalityMarkdown(),
		TTSModel:      s.cfg.OpenRouterTTSModel,
		TTSVoice:      s.cfg.OpenRouterTTSVoice,
		OpenRouterKey: s.cfg.OpenRouterAPIKey,
		DefaultName:   s.defaultAIName(),
		Searcher:      s.searcher,
		Reader:        s.reader,
	}
}

// apply menyusun konfigurasi AI lengkap dari setting yang tersimpan lalu
// menyerahkannya ke ai.Client dalam satu panggilan.
func (s *aiSettings) apply(client *ai.Client, menu, menuSummary string) {
	if client == nil {
		return
	}
	client.Configure(s.buildConfig(menu, menuSummary))
}

// profileFor menyusun profil pengguna sebagai teks konteks untuk AI.
func (s *aiSettings) profileFor(userID string) string {
	if s == nil || s.profiles == nil {
		return ""
	}
	p, ok, err := s.profiles.GetAIProfile(userID)
	if err != nil {
		fmt.Println("[error] baca profil AI:", err)
		return ""
	}
	if !ok {
		return ""
	}
	var lines []string
	if p.Nickname != "" {
		lines = append(lines, "Nama panggilan: "+p.Nickname)
	}
	if p.Preferences != "" {
		lines = append(lines, "Preferensi: "+p.Preferences)
	}
	if p.Notes != "" {
		lines = append(lines, "Catatan: "+p.Notes)
	}
	return strings.Join(lines, "\n")
}

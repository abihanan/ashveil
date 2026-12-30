package bot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"ashveil/internal/ai"
	"ashveil/internal/config"
	"ashveil/internal/db"
)

const (
	settingAIChat          = "aichat"
	settingAIChatTTS       = "aichat_tts"
	settingAINames         = "ainames"
	settingAIPersonalities = "aipersonalities"

	maxAINames            = 5
	maxAINameRunes        = 20
	maxAIPersonalityRunes = 300

	personalityFilePath     = "personalities.md"
	maxFilePersonalityRunes = 12000
	personalityDisplayRunes = 300
)

// aiSettings adalah satu-satunya modul yang membaca/menulis setting AI
// (aichat, aichat_tts, ainames, aipersonalities), nama AI, kepribadian dari
// personalities.md, dan profil AI pengguna; lalu menyerahkan konfigurasi
// lengkap ke ai.Client lewat satu Configure.
type aiSettings struct {
	cfg             config.Config
	settings        db.SettingsStore
	profiles        db.ProfileStore
	personalityFile string // kosong = personalities.md di folder kerja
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

func (s *aiSettings) personalityPath() string {
	if s != nil && s.personalityFile != "" {
		return s.personalityFile
	}
	if fileExists(personalityFilePath) {
		return personalityFilePath
	}
	// Bot yang dijalankan dari working directory lain (mis. systemd di VPS)
	// tetap menemukan file di samping binary-nya.
	if exe, err := os.Executable(); err == nil {
		if candidate := filepath.Join(filepath.Dir(exe), personalityFilePath); fileExists(candidate) {
			return candidate
		}
	}
	return personalityFilePath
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

// parsePersonalityMarkdown memetakan isi personalities.md ke kepribadian per
// nama AI (kunci huruf kecil). Dua format didukung:
//   - "# PERSONALITIES.md - Jarvis" lalu subbagian "## Identity", "## Tone", dst.
//     (heading "##" di dalam format ini adalah isi, bukan nama baru)
//   - "## Jarvis" langsung sebagai nama bagian.
//
// Bagian untuk nama yang tidak aktif diabaikan.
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

// loadPersonalityMarkdown membaca personalities.md; file tidak ada = kosong.
func (s *aiSettings) loadPersonalityMarkdown() map[string]string {
	data, err := os.ReadFile(s.personalityPath())
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Println("[error] baca personalities.md:", err)
		}
		return map[string]string{}
	}
	return parsePersonalityMarkdown(string(data), s.names())
}

// effectivePersonalities menggabungkan kepribadian dari perintah dengan file
// personalities.md; bagian file menimpa nama yang sama.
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

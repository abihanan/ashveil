package bot

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ashveil/internal/config"
	"ashveil/internal/db"
)

func newTestAISettings(t *testing.T, cfg config.Config) (*aiSettings, *db.DB) {
	t.Helper()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return newAISettings(cfg, store, store), store
}

func TestNormalizeAINames(t *testing.T) {
	got, err := normalizeAINames(" Nova, ashveil ;  NOVA \n Ash  Veil ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Nova", "ashveil", "Ash Veil"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("normalize = %#v, mau %#v", got, want)
	}
	for _, raw := range []string{"", " , ; ", ".Nova", "---", "123456789012345678901", "a,b,c,d,e,f"} {
		if _, err := normalizeAINames(raw); err == nil {
			t.Errorf("normalizeAINames(%q) harus error", raw)
		}
	}
}

func TestMatchAINamePrefix(t *testing.T) {
	names := []string{"Ashveil", "Nova", "Ash Veil"}
	cases := []struct {
		raw, name, rest string
	}{
		{"Nova ceria dan suka bercanda", "Nova", "ceria dan suka bercanda"},
		{"ashveil tenang", "Ashveil", "tenang"},
		{"Ash Veil suka kopi", "Ash Veil", "suka kopi"},
		{"Nova2 ceria", "", ""},
		{"Lain ceria", "", ""},
		{"Nova", "Nova", ""},
	}
	for _, c := range cases {
		name, rest := matchAINamePrefix(c.raw, names)
		if name != c.name || rest != c.rest {
			t.Errorf("matchAINamePrefix(%q) = (%q, %q), mau (%q, %q)", c.raw, name, rest, c.name, c.rest)
		}
	}
}

func TestAIPersonalitiesSetting(t *testing.T) {
	s, _ := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})

	if got := s.personalities(); len(got) != 0 {
		t.Errorf("default persona = %#v", got)
	}
	if err := s.savePersonalities(map[string]string{"Nova": "  ceria   dan suka bercanda ", "ashveil": "tenang"}); err != nil {
		t.Fatal(err)
	}
	got := s.personalities()
	if got["nova"] != "ceria dan suka bercanda" || got["ashveil"] != "tenang" {
		t.Errorf("persona tersimpan = %#v", got)
	}
	pruned := prunePersonalities(got, []string{"Nova"})
	if len(pruned) != 1 || pruned["nova"] == "" {
		t.Errorf("prune = %#v", pruned)
	}
	if err := s.savePersonalities(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if got := s.personalities(); len(got) != 0 {
		t.Errorf("setelah reset = %#v", got)
	}
}

func TestAINamesSetting(t *testing.T) {
	s, store := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})

	if got := s.names(); !reflect.DeepEqual(got, []string{"Ashveil"}) {
		t.Errorf("default = %#v", got)
	}
	if err := store.SetSetting(settingAINames, "Nova,Ashveil"); err != nil {
		t.Fatal(err)
	}
	if got := s.names(); !reflect.DeepEqual(got, []string{"Nova", "Ashveil"}) {
		t.Errorf("setting = %#v", got)
	}
	if err := store.SetSetting(settingAINames, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.names(); !reflect.DeepEqual(got, []string{"Ashveil"}) {
		t.Errorf("reset = %#v", got)
	}
}

func TestParsePersonalityMarkdown(t *testing.T) {
	names := []string{"Ashveil", "Nova"}
	content := "# Judul diabaikan\n" +
		"teks sebelum heading diabaikan\n\n" +
		"## nova\nCeria dan hangat.\n- suka bercanda\n### Gaya\nSingkat.\n\n" +
		"## Lain\nbagian ini diabaikan\n\n" +
		"## Ashveil ##\nTenang.\n\n" +
		"# Penutup\ntidak ikut\n"
	got := parsePersonalityMarkdown(content, names)
	if want := "Ceria dan hangat.\n- suka bercanda\n### Gaya\nSingkat."; got["nova"] != want {
		t.Errorf("nova = %q, mau %q", got["nova"], want)
	}
	if got["ashveil"] != "Tenang." {
		t.Errorf("ashveil = %q, mau %q", got["ashveil"], "Tenang.")
	}
	if _, ok := got["lain"]; ok {
		t.Errorf("nama tidak terdaftar ikut terbaca: %#v", got)
	}
}

func TestParsePersonalityMarkdownLevel1(t *testing.T) {
	names := []string{"Ashveil", "Jarvis"}
	content := "# PERSONALITIES.md - Jarvis\n\n" +
		"## Identity\nKamu Jarvis.\n\n## Tone\nTenang dan formal.\n\n" +
		"# PERSONALITIES.md - Ashveil\n\n## Identitas\nKamu Ashveil.\n\n" +
		"# PERSONALITIES.md - Lain\n## Identity\ndiabaikan\n"
	got := parsePersonalityMarkdown(content, names)
	if want := "## Identity\nKamu Jarvis.\n\n## Tone\nTenang dan formal."; got["jarvis"] != want {
		t.Errorf("jarvis = %q, mau %q", got["jarvis"], want)
	}
	if want := "## Identitas\nKamu Ashveil."; got["ashveil"] != want {
		t.Errorf("ashveil = %q, mau %q", got["ashveil"], want)
	}
	if _, ok := got["lain"]; ok {
		t.Errorf("nama tidak terdaftar ikut terbaca: %#v", got)
	}
}

func TestEffectivePersonalitiesFolderOverrides(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "nova.md"), []byte("Dari file.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "jarvis.md"), []byte("Diabaikan.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, store := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})
	s.personalityDir = dir
	s.legacyPersona = filepath.Join(t.TempDir(), "personalities.md")
	if err := store.SetSetting(settingAINames, "Nova,Ashveil"); err != nil {
		t.Fatal(err)
	}
	if err := s.savePersonalities(map[string]string{"nova": "Dari perintah", "ashveil": "Tenang"}); err != nil {
		t.Fatal(err)
	}
	got := s.effectivePersonalities()
	if got["nova"] != "Dari file." {
		t.Errorf("nova = %q, mau file menimpa perintah", got["nova"])
	}
	if got["ashveil"] != "Tenang" {
		t.Errorf("ashveil = %q, mau tetap dari perintah", got["ashveil"])
	}
	if _, ok := got["jarvis"]; ok {
		t.Errorf("nama tidak aktif ikut terbaca: %#v", got)
	}
}

func TestPersonalityFolderOverridesLegacy(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "personalities")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(base, "personalities.md")
	if err := os.WriteFile(legacy, []byte("## Nova\nLama.\n\n## Ashveil\nLegacy.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nova.md"), []byte("Baru.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ashveil.md"), []byte("# PERSONALITIES.md - Ashveil\n\n## Identity\nDari folder.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, store := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})
	s.personalityDir = dir
	s.legacyPersona = legacy
	if err := store.SetSetting(settingAINames, "Nova,Ashveil"); err != nil {
		t.Fatal(err)
	}
	bodies, sources := s.loadPersonalityBodies()
	if bodies["nova"] != "Baru." {
		t.Errorf("nova = %q, mau dari folder", bodies["nova"])
	}
	if want := "## Identity\nDari folder."; bodies["ashveil"] != want {
		t.Errorf("ashveil = %q, mau %q", bodies["ashveil"], want)
	}
	if sources["nova"] != filepath.Join(dir, "nova.md") {
		t.Errorf("sumber nova = %q", sources["nova"])
	}
	if sources["ashveil"] != filepath.Join(dir, "ashveil.md") {
		t.Errorf("sumber ashveil = %q", sources["ashveil"])
	}
}

func TestPersonalitySlug(t *testing.T) {
	cases := map[string]string{
		"Jarvis":   "jarvis",
		"Ash Veil": "ash-veil",
		"Nova_2":   "nova-2",
		"../evil":  "evil",
		"!!!":      "",
	}
	for in, want := range cases {
		if got := personalitySlug(in); got != want {
			t.Errorf("personalitySlug(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestEnsureDefaultAIPersonas(t *testing.T) {
	s, store := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})
	s.ensureDefaultPersonas()

	wantNames := []string{"Ashveil", "Jarvis"}
	if got := s.names(); !reflect.DeepEqual(got, wantNames) {
		t.Errorf("names = %#v, mau %#v", got, wantNames)
	}
	personas := s.personalities()
	if personas["ashveil"] == "" || personas["jarvis"] == "" || personas["ashveil"] == personas["jarvis"] {
		t.Errorf("personas tidak terpisah dengan benar: %#v", personas)
	}

	// Tidak menimpa pengaturan kustom owner
	_ = store.SetSetting(settingAINames, "Custom")
	s.ensureDefaultPersonas()
	if got := s.names(); !reflect.DeepEqual(got, []string{"Custom"}) {
		t.Errorf("setting kustom tertimpa: %#v", got)
	}
}

func TestPersonalityDirOverride(t *testing.T) {
	s := newAISettings(config.Config{}, nil, nil)
	s.personalityDir = "x/personalities"
	s.legacyPersona = "x/personalities.md"
	if got := s.personalityDirPath(); got != "x/personalities" {
		t.Errorf("personalityDirPath override = %q, mau x/personalities", got)
	}
	if got := s.legacyPersonalityPath(); got != "x/personalities.md" {
		t.Errorf("legacyPersonalityPath override = %q, mau x/personalities.md", got)
	}
	if fileExists("x/y.md") {
		t.Error("fileExists untuk path tidak ada harus false")
	}
}

func TestAISettingsSyncWithNamesPrunes(t *testing.T) {
	s, store := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})
	if err := store.SetSetting(settingAINames, "Nova,Ashveil"); err != nil {
		t.Fatal(err)
	}
	if err := s.savePersonalities(map[string]string{"nova": "ceria", "jarvis": "formal"}); err != nil {
		t.Fatal(err)
	}
	if err := s.saveNames([]string{"Nova"}); err != nil {
		t.Fatal(err)
	}
	s.syncWithNames()
	got := s.personalities()
	if len(got) != 1 || got["nova"] != "ceria" {
		t.Errorf("personas setelah prune = %#v", got)
	}
}

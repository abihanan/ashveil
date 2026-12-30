package bot

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ashveil/internal/config"
	"ashveil/internal/db"
)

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
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	b := &bot{db: store, cfg: config.Config{NamaBot: "Ashveil"}}

	if got := b.aiPersonalities(); len(got) != 0 {
		t.Errorf("default persona = %#v", got)
	}
	if err := b.saveAIPersonalities(map[string]string{"Nova": "  ceria   dan suka bercanda ", "ashveil": "tenang"}); err != nil {
		t.Fatal(err)
	}
	got := b.aiPersonalities()
	if got["nova"] != "ceria dan suka bercanda" || got["ashveil"] != "tenang" {
		t.Errorf("persona tersimpan = %#v", got)
	}
	pruned := prunePersonalities(got, []string{"Nova"})
	if len(pruned) != 1 || pruned["nova"] == "" {
		t.Errorf("prune = %#v", pruned)
	}
	if err := b.saveAIPersonalities(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if got := b.aiPersonalities(); len(got) != 0 {
		t.Errorf("setelah reset = %#v", got)
	}
}

func TestAINamesSetting(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	b := &bot{db: store, cfg: config.Config{NamaBot: "Ashveil"}}

	if got := b.aiNames(); !reflect.DeepEqual(got, []string{"Ashveil"}) {
		t.Errorf("default = %#v", got)
	}
	if err := store.SetSetting(settingAINames, "Nova,Ashveil"); err != nil {
		t.Fatal(err)
	}
	if got := b.aiNames(); !reflect.DeepEqual(got, []string{"Nova", "Ashveil"}) {
		t.Errorf("setting = %#v", got)
	}
	if err := store.SetSetting(settingAINames, ""); err != nil {
		t.Fatal(err)
	}
	if got := b.aiNames(); !reflect.DeepEqual(got, []string{"Ashveil"}) {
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

func TestEffectivePersonalitiesFileOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "personalities.md")
	if err := os.WriteFile(path, []byte("# X\n\n## Nova\nDari file.\n\n## Jarvis\nDiabaikan.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	b := &bot{db: store, cfg: config.Config{NamaBot: "Ashveil"}, personalityFile: path}
	if err := store.SetSetting(settingAINames, "Nova,Ashveil"); err != nil {
		t.Fatal(err)
	}
	if err := b.saveAIPersonalities(map[string]string{"nova": "Dari perintah", "ashveil": "Tenang"}); err != nil {
		t.Fatal(err)
	}
	got := b.effectivePersonalities()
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

func TestEnsureDefaultAIPersonas(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	b := &bot{db: store, cfg: config.Config{NamaBot: "Ashveil"}}
	b.ensureDefaultAIPersonas()

	wantNames := []string{"Ashveil", "Jarvis"}
	if got := b.aiNames(); !reflect.DeepEqual(got, wantNames) {
		t.Errorf("names = %#v, mau %#v", got, wantNames)
	}
	personas := b.aiPersonalities()
	if personas["ashveil"] == "" || personas["jarvis"] == "" || personas["ashveil"] == personas["jarvis"] {
		t.Errorf("personas tidak terpisah dengan benar: %#v", personas)
	}

	// Tidak menimpa pengaturan kustom owner
	_ = store.SetSetting(settingAINames, "Custom")
	b.ensureDefaultAIPersonas()
	if got := b.aiNames(); !reflect.DeepEqual(got, []string{"Custom"}) {
		t.Errorf("setting kustom tertimpa: %#v", got)
	}
}

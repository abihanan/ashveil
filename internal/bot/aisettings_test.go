package bot

import (
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/ai"
	"ashveil/internal/config"
)

func lastSentText(t *testing.T, wa *fakeWA) string {
	t.Helper()
	if len(wa.sent) == 0 {
		t.Fatal("tidak ada pesan terkirim")
	}
	return wa.sent[len(wa.sent)-1].GetExtendedTextMessage().GetText()
}

func TestAISettingsBuildConfigIncludesAllFields(t *testing.T) {
	s, _ := newTestAISettings(t, config.Config{
		NamaBot:            "Ashveil",
		OpenRouterAPIKey:   "kunci-or",
		OpenRouterTTSModel: "fish-audio/s3-pro:free",
		OpenRouterTTSVoice: "suara-uji",
	})
	if err := s.saveNames([]string{"Nova", "Ashveil"}); err != nil {
		t.Fatal(err)
	}
	if err := s.savePersonalities(map[string]string{"nova": "ceria", "ashveil": "tenang"}); err != nil {
		t.Fatal(err)
	}

	cfg := s.buildConfig("Perintah: .ping", "Ringkasan: .ping")
	if cfg.Menu != "Perintah: .ping" || cfg.MenuSummary != "Ringkasan: .ping" || cfg.DataFile != "data.md" {
		t.Errorf("menu/data = %+v", cfg)
	}
	if len(cfg.Names) != 2 || cfg.Names[0] != "Nova" || cfg.Names[1] != "Ashveil" {
		t.Errorf("names = %#v", cfg.Names)
	}
	if cfg.Personalities["nova"] != "ceria" || cfg.Personalities["ashveil"] != "tenang" {
		t.Errorf("personalities = %#v", cfg.Personalities)
	}
	if cfg.TTSModel != "fish-audio/s3-pro:free" || cfg.TTSVoice != "suara-uji" || cfg.OpenRouterKey != "kunci-or" {
		t.Errorf("tts/key = %q / %q / %q", cfg.TTSModel, cfg.TTSVoice, cfg.OpenRouterKey)
	}
	if cfg.DefaultName != "Ashveil" {
		t.Errorf("default name = %q", cfg.DefaultName)
	}
}

func TestAISettingsApplyKeepsClientUsable(t *testing.T) {
	s, _ := newTestAISettings(t, config.Config{NamaBot: "Ashveil"})
	c := ai.New("kunci", "model")
	s.apply(c, "Perintah: .ping", "Ringkasan: .ping")
	s.apply(nil, "Perintah: .ping", "Ringkasan: .ping")
	// apply dengan client nil tidak boleh panic; apply dengan client valid
	// menerapkan Config lengkap.
	if got := s.buildConfig("a", "b").Names; len(got) != 1 || got[0] != "Ashveil" {
		t.Errorf("names = %#v", got)
	}
}

func TestAIChatHandlerPersistsSetting(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.ai = ai.New("kunci", "model")
	b.aiSettings = newAISettings(b.cfg, b.settings, b.profiles)
	owner := types.NewJID("628111", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".aichat off", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "Chat AI sekarang OFF. Perintah lain tetap jalan." {
		t.Errorf("balasan .aichat off = %q", got)
	}
	if b.aiSettings.chatEnabled() {
		t.Error("aichat harus tersimpan off")
	}

	if err := b.processMessage(messageEvent(".aichat tts on", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "TTS balasan chat AI sekarang ON. Balasan chat AI (jawaban pendek) akan dikirim sebagai pesan suara." {
		t.Errorf("balasan .aichat tts on = %q", got)
	}
	if !b.aiSettings.chatTTS() {
		t.Error("aichat_tts harus tersimpan on")
	}
}

func TestSetNamaAIHandlerRefreshesClient(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.ai = ai.New("kunci", "model")
	b.aiSettings = newAISettings(b.cfg, b.settings, b.profiles)
	owner := types.NewJID("628111", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".setnamaai Nova, Ashveil", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "Nama AI sekarang: Nova, Ashveil" {
		t.Errorf("balasan .setnamaai = %q", got)
	}
	if got := b.aiSettings.names(); len(got) != 2 || got[0] != "Nova" {
		t.Errorf("names = %#v", got)
	}

	if err := b.processMessage(messageEvent(".setnamaai reset", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "Nama AI dikembalikan ke default: Ashveil" {
		t.Errorf("balasan reset = %q", got)
	}
}

func TestSetPersonalityHandlerPersistsAndDeletes(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.ai = ai.New("kunci", "model")
	b.aiSettings = newAISettings(b.cfg, b.settings, b.profiles)
	b.aiSettings.personalityDir = t.TempDir() + "/personalities"
	b.aiSettings.legacyPersona = t.TempDir() + "/personalities.md"
	owner := types.NewJID("628111", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".setpersonality Ashveil tenang dan formal", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "Kepribadian Ashveil disimpan: tenang dan formal" {
		t.Errorf("balasan simpan = %q", got)
	}
	if got := b.aiSettings.personalities()["ashveil"]; got != "tenang dan formal" {
		t.Errorf("kepribadian tersimpan = %q", got)
	}

	if err := b.processMessage(messageEvent(".setpersonality Ashveil hapus", owner)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); got != "Kepribadian Ashveil dihapus." {
		t.Errorf("balasan hapus = %q", got)
	}
	if _, ok := b.aiSettings.personalities()["ashveil"]; ok {
		t.Error("kepribadian Ashveil harus terhapus")
	}
}

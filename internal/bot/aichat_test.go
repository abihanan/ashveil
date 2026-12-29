package bot

import (
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/db"
)

func TestAIChatAllowed(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	b := &bot{db: store}
	group := types.NewJID("123", types.GroupServer)
	private := types.NewJID("628111", types.DefaultUserServer)

	if !b.aiChatAllowed(group, true) || !b.aiChatAllowed(private, false) {
		t.Fatal("default chat AI harus on")
	}

	if err := store.SetGroupSetting(group.ToNonAD().String(), "ai", false); err != nil {
		t.Fatal(err)
	}
	if b.aiChatAllowed(group, true) {
		t.Error("grup dengan ai off harus menolak chat AI")
	}
	if !b.aiChatAllowed(private, false) {
		t.Error("grup ai off tidak boleh mematikan chat pribadi")
	}

	if err := store.SetSetting(settingAIChat, "off"); err != nil {
		t.Fatal(err)
	}
	if b.aiChatAllowed(private, false) {
		t.Error("aichat off harus mematikan chat AI pribadi")
	}
	if b.aiChatAllowed(group, true) {
		t.Error("aichat off harus mematikan chat AI grup")
	}

	if err := store.SetSetting(settingAIChat, "on"); err != nil {
		t.Fatal(err)
	}
	if b.aiChatAllowed(group, true) {
		t.Error("pengaturan ai off grup harus tetap berlaku")
	}
}

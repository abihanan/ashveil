package bot

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/config"
	"ashveil/internal/db"
)

// fakeWA adalah adapter transport in-memory untuk tes handler.
type fakeWA struct {
	sent      []*waE2E.Message
	sentTo    []types.JID
	downloads [][]byte
	uploadErr error
	connected bool
	ownJID    types.JID
	ownLID    types.JID
}

func (f *fakeWA) SendMessage(ctx context.Context, to types.JID, msg *waE2E.Message) error {
	f.sent = append(f.sent, msg)
	f.sentTo = append(f.sentTo, to)
	return nil
}

func (f *fakeWA) Download(ctx context.Context, msg whatsmeow.DownloadableMessage) ([]byte, error) {
	if len(f.downloads) == 0 {
		return nil, errors.New("tidak ada media")
	}
	out := f.downloads[0]
	f.downloads = f.downloads[1:]
	return out, nil
}

func (f *fakeWA) Upload(ctx context.Context, plaintext []byte, appInfo whatsmeow.MediaType) (whatsmeow.UploadResponse, error) {
	if f.uploadErr != nil {
		return whatsmeow.UploadResponse{}, f.uploadErr
	}
	return whatsmeow.UploadResponse{URL: "https://example.invalid/upload", MediaKey: []byte("key")}, nil
}

func (f *fakeWA) IsConnected() bool { return f.connected }

func (f *fakeWA) GetGroupInfo(ctx context.Context, jid types.JID) (*types.GroupInfo, error) {
	return &types.GroupInfo{JID: jid}, nil
}

func (f *fakeWA) GetJoinedGroups(ctx context.Context) ([]*types.GroupInfo, error) { return nil, nil }

func (f *fakeWA) UpdateGroupParticipants(ctx context.Context, jid types.JID, participantChanges []types.JID, action whatsmeow.ParticipantChange) ([]types.GroupParticipant, error) {
	return nil, nil
}

func (f *fakeWA) SetGroupName(ctx context.Context, jid types.JID, name string) error { return nil }

func (f *fakeWA) SetGroupTopic(ctx context.Context, jid types.JID, previousID, newID, topic string) error {
	return nil
}

func (f *fakeWA) SetGroupPhoto(ctx context.Context, jid types.JID, avatar []byte) (string, error) {
	return "", nil
}

func (f *fakeWA) SetGroupLocked(ctx context.Context, jid types.JID, locked bool) error { return nil }

func (f *fakeWA) SetGroupAnnounce(ctx context.Context, jid types.JID, announce bool) error {
	return nil
}

func (f *fakeWA) GetGroupInviteLink(ctx context.Context, jid types.JID, reset bool) (string, error) {
	return "", nil
}

func (f *fakeWA) LeaveGroup(ctx context.Context, jid types.JID) error { return nil }

func (f *fakeWA) SendPresence(ctx context.Context, state types.Presence) error { return nil }

func (f *fakeWA) SubscribePresence(ctx context.Context, jid types.JID) error { return nil }

func (f *fakeWA) UpdateBlocklist(ctx context.Context, jid types.JID, action events.BlocklistChangeAction, dhash string) (*types.Blocklist, error) {
	return &types.Blocklist{}, nil
}

func (f *fakeWA) MarkRead(ctx context.Context, ids []types.MessageID, timestamp time.Time, chat, sender types.JID) error {
	return nil
}

func (f *fakeWA) OwnJID() types.JID { return f.ownJID }

func (f *fakeWA) OwnLID() types.JID { return f.ownLID }

func (f *fakeWA) PhoneForLID(ctx context.Context, jid types.JID) (types.JID, error) {
	return types.EmptyJID, errors.New("tidak ada mapping")
}

func (f *fakeWA) SetProfilePhoto(ctx context.Context, jpeg []byte) error { return nil }

func configForTest() config.Config {
	return config.Config{OwnerNumber: "628111", NamaBot: "Ashveil"}
}

func newTestBot(t *testing.T, wa *fakeWA) *bot {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	b := &bot{
		cfg:      config.Config{OwnerNumber: "628111", NamaBot: "Ashveil"},
		wa:       wa,
		presence: map[string]bool{},
		games:    commands.NewGameManager(),
		dbPath:   dbPath,
	}
	attachStore(b, store)
	return b
}

func messageEvent(text string, from types.JID) *events.Message {
	evt := &events.Message{}
	evt.Info.Chat = from
	evt.Info.Sender = from
	evt.Info.ID = "MSG1"
	evt.Message = &waE2E.Message{Conversation: &text}
	return evt
}

func TestHandleCommandPingThroughFakeTransport(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".ping", chat)); err != nil {
		t.Fatalf("processMessage: %v", err)
	}
	if len(wa.sent) != 1 {
		t.Fatalf("pesan terkirim = %d, mau 1", len(wa.sent))
	}
	if got := wa.sent[0].GetExtendedTextMessage().GetText(); got != "pong" {
		t.Errorf("balasan = %q, mau pong", got)
	}
	if wa.sentTo[0] != chat {
		t.Errorf("tujuan = %v, mau %v", wa.sentTo[0], chat)
	}
}

func TestHandleCommandUnknownPrivateReplies(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".tidakada", chat)); err != nil {
		t.Fatalf("processMessage: %v", err)
	}
	if len(wa.sent) != 1 {
		t.Fatalf("pesan terkirim = %d, mau 1", len(wa.sent))
	}
	if got := wa.sent[0].GetExtendedTextMessage().GetText(); got != "Perintah tidak dikenal. Ketik .menu untuk lihat daftar perintah." {
		t.Errorf("balasan tak dikenal = %q", got)
	}
}

func TestHandleCommandUnknownGroupStaysSilent(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	evt := messageEvent(".tidakada", chat)
	evt.Info.IsGroup = true
	if err := b.processMessage(evt); err != nil {
		t.Fatalf("processMessage: %v", err)
	}
	if len(wa.sent) != 0 {
		t.Errorf("grup harus diam untuk perintah tak dikenal, terkirim %d", len(wa.sent))
	}
}

func TestHandleMenuAndHelpThroughFakeTransport(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".menu", chat)); err != nil {
		t.Fatalf("processMessage .menu: %v", err)
	}
	if err := b.processMessage(messageEvent(".help sticker", chat)); err != nil {
		t.Fatalf("processMessage .help: %v", err)
	}
	if len(wa.sent) != 2 {
		t.Fatalf("pesan terkirim = %d, mau 2", len(wa.sent))
	}
	if menu := wa.sent[0].GetExtendedTextMessage().GetText(); menu == "" || !strings.Contains(menu, ".menu lengkap") || !strings.Contains(menu, "Versi:") {
		t.Errorf("menu ringkas tidak lengkap: %q", menu)
	}
	if help := wa.sent[1].GetExtendedTextMessage().GetText(); !strings.Contains(help, "Alias") || !strings.Contains(help, ".stiker") {
		t.Errorf("help stiker = %q", help)
	}
}

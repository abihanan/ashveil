package bot

import (
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestSoloGameLocksAIForSender(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222111333", types.DefaultUserServer)

	if err := b.processMessage(messageEvent(".tebakangka mudah", chat)); err != nil {
		t.Fatal(err)
	}
	if !b.games.Active(historyKey(messageEvent(".", chat).Info)) {
		t.Fatal("game solo harus aktif")
	}
	before := len(wa.sent)
	// b.ai sengaja nil: kalau lock gagal, Ask akan panic.
	if err := b.processMessage(messageEvent("Ashveil halo", chat)); err != nil {
		t.Fatal(err)
	}
	if len(wa.sent) != before {
		t.Errorf("chat AI saat game aktif harus diabaikan, terkirim %d pesan", len(wa.sent)-before)
	}
	if err := b.processMessage(messageEvent(".cari berita", chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "AI dinonaktifkan sementara") {
		t.Errorf("perintah AI saat game aktif = %q", got)
	}
}

func TestGroupSoloGameLocksAIForReplyFromOtherMember(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	host := types.NewJID("628001111111", types.DefaultUserServer)
	other := types.NewJID("628002111111", types.DefaultUserServer)

	if err := b.processMessage(groupMessage(".tebakangka lobi mudah", chat, host, "Host")); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := b.games.GroupLobbyPhase(chat.ToNonAD().String()); !ok {
		t.Fatal("lobi game di grup harus terdeteksi")
	}
	before := len(wa.sent)
	reply := groupMessage("jawabannya apa?", chat, other, "Other")
	reply.Message = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("jawabannya apa?"),
		ContextInfo: &waE2E.ContextInfo{
			QuotedMessage: &waE2E.Message{Conversation: proto.String("Soal game")},
		},
	}}
	if err := b.processMessage(reply); err != nil {
		t.Fatal(err)
	}
	if len(wa.sent) != before {
		t.Errorf("reply ke pesan game saat game aktif tidak boleh memanggil AI, terkirim %d pesan", len(wa.sent)-before)
	}
}

func TestGroupKuisLocksAIForWholeChat(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	host := types.NewJID("628001111111", types.DefaultUserServer)
	p2 := types.NewJID("628002111111", types.DefaultUserServer)
	other := types.NewJID("628003111111", types.DefaultUserServer)

	steps := []*events.Message{
		groupMessage(".kuis mudah", chat, host, "Host"),
		groupMessage(".kuis join", chat, p2, "P2"),
		groupMessage(".kuis start", chat, host, "Host"),
	}
	for _, evt := range steps {
		if err := b.processMessage(evt); err != nil {
			t.Fatal(err)
		}
	}
	before := len(wa.sent)
	if err := b.processMessage(groupMessage("Ashveil halo", chat, other, "Other")); err != nil {
		t.Fatal(err)
	}
	if len(wa.sent) != before {
		t.Errorf("AI grup harus terkunci saat kuis aktif, terkirim %d pesan", len(wa.sent)-before)
	}
	if err := b.processMessage(groupMessage(".cari jawaban kuis", chat, other, "Other")); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "AI dinonaktifkan sementara") {
		t.Errorf("cari saat kuis aktif = %q", got)
	}

	if err := b.processMessage(groupMessage(".kuis batal", chat, host, "Host")); err != nil {
		t.Fatal(err)
	}
	if b.groupGameActive(chat.ToNonAD().String()) {
		t.Fatal("game grup harus selesai setelah batal")
	}
}

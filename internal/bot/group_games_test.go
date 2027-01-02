package bot

import (
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func groupMessage(text string, chat, sender types.JID, name string) *events.Message {
	evt := messageEvent(text, chat)
	evt.Info.IsGroup = true
	evt.Info.Sender = sender
	evt.Info.PushName = name
	return evt
}

func mentionMessage(text string, chat, sender types.JID, name, mentionJID string) *events.Message {
	evt := groupMessage(text, chat, sender, name)
	evt.Message = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text:        proto.String(text),
		ContextInfo: &waE2E.ContextInfo{MentionedJID: []string{mentionJID}},
	}}
	return evt
}

func TestGroupKuisLobbyAndWinnerReward(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	host := types.NewJID("628001", types.DefaultUserServer)
	p2 := types.NewJID("628002", types.DefaultUserServer)

	steps := []*events.Message{
		groupMessage(".kuis mudah", chat, host, "Host"),
		groupMessage(".kuis join", chat, p2, "P2"),
		groupMessage(".kuis start", chat, host, "Host"),
	}
	for i, evt := range steps {
		if err := b.processMessage(evt); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	got := sentTexts(wa)
	if len(got) != 3 {
		t.Fatalf("pesan = %d, mau 3: %v", len(got), got)
	}
	if !strings.Contains(got[0], "dibuka") {
		t.Errorf("lobi = %q", got[0])
	}
	if !strings.Contains(got[1], "P2") {
		t.Errorf("join = %q", got[1])
	}
	if !strings.Contains(got[2], "A.") {
		t.Errorf("soal = %q", got[2])
	}

	won := false
	for _, opt := range []string{"A", "B", "C", "D"} {
		if err := b.processMessage(groupMessage(".kuis "+opt, chat, p2, "P2")); err != nil {
			t.Fatalf("jawab %s: %v", opt, err)
		}
		last := sentTexts(wa)
		reply := last[len(last)-1]
		if strings.Contains(reply, "menjawab benar") {
			won = true
			break
		}
		if !strings.Contains(reply, "salah") {
			t.Fatalf("balasan %s = %q", opt, reply)
		}
	}
	if !won {
		t.Fatal("tidak ada jawaban benar")
	}
	coins, err := b.wallet.Wallet("628002")
	if err != nil {
		t.Fatal(err)
	}
	if coins != 5 {
		t.Errorf("saldo pemenang = %d, mau 5", coins)
	}
}

func TestGroupTicTacToeDuelWithStakeAndReplyMove(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	p1 := types.NewJID("628001", types.DefaultUserServer)
	p2 := types.NewJID("628002", types.DefaultUserServer)
	if err := b.wallet.AddCoins("628001", 100); err != nil {
		t.Fatal(err)
	}
	if err := b.wallet.AddCoins("628002", 100); err != nil {
		t.Fatal(err)
	}

	if err := b.processMessage(mentionMessage(".tictactoe @628002 50", chat, p1, "P1", p2.String())); err != nil {
		t.Fatalf("tantang: %v", err)
	}
	if coins, _ := b.wallet.Wallet("628001"); coins != 50 {
		t.Fatalf("saldo penantang setelah taruhan = %d, mau 50", coins)
	}
	if err := b.processMessage(groupMessage(".ttt terima", chat, p2, "P2")); err != nil {
		t.Fatalf("terima: %v", err)
	}
	if coins, _ := b.wallet.Wallet("628002"); coins != 50 {
		t.Fatalf("saldo lawan setelah terima = %d, mau 50", coins)
	}

	if err := b.processMessage(groupMessage(".ttt 1", chat, p1, "P1")); err != nil {
		t.Fatalf("langkah 1: %v", err)
	}
	// Balasan ke pesan pemain lain tetap harus dianggap langkah, bukan tantangan baru.
	moveReply := groupMessage(".ttt 4", chat, p2, "P2")
	moveReply.Message = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text:        proto.String(".ttt 4"),
		ContextInfo: &waE2E.ContextInfo{Participant: proto.String(p1.String())},
	}}
	if err := b.processMessage(moveReply); err != nil {
		t.Fatalf("langkah 4: %v", err)
	}
	if err := b.processMessage(groupMessage(".ttt 2", chat, p1, "P1")); err != nil {
		t.Fatalf("langkah 2: %v", err)
	}
	if err := b.processMessage(groupMessage(".ttt 5", chat, p2, "P2")); err != nil {
		t.Fatalf("langkah 5: %v", err)
	}
	if err := b.processMessage(groupMessage(".ttt 3", chat, p1, "P1")); err != nil {
		t.Fatalf("langkah 3: %v", err)
	}
	last := sentTexts(wa)
	reply := last[len(last)-1]
	if !strings.Contains(reply, "P1 menang") {
		t.Fatalf("hasil akhir = %q", reply)
	}
	if coins, _ := b.wallet.Wallet("628001"); coins != 150 {
		t.Errorf("saldo pemenang = %d, mau 150", coins)
	}
	if coins, _ := b.wallet.Wallet("628002"); coins != 50 {
		t.Errorf("saldo pecundang = %d, mau 50", coins)
	}
}

func TestGroupTicTacToeRejectRefundsStake(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("12345", types.GroupServer)
	p1 := types.NewJID("628001", types.DefaultUserServer)
	p2 := types.NewJID("628002", types.DefaultUserServer)
	if err := b.wallet.AddCoins("628001", 100); err != nil {
		t.Fatal(err)
	}
	if err := b.processMessage(mentionMessage(".tictactoe @628002 30", chat, p1, "P1", p2.String())); err != nil {
		t.Fatalf("tantang: %v", err)
	}
	if err := b.processMessage(groupMessage(".ttt tolak", chat, p2, "P2")); err != nil {
		t.Fatalf("tolak: %v", err)
	}
	if coins, _ := b.wallet.Wallet("628001"); coins != 100 {
		t.Errorf("saldo setelah ditolak = %d, mau 100", coins)
	}
	if coins, _ := b.wallet.Wallet("628002"); coins != 0 {
		t.Errorf("saldo target = %d, mau 0", coins)
	}
}

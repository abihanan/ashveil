package bot

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestMessageBeforeStart(t *testing.T) {
	start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	b := &bot{startedAt: start}
	cases := []struct {
		name string
		ts   time.Time
		want bool
	}{
		{"sebelum start", start.Add(-time.Hour), true},
		{"tepat di start", start, false},
		{"sesudah start", start.Add(time.Second), false},
		{"timestamp kosong", time.Time{}, false},
	}
	for _, c := range cases {
		info := types.MessageInfo{Timestamp: c.ts}
		if got := b.messageBeforeStart(info); got != c.want {
			t.Errorf("%s: messageBeforeStart = %v, mau %v", c.name, got, c.want)
		}
	}
	// Tanpa waktu start (mis. di tes lama) tidak ada pesan yang dibuang.
	if (&bot{}).messageBeforeStart(types.MessageInfo{Timestamp: start.Add(-time.Hour)}) {
		t.Error("startedAt kosong tidak boleh membuang pesan")
	}
}

func TestProcessMessageSkipsOldCommand(t *testing.T) {
	start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	b := &bot{startedAt: start}
	evt := &events.Message{
		Message: &waE2E.Message{Conversation: proto.String(".ping")},
	}
	evt.Info.Chat = types.NewJID("628111", types.DefaultUserServer)
	evt.Info.Sender = types.NewJID("628111", types.DefaultUserServer)
	evt.Info.Timestamp = start.Add(-time.Hour)
	if err := b.processMessage(evt); err != nil {
		t.Fatalf("pesan lama harus dilewati tanpa error, dapat: %v", err)
	}
}

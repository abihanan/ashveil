package bot

import (
	"context"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func TestWhatsmeowStoreWithSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wa.db")
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)"
	container, err := sqlstore.New(context.Background(), "sqlite", dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer container.Close()
	device, err := container.GetFirstDevice(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if device == nil {
		t.Fatal("device nil")
	}
}

func TestMessageText(t *testing.T) {
	if got := messageText(&waE2E.Message{Conversation: proto.String("halo")}); got != "halo" {
		t.Errorf("conversation = %q", got)
	}
	if got := messageText(&waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(".ping")}}); got != ".ping" {
		t.Errorf("extended = %q", got)
	}
	if got := messageText(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String(".tanya apa ini")}}); got != ".tanya apa ini" {
		t.Errorf("caption = %q", got)
	}
	if got := messageText(nil); got != "" {
		t.Errorf("nil = %q", got)
	}
}

func TestImageSource(t *testing.T) {
	own := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Mimetype: proto.String("image/png")}}
	src, ok := imageSource(own)
	if !ok || src.mime != "image/png" {
		t.Errorf("gambar sendiri: ok=%v mime=%q", ok, src.mime)
	}

	reply := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String(".tanya apa ini"),
		ContextInfo: &waE2E.ContextInfo{QuotedMessage: &waE2E.Message{
			StickerMessage: &waE2E.StickerMessage{},
		}},
	}}
	src, ok = imageSource(reply)
	if !ok || src.mime != "image/webp" {
		t.Errorf("stiker di-reply: ok=%v mime=%q", ok, src.mime)
	}

	video := &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: proto.String(".stiker")}}
	if _, ok := imageSource(video); ok {
		t.Error("video tidak boleh dianggap gambar")
	}
}

func TestVideoSource(t *testing.T) {
	own := &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
		Caption:    proto.String(".sticker"),
		Seconds:    proto.Uint32(7),
		FileLength: proto.Uint64(1234),
	}}
	src, ok := videoSource(own)
	if !ok || src.seconds != 7 || src.size != 1234 {
		t.Errorf("video sendiri: ok=%v src=%+v", ok, src)
	}

	reply := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String(".s"),
		ContextInfo: &waE2E.ContextInfo{QuotedMessage: &waE2E.Message{
			VideoMessage: &waE2E.VideoMessage{Seconds: proto.Uint32(3)},
		}},
	}}
	src, ok = videoSource(reply)
	if !ok || src.seconds != 3 {
		t.Errorf("video di-reply: ok=%v src=%+v", ok, src)
	}

	image := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}
	if _, ok := videoSource(image); ok {
		t.Error("gambar tidak boleh dianggap video")
	}
}

func TestToMembers(t *testing.T) {
	members := toMembers([]types.GroupParticipant{{
		JID:          types.NewJID("111", types.HiddenUserServer),
		PhoneNumber:  types.NewJID("628111", types.DefaultUserServer),
		LID:          types.NewJID("111", types.HiddenUserServer),
		IsAdmin:      true,
		IsSuperAdmin: false,
	}})
	if len(members) != 1 {
		t.Fatalf("members = %+v", members)
	}
	m := members[0]
	if m.JID != "111@lid" || m.PhoneNumber != "628111@s.whatsapp.net" || !m.IsAdmin || m.IsSuperAdmin {
		t.Errorf("member = %+v", m)
	}
}

func TestQuotedText(t *testing.T) {
	ci := &waE2E.ContextInfo{QuotedMessage: &waE2E.Message{
		Conversation: proto.String("jawaban bot"),
	}}
	if got := quotedText(ci); got != "jawaban bot" {
		t.Errorf("quotedText = %q", got)
	}
	if got := quotedText(nil); got != "" {
		t.Errorf("quotedText(nil) = %q", got)
	}
}

package bot

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/media"
	"ashveil/internal/search"
)

func TestHeavyCooldownPerUserAndAction(t *testing.T) {
	b := &bot{}
	if wait, ok := b.allowHeavy("u1", "download"); !ok || wait != 0 {
		t.Fatalf("panggilan pertama harus boleh: ok=%v wait=%v", ok, wait)
	}
	if wait, ok := b.allowHeavy("u1", "download"); ok || wait <= 0 {
		t.Fatalf("panggilan kedua harus ditolak: ok=%v wait=%v", ok, wait)
	}
	if _, ok := b.allowHeavy("u2", "download"); !ok {
		t.Fatal("pengguna lain harus boleh")
	}
	if _, ok := b.allowHeavy("u1", "tts"); !ok {
		t.Fatal("perintah lain harus punya cooldown sendiri")
	}
}

func TestCariCooldownRepliesWithWait(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.searcher = &fakeSearcher{results: []search.Result{{
		Title: "Kopi", URL: "https://contoh.test/kopi", Snippet: "berita",
	}}}
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".cari kopi", chat)); err != nil {
		t.Fatal(err)
	}
	if err := b.processMessage(messageEvent(".cari kopi lagi", chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Tunggu") || !strings.Contains(got, ".cari") {
		t.Errorf("balasan cooldown = %q", got)
	}
}

func TestStickerVideoCooldown(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FFMPEG_PATH", "")
	t.Setenv("PATH", t.TempDir())
	wa := &fakeDownloadWA{video: []byte("video")}
	b := newTestBot(t, &wa.fakeWA)
	b.wa = wa
	b.media = media.NewFFmpeg()
	chat := types.NewJID("628222", types.DefaultUserServer)
	evt := videoEvent(".sticker gif", chat)
	req := func() *cmdRequest {
		return &cmdRequest{ctx: context.Background(), evt: evt, chat: chat, args: "gif", info: evt.Info}
	}
	_ = b.handleSticker(req())
	if err := b.handleSticker(req()); err != nil {
		t.Fatalf("panggilan kedua: %v", err)
	}
	if got := lastSentText(t, &wa.fakeWA); !strings.Contains(got, "Tunggu") || !strings.Contains(got, "stiker video") {
		t.Errorf("balasan cooldown stiker video = %q", got)
	}
}

func TestStatusHealthOwnerPrivate(t *testing.T) {
	wa := &fakeWA{connected: true}
	b := newTestBot(t, wa)
	b.startedAt = time.Now().Add(-2 * time.Hour)
	b.searcher = &fakeSearcher{}
	owner := types.NewJID("628111", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(".status", owner)); err != nil {
		t.Fatal(err)
	}
	got := lastSentText(t, wa)
	for _, want := range []string{"Uptime:", "Versi:", "Koneksi WhatsApp: terhubung", "Ukuran database:", "SearxNG: aktif"} {
		if !strings.Contains(got, want) {
			t.Errorf("status tidak memuat %q: %q", want, got)
		}
	}

	wa2 := &fakeWA{}
	b2 := newTestBot(t, wa2)
	other := types.NewJID("628222", types.DefaultUserServer)
	if err := b2.processMessage(messageEvent(".status", other)); err != nil {
		t.Fatal(err)
	}
	if len(wa2.sent) != 0 {
		t.Errorf("non-owner harus diam, terkirim %d", len(wa2.sent))
	}

	wa3 := &fakeWA{}
	b3 := newTestBot(t, wa3)
	group := types.NewJID("12345", types.GroupServer)
	evt := groupMessage(".status", group, owner, "Owner")
	if err := b3.processMessage(evt); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa3); strings.Contains(got, "Uptime:") {
		t.Errorf("status kesehatan tidak boleh tampil di grup: %q", got)
	}
}

func TestInputLimitsTextAndCaption(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)
	if err := b.processMessage(messageEvent(strings.Repeat("a", maxInputTextRunes+1), chat)); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Pesan terlalu panjang") {
		t.Errorf("balasan teks panjang = %q", got)
	}

	evt := messageEvent("", chat)
	evt.Message = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption: proto.String(strings.Repeat("a", maxInputCaptionRunes+1)),
	}}
	if err := b.processMessage(evt); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Caption terlalu panjang") {
		t.Errorf("balasan caption panjang = %q", got)
	}
}

func TestTanyaImageSizeAndCountLimits(t *testing.T) {
	wa := &fakeWA{}
	b := newTestBot(t, wa)
	chat := types.NewJID("628222", types.DefaultUserServer)

	big := messageEvent("", chat)
	big.Message = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption:    proto.String(".tanya apa ini"),
		FileLength: proto.Uint64(maxImageBytes + 1),
	}}
	if err := b.processMessage(big); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Gambar terlalu besar") {
		t.Errorf("balasan gambar besar = %q", got)
	}

	many := messageEvent("", chat)
	many.Message = &waE2E.Message{
		ImageMessage:        &waE2E.ImageMessage{Caption: proto.String(".tanya apa ini")},
		ExtendedTextMessage: nil,
	}
	many.Message.ImageMessage.ContextInfo = &waE2E.ContextInfo{QuotedMessage: &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{},
	}}
	if err := b.processMessage(many); err != nil {
		t.Fatal(err)
	}
	if got := lastSentText(t, wa); !strings.Contains(got, "Maksimal 1 gambar") {
		t.Errorf("balasan banyak gambar = %q", got)
	}
}

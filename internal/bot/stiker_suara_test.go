package bot

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/commands"
)

func testInfo(sender, chat string) types.MessageInfo {
	return types.MessageInfo{
		Sender: types.NewJID(sender, types.DefaultUserServer),
		Chat:   types.NewJID(chat, types.DefaultUserServer),
	}
}

func TestStickerPendingChoice(t *testing.T) {
	b := &bot{}
	info := testInfo("628111", "628222")
	b.setStickerPending(info, []byte("video"))

	// Teks bukan pilihan: tidak dikonsumsi, tetap menunggu.
	if _, action, ok := b.consumeStickerChoice(info, "hii"); ok || action != stickerChoiceInvalid {
		t.Errorf("teks biasa: ok=%v action=%v", ok, action)
	}
	// Pilihan valid: mengembalikan video lalu menghapus pending.
	video, action, ok := b.consumeStickerChoice(info, "2")
	if !ok || action != stickerChoiceSound || string(video) != "video" {
		t.Errorf("pilih suara: ok=%v action=%v video=%q", ok, action, video)
	}
	if _, _, ok := b.consumeStickerChoice(info, "2"); ok {
		t.Error("pilihan harus sudah terhapus setelah dipakai")
	}
}

func TestStickerPendingGifAndCancel(t *testing.T) {
	b := &bot{}
	info := testInfo("628111", "628222")
	b.setStickerPending(info, []byte("v1"))
	if _, action, ok := b.consumeStickerChoice(info, "gif"); !ok || action != stickerChoiceGif {
		t.Errorf("pilih gif: ok=%v action=%v", ok, action)
	}
	b.setStickerPending(info, []byte("v2"))
	if _, action, ok := b.consumeStickerChoice(info, "batal"); !ok || action != stickerChoiceCancel {
		t.Errorf("batal: ok=%v action=%v", ok, action)
	}
}

func TestStickerPendingScopedToSenderAndChat(t *testing.T) {
	b := &bot{}
	b.setStickerPending(testInfo("628111", "628222"), []byte("v"))
	if _, _, ok := b.consumeStickerChoice(testInfo("628999", "628222"), "2"); ok {
		t.Error("pengirim lain tidak boleh bisa memakai pilihan")
	}
	if _, _, ok := b.consumeStickerChoice(testInfo("628111", "628333"), "2"); ok {
		t.Error("chat lain tidak boleh bisa memakai pilihan")
	}
	if _, _, ok := b.consumeStickerChoice(testInfo("628111", "628222"), "2"); !ok {
		t.Error("pengirim asli harus bisa memakai pilihan")
	}
}

func TestStickerPendingExpired(t *testing.T) {
	b := &bot{}
	info := testInfo("628111", "628222")
	b.setStickerPending(info, []byte("v"))
	b.stickerMu.Lock()
	b.stickerPending[stickerPendingKey(info)].expires = time.Now().Add(-time.Second)
	b.stickerMu.Unlock()
	if _, _, ok := b.consumeStickerChoice(info, "2"); ok {
		t.Error("pilihan kedaluwarsa tidak boleh dipakai")
	}
}

func TestStickerAudioErrorText(t *testing.T) {
	if got := stickerAudioErrorText(commands.ErrStickerAudioTooBig); !strings.Contains(got, "1 MB") {
		t.Errorf("pesan audio terlalu besar = %q", got)
	}
	if got := stickerAudioErrorText(errors.New("exit status 1: Output file does not contain any stream")); !strings.Contains(got, "tidak punya suara") {
		t.Errorf("pesan video tanpa suara = %q", got)
	}
	if got := stickerAudioErrorText(nil); got == "" {
		t.Error("pesan default tidak boleh kosong")
	}
}

func TestStickerPendingLimit(t *testing.T) {
	b := &bot{}
	for i := 0; i < stickerPendingLimit+5; i++ {
		info := types.MessageInfo{
			Sender: types.NewJID("628111", types.DefaultUserServer),
			Chat:   types.NewJID(string(rune('a'+i)), types.DefaultUserServer),
		}
		b.setStickerPending(info, []byte("v"))
	}
	if len(b.stickerPending) > stickerPendingLimit {
		t.Errorf("pending = %d, mau <= %d", len(b.stickerPending), stickerPendingLimit)
	}
}

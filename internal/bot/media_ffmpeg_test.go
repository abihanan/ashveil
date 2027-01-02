package bot

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/media"
)

// fakeDownloadWA memperluas fakeWA dengan unduhan media palsu.
type fakeDownloadWA struct {
	fakeWA
	video []byte
}

func (f *fakeDownloadWA) Download(ctx context.Context, msg whatsmeow.DownloadableMessage) ([]byte, error) {
	return f.video, nil
}

func videoEvent(caption string, chat types.JID) *events.Message {
	evt := &events.Message{}
	evt.Info.Chat = chat
	evt.Info.Sender = chat
	evt.Info.ID = "MSG1"
	evt.Message = &waE2E.Message{
		VideoMessage: &waE2E.VideoMessage{
			Caption:    proto.String(caption),
			Seconds:    proto.Uint32(2),
			FileLength: proto.Uint64(1024),
		},
	}
	return evt
}

func TestStickerVideoUsesMediaModuleWhenFFmpegMissing(t *testing.T) {
	// Paksa FindFFmpeg gagal: folder kerja kosong tanpa FFMPEG_PATH dan PATH kosong.
	t.Chdir(t.TempDir())
	t.Setenv("FFMPEG_PATH", "")
	t.Setenv("PATH", t.TempDir())

	wa := &fakeDownloadWA{video: []byte("video")}
	b := newTestBot(t, &wa.fakeWA)
	b.media = media.NewFFmpeg()
	chat := types.NewJID("628222", types.DefaultUserServer)
	evt := videoEvent(".sticker", chat)

	err := b.handleSticker(&cmdRequest{
		ctx:  context.Background(),
		evt:  evt,
		chat: chat,
		args: "",
		info: evt.Info,
	})
	if err == nil || !strings.Contains(err.Error(), "ffmpeg tidak ditemukan") {
		t.Fatalf("err = %v, mau ffmpeg tidak ditemukan", err)
	}
}

func TestStickerChoiceUsesMediaModuleWhenFFmpegMissing(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FFMPEG_PATH", "")
	t.Setenv("PATH", t.TempDir())

	wa := &fakeWA{}
	b := newTestBot(t, wa)
	b.media = media.NewFFmpeg()
	info := testInfo("628222", "628222")
	b.setStickerPending(info, []byte("video"))

	handled, err := b.handleStickerChoice(context.Background(), messageEvent("gif", info.Chat), info.Chat, "gif", info)
	if !handled {
		t.Fatal("pilihan gif harus ditangani")
	}
	if err == nil || !strings.Contains(err.Error(), "ffmpeg tidak ditemukan") {
		t.Fatalf("err = %v, mau ffmpeg tidak ditemukan", err)
	}
}

func TestVoiceDataFallsBackToMP3WhenFFmpegMissing(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FFMPEG_PATH", "")
	t.Setenv("PATH", t.TempDir())

	b := &bot{media: media.NewFFmpeg()}
	data, mime := b.voiceData(context.Background(), []byte("mp3"))
	if mime != "audio/mpeg" || string(data) != "mp3" {
		t.Errorf("fallback = (%q, %q), mau mp3 audio/mpeg", data, mime)
	}
}

func TestVoiceDataWithoutMediaModuleFallsBack(t *testing.T) {
	b := &bot{}
	data, mime := b.voiceData(context.Background(), []byte("mp3"))
	if mime != "audio/mpeg" || string(data) != "mp3" {
		t.Errorf("fallback = (%q, %q), mau mp3 audio/mpeg", data, mime)
	}
}

// TestStickerVideoGeneratesStickerWithRealFFmpeg memastikan handler video
// memakai modul media sampai terkirim. Dilewati kalau ffmpeg tidak tersedia.
func TestStickerVideoGeneratesStickerWithRealFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg tidak ada di PATH")
	}
	gen := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=15:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-movflags", "frag_keyframe+empty_moov",
		"-f", "mp4", "pipe:1")
	video, err := gen.Output()
	if err != nil {
		t.Skipf("gagal membuat video uji: %v", err)
	}

	wa := &fakeDownloadWA{video: video}
	b := newTestBot(t, &wa.fakeWA)
	b.wa = wa
	b.media = media.NewFFmpeg()
	chat := types.NewJID("628222", types.DefaultUserServer)
	evt := videoEvent(".sticker gif", chat)

	if err := b.handleSticker(&cmdRequest{
		ctx:  context.Background(),
		evt:  evt,
		chat: chat,
		args: "gif",
		info: evt.Info,
	}); err != nil {
		t.Fatalf("handleSticker: %v", err)
	}
	if len(wa.sent) != 1 {
		t.Fatalf("pesan terkirim = %d, mau 1", len(wa.sent))
	}
	st := wa.sent[0].GetStickerMessage()
	if st == nil {
		t.Fatalf("pesan bukan stiker: %v", wa.sent[0])
	}
	if st.GetMimetype() != "image/webp" {
		t.Errorf("mimetype = %q", st.GetMimetype())
	}
	if !st.GetIsAnimated() {
		t.Error("stiker video harus animasi")
	}
}

// TestStickerVideoSoundChoiceWithRealFFmpeg memastikan pilihan "2" (bersuara)
// memakai modul media untuk video dan audio lalu mengirim AudioStickerMessage.
func TestStickerVideoSoundChoiceWithRealFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg tidak ada di PATH")
	}
	gen := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x90:rate=15:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest",
		"-movflags", "frag_keyframe+empty_moov",
		"-f", "mp4", "pipe:1")
	video, err := gen.Output()
	if err != nil {
		t.Skipf("gagal membuat video uji: %v", err)
	}

	wa := &fakeDownloadWA{video: video}
	b := newTestBot(t, &wa.fakeWA)
	b.media = media.NewFFmpeg()
	chat := types.NewJID("628222", types.DefaultUserServer)
	info := testInfo("628222", "628222")
	b.setStickerPending(info, video)

	handled, err := b.handleStickerChoice(context.Background(), messageEvent("2", chat), chat, "2", info)
	if err != nil {
		t.Fatalf("handleStickerChoice: %v", err)
	}
	if !handled {
		t.Fatal("pilihan 2 harus ditangani")
	}
	if len(wa.sent) != 1 {
		t.Fatalf("pesan terkirim = %d, mau 1", len(wa.sent))
	}
	msg := wa.sent[0]
	inner := msg.GetAudioStickerMessage().GetMessage().GetStickerMessage()
	if inner == nil || inner.GetAudioMessage() == nil {
		t.Fatalf("pesan harus stiker bersuara, dapat: %v", msg)
	}
	if inner.GetAudioMessage().GetMimetype() != media.StickerAudioMime {
		t.Errorf("mimetype audio = %q", inner.GetAudioMessage().GetMimetype())
	}
	if inner.GetAudioMessage().GetSeconds() == 0 {
		t.Error("durasi audio harus > 0")
	}
}

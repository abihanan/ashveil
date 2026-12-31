package bot

import (
	"context"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/logx"
	"ashveil/internal/media"
)

// voiceData mengubah MP3 hasil TTS jadi OGG/Opus voice note; MP3 hanya
// cadangan kalau ffmpeg tidak tersedia atau konversinya gagal.
func (b *bot) voiceData(ctx context.Context, audio []byte) ([]byte, string) {
	if b.media == nil {
		return audio, "audio/mpeg"
	}
	ogg, err := b.media.VoiceNote(ctx, audio, b.ttsTempo)
	if err != nil {
		logx.Errorf("konversi voice note TTS: %v", err)
		return audio, "audio/mpeg"
	}
	return ogg, media.VoiceNoteMime
}

func (b *bot) handleTTS(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	text, err := commands.PrepareTTSText(args, quotedText(contextInfo(evt.Message)))
	if err != nil {
		return b.replyText(ctx, chat, evt, err.Error())
	}
	if wait, ok := b.allowHeavy(walletID(r.info), "tts"); !ok {
		return b.replyText(ctx, chat, evt, cooldownText("tts", wait))
	}
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	audio, err := b.ai.Synthesize(sctx, text)
	if err != nil {
		return err
	}
	data, mime := b.voiceData(sctx, audio)
	return b.sendAudioPTT(ctx, chat, evt, data, mime, true)
}

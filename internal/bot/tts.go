package bot

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/tools"
)

// voiceData mengubah MP3 hasil TTS jadi OGG/Opus voice note; MP3 hanya
// cadangan kalau ffmpeg tidak tersedia atau konversinya gagal.
func (b *bot) voiceData(ctx context.Context, audio []byte) ([]byte, string) {
	ffmpeg, err := tools.FindFFmpeg()
	if err != nil {
		return audio, "audio/mpeg"
	}
	ogg, err := commands.ConvertVoiceNoteTempo(ctx, ffmpeg, audio, b.ttsTempo)
	if err != nil {
		fmt.Println("[error] konversi voice note TTS:", err)
		return audio, "audio/mpeg"
	}
	return ogg, "audio/ogg; codecs=opus"
}

// replyChatAnswer mengirim balasan chat AI: sebagai pesan suara kalau TTS
// chat AI nyala dan jawabannya cukup pendek, selain itu teks biasa.
func (b *bot) replyChatAnswer(ctx context.Context, chat types.JID, evt *events.Message, answer string) error {
	if !b.ttsChatEnabled() {
		return b.replyText(ctx, chat, evt, answer)
	}
	text := commands.StripTTSMarkdown(answer)
	if text == "" || utf8.RuneCountInString(text) > commands.MaxTTSTextRunes {
		return b.replyText(ctx, chat, evt, answer)
	}
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	audio, err := b.ai.Synthesize(sctx, text)
	if err != nil {
		fmt.Println("[error] TTS balasan chat AI:", err)
		return b.replyText(ctx, chat, evt, answer)
	}
	data, mime := b.voiceData(sctx, audio)
	if err := b.sendAudioPTT(ctx, chat, evt, data, mime, true); err != nil {
		fmt.Println("[error] kirim voice note TTS:", err)
		return b.replyText(ctx, chat, evt, answer)
	}
	return nil
}

func (b *bot) handleTTS(ctx context.Context, evt *events.Message, chat types.JID, args string) error {
	text, err := commands.PrepareTTSText(args, quotedText(contextInfo(evt.Message)))
	if err != nil {
		return b.replyText(ctx, chat, evt, err.Error())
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

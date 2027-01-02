package bot

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/logx"
)

func (b *bot) handleRingkas(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	text := strings.TrimSpace(args)
	if text == "" {
		text = strings.TrimSpace(quotedText(contextInfo(evt.Message)))
	}
	if text == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .ringkas <teks> atau reply pesan yang mau diringkas.")
	}
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	answer, err := b.ai.SummarizeWithMenu(sctx, text, b.aiMenuFor(r.mode))
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, answer)
}

// replyChatAnswer mengirim balasan chat AI: sebagai pesan suara kalau TTS
// chat AI nyala dan jawabannya cukup pendek, selain itu teks biasa.
func (b *bot) replyChatAnswer(ctx context.Context, chat types.JID, evt *events.Message, answer string) error {
	if !b.aiSettings.chatTTS() {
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
		logx.Errorf("TTS balasan chat AI: %v", err)
		return b.replyText(ctx, chat, evt, answer)
	}
	data, mime := b.voiceData(sctx, audio)
	if err := b.sendAudioPTT(ctx, chat, evt, data, mime, true); err != nil {
		logx.Errorf("kirim voice note TTS: %v", err)
		return b.replyText(ctx, chat, evt, answer)
	}
	return nil
}

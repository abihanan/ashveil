package bot

import (
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
)

func pvpTarget(evt *events.Message) string {
	ci := contextInfo(evt.Message)
	if ci == nil {
		return ""
	}
	if p := strings.TrimSpace(ci.GetParticipant()); p != "" {
		return p
	}
	if m := ci.GetMentionedJID(); len(m) > 0 {
		return strings.TrimSpace(m[0])
	}
	return ""
}

func (b *bot) replyPvpResult(ctx context.Context, chat types.JID, evt *events.Message, res commands.PvpResult) error {
	if res.OK && len(res.Credits) > 0 {
		b.applyCredits(res.Credits)
	}
	if res.OK {
		b.recordOutcomes(res.Outcomes)
	}
	return b.replyText(ctx, chat, evt, res.Text)
}

func (b *bot) handlePvp(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	if !isGroup {
		return b.replyText(ctx, chat, evt, "PvP taruhan hanya bisa di grup.")
	}
	if !b.groupCategoryOn(chat, true, "game") {
		return b.replyText(ctx, chat, evt, "Fitur game sedang dimatikan di grup ini oleh admin.")
	}
	chatKey := chat.ToNonAD().String()
	myID := walletID(info)
	name := playerName(info)
	raw := strings.Fields(args)
	fields := make([]string, 0, len(raw))
	for _, f := range raw {
		if strings.HasPrefix(f, "@") {
			continue
		}
		fields = append(fields, f)
	}
	const usage = "Pakai: .tanding suit|koin|dadu @lawan <taruhan> [pilihan], lalu lawan ketik .tanding terima / .tanding tolak."
	if len(fields) == 0 {
		return b.replyText(ctx, chat, evt, usage)
	}
	switch strings.ToLower(fields[0]) {
	case "terima", "accept":
		bet, targetID, _, ok := b.games.PvpChallengeInfo(chatKey)
		if !ok {
			return b.replyText(ctx, chat, evt, "Tidak ada tantangan PvP di chat ini.")
		}
		if targetID != myID {
			return b.replyText(ctx, chat, evt, "Tantangan ini bukan untukmu.")
		}
		if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
			return derr
		}
		choice := strings.Join(fields[1:], " ")
		res := b.games.AcceptPvpChallenge(chatKey, myID, name, choice)
		if !res.OK {
			if cerr := b.wallet.AddCoins(myID, bet); cerr != nil {
				fmt.Println("[error] refund taruhan:", cerr)
			}
		}
		return b.replyPvpResult(ctx, chat, evt, res)
	case "tolak", "reject", "batal", "cancel":
		return b.replyPvpResult(ctx, chat, evt, b.games.RejectPvpChallenge(chatKey, myID))
	}
	if len(fields) < 2 {
		return b.replyText(ctx, chat, evt, usage)
	}
	targetRaw := pvpTarget(evt)
	if targetRaw == "" {
		return b.replyText(ctx, chat, evt, "Tag @member atau reply pesannya sebagai lawan.")
	}
	bet, ok := commands.ParseBetAmount(fields[1])
	if !ok {
		return b.replyText(ctx, chat, evt, "Taruhan harus angka positif.")
	}
	choice := ""
	if len(fields) > 2 {
		choice = strings.Join(fields[2:], " ")
	}
	targetID := b.resolveTargetWallet(ctx, chat, true, targetRaw)
	if targetID == myID {
		return b.replyText(ctx, chat, evt, "Tidak bisa menantang diri sendiri.")
	}
	if b.games.PvpActive(chatKey) {
		return b.replyText(ctx, chat, evt, "Masih ada tantangan PvP yang belum selesai di chat ini.")
	}
	if paid, derr := b.debitBet(ctx, evt, chat, info, bet); !paid {
		return derr
	}
	res := b.games.CreatePvpChallenge(chatKey, myID, name, targetID, targetID, fields[0], bet, choice)
	if !res.OK {
		if cerr := b.wallet.AddCoins(myID, bet); cerr != nil {
			fmt.Println("[error] refund taruhan:", cerr)
		}
	}
	return b.replyPvpResult(ctx, chat, evt, res)
}

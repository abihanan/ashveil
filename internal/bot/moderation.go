package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

const maxSanctionReasonRunes = 200

// moderationUserIDs mengumpulkan ID stabil pengirim (nomor telepon dan JID)
// supaya sanksi tetap kena walau pengirim muncul sebagai @lid.
func moderationUserIDs(info types.MessageInfo) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || id == "unknown" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	add(walletID(info))
	for _, j := range []types.JID{info.Sender, info.SenderAlt} {
		if !j.IsEmpty() {
			add(walletIDFromJID(j.String()))
		}
	}
	if !info.IsGroup && info.Chat.Server != types.GroupServer && !info.Chat.IsEmpty() {
		add(walletIDFromJID(info.Chat.String()))
	}
	return out
}

func (b *bot) activeSanctionForSender(info types.MessageInfo) (db.Sanction, bool) {
	if b.moderation == nil {
		return db.Sanction{}, false
	}
	now := time.Now().UnixMilli()
	for _, id := range moderationUserIDs(info) {
		s, ok, err := b.moderation.GetSanction(id, now)
		if err != nil {
			logx.Errorf("baca sanksi pengguna: %v", err)
			continue
		}
		if ok {
			return s, true
		}
	}
	return db.Sanction{}, false
}

func sanctionLabel(kind string) string {
	if kind == db.SanctionBan {
		return "dibanned"
	}
	return "di-timeout"
}

func moderationTarget(evt *events.Message, args string) (raw, rest string, ok bool) {
	ci := contextInfo(evt.Message)
	if ci != nil {
		if p := strings.TrimSpace(ci.GetParticipant()); p != "" {
			return p, strings.TrimSpace(args), true
		}
		for _, m := range ci.GetMentionedJID() {
			if m = strings.TrimSpace(m); m != "" {
				return m, stripMentionTokens(args), true
			}
		}
	}
	fields := strings.Fields(args)
	if len(fields) == 0 {
		return "", "", false
	}
	raw = fields[0]
	rest = strings.TrimSpace(strings.TrimPrefix(args, raw))
	return raw, rest, true
}

func stripMentionTokens(args string) string {
	fields := strings.Fields(args)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if strings.HasPrefix(f, "@") {
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

func validModerationTarget(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if _, ok := guard.PhoneJID(raw); ok {
		return true
	}
	j, err := types.ParseJID(raw)
	return err == nil && !j.IsEmpty()
}

func (b *bot) resolveModerationTarget(ctx context.Context, chat types.JID, isGroup bool, raw string) (string, bool) {
	if !validModerationTarget(raw) {
		return "", false
	}
	id := b.resolveTargetWallet(ctx, chat, isGroup, raw)
	if id == "" || id == "unknown" {
		return "", false
	}
	return id, true
}

func (b *bot) moderationTargetIsOwner(targetID, raw string) bool {
	owner := guard.UserPart(b.cfg.OwnerNumber)
	if owner == "" {
		return false
	}
	return guard.UserPart(targetID) == owner || guard.UserPart(raw) == owner
}

func moderationReason(raw string) string {
	return truncateRunes(strings.TrimSpace(raw), maxSanctionReasonRunes)
}

func formatSanctionTime(ms int64) string {
	return time.UnixMilli(ms).In(wibLocation()).Format("2006-01-02 15:04 WIB")
}

func (b *bot) handleBan(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	const usage = "Pakai: .ban @member [alasan], reply pesan member dengan .ban [alasan], atau .ban 628xxxx [alasan]"
	raw, rest, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderationTargetIsOwner(target, raw) {
		return b.replyText(ctx, chat, evt, "Pemilik bot tidak bisa dibanned.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	reason := moderationReason(rest)
	if err := b.moderation.SetSanction(target, db.SanctionBan, reason, 0, time.Now().UnixMilli()); err != nil {
		return err
	}
	text := fmt.Sprintf("🚫 %s dibanned permanen.", target)
	if reason != "" {
		text += "\nAlasan: " + reason
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleUnban(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	raw, _, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .unban @member, reply pesan member, atau .unban 628xxxx")
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	s, found, err := b.moderation.GetSanction(target, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if !found {
		return b.replyText(ctx, chat, evt, "User tidak sedang dibanned.")
	}
	if s.Kind != db.SanctionBan {
		return b.replyText(ctx, chat, evt, "User tidak sedang dibanned (sedang timeout, pakai .untimeout).")
	}
	if _, err := b.moderation.ClearSanction(target); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("✅ Ban %s sudah dicabut.", target))
}

func (b *bot) handleTimeout(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	const usage = "Pakai: .timeout @member <durasi> [alasan] (contoh: .timeout @member 10m spam; satuan s/m/h/d, maks. 30 hari)"
	raw, rest, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return b.replyText(ctx, chat, evt, usage)
	}
	dur, err := commands.ParseTimeoutDuration(fields[0])
	if err != nil {
		return b.replyText(ctx, chat, evt, "Durasi tidak valid. Contoh: 30s, 10m, 2h, 7d (maks. 30 hari).")
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderationTargetIsOwner(target, raw) {
		return b.replyText(ctx, chat, evt, "Pemilik bot tidak bisa di-timeout.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	now := time.Now().UnixMilli()
	if s, found, err := b.moderation.GetSanction(target, now); err != nil {
		return err
	} else if found && s.Kind == db.SanctionBan {
		return b.replyText(ctx, chat, evt, "User sedang dibanned. Cabut dulu dengan .unban sebelum timeout.")
	}
	reason := moderationReason(strings.TrimSpace(strings.TrimPrefix(rest, fields[0])))
	until := now + dur.Milliseconds()
	if err := b.moderation.SetSanction(target, db.SanctionTimeout, reason, until, now); err != nil {
		return err
	}
	text := fmt.Sprintf("⏳ %s di-timeout selama %s (sampai %s).", target, commands.FormatDurationID(dur), formatSanctionTime(until))
	if reason != "" {
		text += "\nAlasan: " + reason
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleUntimeout(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	raw, _, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .untimeout @member, reply pesan member, atau .untimeout 628xxxx")
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	s, found, err := b.moderation.GetSanction(target, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if !found {
		return b.replyText(ctx, chat, evt, "User tidak sedang timeout.")
	}
	if s.Kind != db.SanctionTimeout {
		return b.replyText(ctx, chat, evt, "User sedang dibanned (pakai .unban).")
	}
	if _, err := b.moderation.ClearSanction(target); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("✅ Timeout %s sudah dicabut.", target))
}

func (b *bot) handleWarn(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	const usage = "Pakai: .warn @member [alasan], reply pesan member dengan .warn [alasan], atau .warn 628xxxx [alasan]"
	raw, rest, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, usage)
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderationTargetIsOwner(target, raw) {
		return b.replyText(ctx, chat, evt, "Pemilik bot tidak bisa diberi peringatan.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	reason := moderationReason(rest)
	count, err := b.moderation.AddWarning(target, reason, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	text := fmt.Sprintf("⚠️ %s mendapat peringatan (total %d).", target, count)
	if reason != "" {
		text += "\nAlasan: " + reason
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handleUnwarn(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	raw, _, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .unwarn @member, reply pesan member, atau .unwarn 628xxxx")
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	n, err := b.moderation.ClearWarnings(target)
	if err != nil {
		return err
	}
	if n == 0 {
		return b.replyText(ctx, chat, evt, "User tidak punya peringatan.")
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("✅ %d peringatan %s dihapus.", n, target))
}

func (b *bot) handleWarns(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	raw, _, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .warns @member, reply pesan member, atau .warns 628xxxx")
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	list, err := b.moderation.ListWarnings(target)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return b.replyText(ctx, chat, evt, "User tidak punya peringatan.")
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Peringatan %s (%d):\n", target, len(list))
	limit := len(list)
	if limit > 10 {
		limit = 10
	}
	for i := 0; i < limit; i++ {
		w := list[i]
		reason := w.Reason
		if reason == "" {
			reason = "(tanpa alasan)"
		}
		fmt.Fprintf(&sb, "%d. %s - %s\n", i+1, formatSanctionTime(w.CreatedAt), reason)
	}
	if len(list) > limit {
		fmt.Fprintf(&sb, "... dan %d peringatan lain.", len(list)-limit)
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleListSanction(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	list, err := b.moderation.ListSanctions(time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return b.replyText(ctx, chat, evt, "Tidak ada user yang dibanned atau di-timeout.")
	}
	var bans, timeouts []string
	for _, s := range list {
		reason := ""
		if s.Reason != "" {
			reason = " - " + s.Reason
		}
		if s.Kind == db.SanctionBan {
			bans = append(bans, fmt.Sprintf("- %s (sejak %s)%s", s.UserID, formatSanctionTime(s.CreatedAt), reason))
		} else {
			timeouts = append(timeouts, fmt.Sprintf("- %s (sampai %s)%s", s.UserID, formatSanctionTime(s.Until), reason))
		}
	}
	var sb strings.Builder
	sb.WriteString("Daftar sanksi aktif:\n")
	if len(bans) > 0 {
		sb.WriteString("🚫 Banned:\n" + strings.Join(bans, "\n") + "\n")
	}
	if len(timeouts) > 0 {
		sb.WriteString("⏳ Timeout:\n" + strings.Join(timeouts, "\n"))
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleCheckUser(r *cmdRequest) error {
	ctx, evt, chat, args, isGroup := r.ctx, r.evt, r.chat, r.args, r.isGroup
	if !b.requireOwner(r) {
		return nil
	}
	raw, _, ok := moderationTarget(evt, args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .cekuser @member, reply pesan member, atau .cekuser 628xxxx")
	}
	target, ok := b.resolveModerationTarget(ctx, chat, isGroup, raw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Target tidak valid.")
	}
	if b.moderation == nil {
		return b.replyText(ctx, chat, evt, "Fitur manajemen user belum tersedia.")
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Status %s:\n", target)
	now := time.Now().UnixMilli()
	s, found, err := b.moderation.GetSanction(target, now)
	if err != nil {
		return err
	}
	if !found {
		sb.WriteString("Sanksi: tidak ada\n")
	} else if s.Kind == db.SanctionBan {
		sb.WriteString("Sanksi: 🚫 banned permanen\n")
	} else {
		fmt.Fprintf(&sb, "Sanksi: ⏳ timeout sampai %s\n", formatSanctionTime(s.Until))
	}
	if found && s.Reason != "" {
		sb.WriteString("Alasan: " + s.Reason + "\n")
	}
	warnings, err := b.moderation.ListWarnings(target)
	if err != nil {
		return err
	}
	fmt.Fprintf(&sb, "Peringatan: %d", len(warnings))
	return b.replyText(ctx, chat, evt, sb.String())
}

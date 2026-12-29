package bot

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/guard"
)

func (b *bot) recordGameStat(userID string, won bool) {
	if err := b.db.RecordGameResult(userID, won); err != nil {
		fmt.Println("[error] simpan statistik game:", err)
	}
	b.recordMission(userID, "game")
}

func (b *bot) recordBetStat(userID string, won bool) {
	if err := b.db.RecordBetResult(userID, won); err != nil {
		fmt.Println("[error] simpan statistik judi:", err)
	}
	b.recordMission(userID, "bet")
}

func (b *bot) recordOutcomes(outcomes []commands.PlayerOutcome) {
	for _, o := range outcomes {
		switch o.Result {
		case "win":
			b.recordBetStat(o.ID, true)
		case "loss":
			b.recordBetStat(o.ID, false)
		}
	}
}

// aiProfileFor menyusun profil pengguna sebagai teks konteks untuk AI.
func (b *bot) aiProfileFor(info types.MessageInfo) string {
	p, ok, err := b.db.GetAIProfile(walletID(info))
	if err != nil {
		fmt.Println("[error] baca profil AI:", err)
		return ""
	}
	if !ok {
		return ""
	}
	var lines []string
	if p.Nickname != "" {
		lines = append(lines, "Nama panggilan: "+p.Nickname)
	}
	if p.Preferences != "" {
		lines = append(lines, "Preferensi: "+p.Preferences)
	}
	if p.Notes != "" {
		lines = append(lines, "Catatan: "+p.Notes)
	}
	return strings.Join(lines, "\n")
}

func normalizeProfileText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func profileValue(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func formatAIProfile(p db.AIProfile) string {
	var sb strings.Builder
	sb.WriteString("Nama panggilan: " + profileValue(p.Nickname) + "\n")
	sb.WriteString("Preferensi: " + profileValue(p.Preferences) + "\n")
	sb.WriteString("Catatan: " + profileValue(p.Notes))
	return sb.String()
}

func (b *bot) handleProfile(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo, isGroup bool) error {
	myID := walletID(info)
	targetID := myID
	own := true
	var replyPart string
	var mentions []string
	if ci := contextInfo(evt.Message); ci != nil {
		replyPart = ci.GetParticipant()
		mentions = ci.GetMentionedJID()
	}
	// di chat pribadi selalu profil sendiri; data member lain hanya lewat grup
	if isGroup {
		if raw, ok := guard.TargetJID(replyPart, mentions, strings.TrimSpace(args)); ok {
			targetID = b.resolveTargetWallet(ctx, chat, isGroup, raw)
			own = targetID == myID
		}
	}

	coins, err := b.db.Wallet(targetID)
	if err != nil {
		return err
	}
	rank, total, err := b.db.WalletRank(targetID)
	if err != nil {
		return err
	}
	stats, err := b.db.GetUserStats(targetID)
	if err != nil {
		return err
	}
	profile, hasAI, err := b.db.GetAIProfile(targetID)
	if err != nil {
		return err
	}
	afkReason, afkSince, isAFK := b.findAFK(afkJIDKeys(targetID))
	nowMs := time.Now().UnixMilli()
	items, _ := b.db.GetUserItems(targetID, nowMs)
	badge := commands.HighestBadge(items)

	label := "kamu"
	if !own {
		if u := guard.UserPart(targetID); u != "" {
			label = "@" + u
		} else {
			label = targetID
		}
	}

	var sb strings.Builder
	sb.WriteString("👤 Profil " + label)
	if badge != "" {
		sb.WriteString(" [" + badge + "]")
	}
	sb.WriteByte('\n')
	sb.WriteString(fmt.Sprintf("🪙 Saldo: %d koin", coins))
	if total > 0 && rank <= total {
		sb.WriteString(fmt.Sprintf(" (peringkat #%d dari %d)", rank, total))
	}
	sb.WriteByte('\n')
	sb.WriteString(fmt.Sprintf("🎮 Game: %d menang / %d kalah\n", stats.GameWin, stats.GameLoss))
	sb.WriteString(fmt.Sprintf("🎰 Judi: %d menang / %d kalah\n", stats.BetWin, stats.BetLoss))
	if isAFK {
		sb.WriteString("💤 Status: AFK")
		if strings.TrimSpace(afkReason) != "" {
			sb.WriteString(" - " + afkReason)
		}
		if afkSince > 0 {
			sb.WriteString(" (" + formatDuration(time.Since(time.UnixMilli(afkSince))) + ")")
		}
		sb.WriteByte('\n')
	} else {
		sb.WriteString("💤 Status: Aktif\n")
	}
	// profil AI hanya ditampilkan ke pemiliknya sendiri
	if own {
		sb.WriteString("🧠 Profil AI:\n")
		if hasAI && (profile.Nickname != "" || profile.Preferences != "" || profile.Notes != "") {
			sb.WriteString("  Nama panggilan: " + profileValue(profile.Nickname) + "\n")
			sb.WriteString("  Preferensi: " + profileValue(profile.Preferences) + "\n")
			sb.WriteString("  Catatan: " + profileValue(profile.Notes) + "\n")
		} else {
			sb.WriteString("  Belum diatur.\n")
		}
		sb.WriteString("Ubah: .profilai nama|suka|catatan|hapus")
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

const profileAIUsage = "Pakai: .profilai (lihat), .profilai nama <panggilan>, .profilai suka <preferensi>, .profilai catatan <teks>, .profilai hapus"

func (b *bot) handleProfileAI(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) error {
	id := walletID(info)
	trimmed := strings.TrimSpace(args)
	if trimmed == "" {
		p, _, err := b.db.GetAIProfile(id)
		if err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "🧠 Profil AI kamu:\n"+formatAIProfile(p)+"\n\n"+profileAIUsage)
	}
	fields := strings.Fields(trimmed)
	sub := strings.ToLower(fields[0])
	rest := strings.TrimSpace(strings.TrimPrefix(trimmed, fields[0]))

	p, _, err := b.db.GetAIProfile(id)
	if err != nil {
		return err
	}
	p.UserID = id

	switch sub {
	case "nama", "panggilan", "nickname", "nick":
		val := normalizeProfileText(rest)
		if val == "" {
			return b.replyText(ctx, chat, evt, "Pakai: .profilai nama <panggilan>")
		}
		if utf8.RuneCountInString(val) > 40 {
			return b.replyText(ctx, chat, evt, "Nama panggilan maksimal 40 karakter.")
		}
		p.Nickname = val
	case "suka", "preferensi", "pref":
		val := normalizeProfileText(rest)
		if val == "" {
			return b.replyText(ctx, chat, evt, "Pakai: .profilai suka <preferensi>")
		}
		if utf8.RuneCountInString(val) > 200 {
			return b.replyText(ctx, chat, evt, "Preferensi maksimal 200 karakter.")
		}
		p.Preferences = val
	case "catatan", "note", "notes":
		val := normalizeProfileText(rest)
		if val == "" {
			return b.replyText(ctx, chat, evt, "Pakai: .profilai catatan <teks>")
		}
		if utf8.RuneCountInString(val) > 300 {
			return b.replyText(ctx, chat, evt, "Catatan maksimal 300 karakter.")
		}
		p.Notes = val
	case "hapus", "reset", "clear":
		switch strings.ToLower(normalizeProfileText(rest)) {
		case "":
			if err := b.db.DeleteAIProfile(id); err != nil {
				return err
			}
			return b.replyText(ctx, chat, evt, "Profil AI kamu sudah dihapus.")
		case "nama", "panggilan":
			p.Nickname = ""
		case "suka", "preferensi":
			p.Preferences = ""
		case "catatan":
			p.Notes = ""
		default:
			return b.replyText(ctx, chat, evt, "Pakai: .profilai hapus [nama|suka|catatan]")
		}
	default:
		return b.replyText(ctx, chat, evt, profileAIUsage)
	}

	if p.Nickname == "" && p.Preferences == "" && p.Notes == "" {
		if err := b.db.DeleteAIProfile(id); err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, "Profil AI kamu sekarang kosong.")
	}
	p.UpdatedAt = time.Now().UnixMilli()
	if err := b.db.SaveAIProfile(p); err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, "🧠 Profil AI diperbarui:\n"+formatAIProfile(p))
}

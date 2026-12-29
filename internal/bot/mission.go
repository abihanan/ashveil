package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
)

func (b *bot) recordMission(userID, mission string) {
	if err := b.db.IncrementMission(userID, commands.DateWIB(time.Now()), mission); err != nil {
		fmt.Println("[error] catat misi:", err)
	}
}

func (b *bot) handleMisi(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) error {
	sub := strings.ToLower(strings.TrimSpace(args))
	if sub == "klaim" || sub == "claim" {
		return b.handleClaimMisi(ctx, evt, chat, info)
	}

	id := walletID(info)
	date := commands.DateWIB(time.Now())
	progress, err := b.db.GetMissions(id, date)
	if err != nil {
		return err
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🎯 *Misi Harian (%s WIB)*\n", date))
	ready := false
	for _, m := range commands.DailyMissions() {
		p := progress[m.Key]
		cur := p.Progress
		if cur > m.Target {
			cur = m.Target
		}
		var status string
		switch {
		case p.Claimed:
			status = "☑️ Sudah diklaim"
		case cur >= m.Target:
			status = "✅ Siap diklaim!"
			ready = true
		default:
			status = fmt.Sprintf("⏳ %d/%d", cur, m.Target)
		}
		sb.WriteString(fmt.Sprintf("• %s (+%d koin) — %s\n", m.Title, m.Reward, status))
	}
	if ready {
		sb.WriteString("\nKetik .misi klaim (atau .klaimmisi) untuk ambil hadiah!")
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleClaimMisi(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) error {
	id := walletID(info)
	date := commands.DateWIB(time.Now())
	claimed, totalReward, newBal, err := b.db.ClaimMissions(id, date, commands.DailyMissionRewards())
	if err != nil {
		return err
	}
	if len(claimed) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada misi yang siap diklaim. Cek progres dengan .misi.")
	}
	var names []string
	for _, k := range claimed {
		names = append(names, "• "+commands.MissionTitle(k))
	}
	note := b.autoCollectNotice(id, totalReward)
	if note != "" {
		newBal, _ = b.db.Wallet(id)
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"🎉 Hadiah misi harian diklaim (+%d koin):\n%s%s\n🪙 Saldo sekarang: %d koin",
		totalReward, strings.Join(names, "\n"), note, newBal,
	))
}

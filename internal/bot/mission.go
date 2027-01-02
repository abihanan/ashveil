package bot

import (
	"fmt"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/logx"
)

func (b *bot) recordMission(userID, mission string) {
	if err := b.missions.IncrementMission(userID, commands.DateWIB(time.Now()), mission); err != nil {
		logx.Errorf("catat misi: %v", err)
	}
}

func (b *bot) handleMisi(r *cmdRequest) error {
	ctx, evt, chat, args, info, isGroup := r.ctx, r.evt, r.chat, r.args, r.info, r.isGroup
	sub := strings.ToLower(strings.TrimSpace(args))
	if sub == "klaim" || sub == "claim" {
		return b.handleClaimMisi(&cmdRequest{ctx: ctx, evt: evt, chat: chat, info: info, isGroup: isGroup})
	}

	id := walletID(info)
	date := commands.DateWIB(time.Now())
	progress, err := b.missions.GetMissions(id, date)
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
		sb.WriteString(fmt.Sprintf("• %s (+%d koin): %s\n", m.Title, m.Reward, status))
	}
	if ready {
		sb.WriteString("\nKetik .misi klaim (atau .klaimmisi) untuk ambil hadiah!")
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleClaimMisi(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	id := walletID(info)
	if b.faucetBlocked(id) {
		return b.replyText(ctx, chat, evt, faucetOffText)
	}
	date := commands.DateWIB(time.Now())
	specs := map[string]db.MissionReward{}
	for k, v := range commands.DailyMissionRewards() {
		specs[k] = db.MissionReward{Target: v.Target, Reward: v.Reward}
	}
	claimed, totalReward, newBal, err := b.missions.ClaimMissions(id, date, specs)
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
		if bal, err := b.wallet.Wallet(id); err != nil {
			logx.Warnf("baca saldo setelah klaim misi: %v", err)
		} else {
			newBal = bal
		}
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"🎉 Hadiah misi harian diklaim (+%d koin):\n%s%s\n🪙 Saldo sekarang: %d koin",
		totalReward, strings.Join(names, "\n"), note, newBal,
	))
}

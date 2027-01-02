package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

const (
	dailyReward            int64 = 75
	dailyStreakBonus       int64 = 5
	dailyStreakMaxBonusDay int64 = 6 // hari ke-7 dst. dapat bonus penuh +30
	dailyFreeGameRewardCap int64 = 50
	wealthTaxThreshold     int64 = 100_000
	wealthTaxPercent       int64 = 5
)

// ecoConfig adalah setelan ekonomi yang bisa diubah owner lewat .setekonomi;
// nilai kosong di settings memakai konstanta di atas sebagai default.
type ecoConfig struct {
	Daily   int64
	Bonus   int64
	GameCap int64
	Tax     int64 // persen bulat 0-50
	Faucet  bool
}

func (b *bot) ecoConfig() ecoConfig {
	cfg := ecoConfig{Daily: dailyReward, Bonus: dailyStreakBonus, GameCap: dailyFreeGameRewardCap, Faucet: true}
	if b.settings == nil {
		return cfg
	}
	read := func(key string, cur int64) int64 {
		v, err := b.settings.GetSetting(key)
		if err != nil || v == "" {
			return cur
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return cur
		}
		return n
	}
	cfg.Daily = read("eco_daily", cfg.Daily)
	cfg.Bonus = read("eco_bonus", cfg.Bonus)
	cfg.GameCap = read("eco_game_cap", cfg.GameCap)
	cfg.Tax = read("eco_tax", cfg.Tax)
	if v, err := b.settings.GetSetting("eco_faucet"); err == nil && v == "off" {
		cfg.Faucet = false
	}
	return cfg
}

func (b *bot) isOwnerWallet(userID string) bool {
	owner := guard.UserPart(b.cfg.OwnerNumber)
	return owner != "" && guard.UserPart(userID) == owner
}

// faucetBlocked true kalau faucet koin dimatikan owner untuk pengguna ini.
func (b *bot) faucetBlocked(userID string) bool {
	return !b.ecoConfig().Faucet && !b.isOwnerWallet(userID)
}

const faucetOffText = "Faucet koin (daily, misi, hadiah game gratis, redeem) sedang dimatikan owner."

func (b *bot) applyWealthTaxNotice(userID string) (int64, string) {
	if b.wallet == nil {
		return 0, ""
	}
	taxed, bal, err := b.wallet.ApplyWealthTax(userID, commands.DateWIB(time.Now()), wealthTaxThreshold, wealthTaxPercent)
	if err != nil || taxed <= 0 {
		return 0, ""
	}
	return bal, fmt.Sprintf("\n🏛️ Pajak kekayaan (>100k, %d%%): -%d koin (masuk kas bot)", wealthTaxPercent, taxed)
}

func (b *bot) handleSaldo(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	id := walletID(info)
	coins, err := b.wallet.Wallet(id)
	if err != nil {
		return err
	}
	newBal, taxNote := b.applyWealthTaxNotice(id)
	if taxNote != "" {
		coins = newBal
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo koin kamu: %d%s", coins, taxNote))
}

func (b *bot) handlePajak(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	id := walletID(info)
	coins, err := b.wallet.Wallet(id)
	if err != nil {
		return err
	}
	newBal, taxNote := b.applyWealthTaxNotice(id)
	if taxNote != "" {
		coins = newBal
	}
	est := int64(0)
	if coins > wealthTaxThreshold {
		est = (coins - wealthTaxThreshold) * wealthTaxPercent / 100
		if est < 1 {
			est = 1
		}
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"🏛️ *Pajak Kekayaan*\n• Batas bebas pajak: %d koin\n• Tarif: %d%% per hari (WIB) dari kelebihan di atas %d koin\n• Saldo kamu: %d koin\n• Estimasi pajak harian saat ini: %d koin%s",
		wealthTaxThreshold, wealthTaxPercent, wealthTaxThreshold, coins, est, taxNote,
	))
}

func (b *bot) handleDailyJob(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	userID := walletID(info)
	
	// parse args: "ambil" or "klaim"
	arg := strings.ToLower(strings.TrimSpace(args))
	
	switch arg {
	case "ambil", "get":
		// pick new job
		jobID, lastClaim, err := b.wallet.GetDailyJob(userID)
		if err != nil {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal baca status job: %v", err))
		}
		if lastClaim > 0 {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Sudah punya job aktif: %s. Klaim dulu dengan .job klaim atau tunggu next day.", commands.FindJobByID(jobID).Name))
		}
		
		// pick random job
		job := commands.GetDailyJob()
		now := time.Now().UnixMilli()
		if err := b.wallet.SetDailyJob(userID, job.ID, now); err != nil {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal ambil job: %v", err))
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("*Job baru!*%s\nTarget: %d task(s)\nReward: %d koin\nKerja dengan aktif di grup/commands. Bot catat progress otomatis.", job.Name, job.Target, job.Reward))
		
	case "klaim", "claim":
		// claim reward
		_, lastClaim, err := b.wallet.GetDailyJob(userID)
		if err != nil {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal baca status job: %v", err))
		}
		if lastClaim == 0 {
			return b.replyText(ctx, chat, evt, "Tidak ada job aktif. Ambil job dulu dengan .job ambil.")
		}
		
		earned, err := commands.ClaimJobReward(b.wallet.(*db.DB), userID, time.Now().UnixMilli())
		if err != nil {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal klaim reward: %v", err))
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("*Job selesai!* Hadiah +%d koin! Saldo sekarang: %d koin", earned, earned))
		
	default:
		// show status
		jobID, lastClaim, err := b.wallet.GetDailyJob(userID)
		if err != nil {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Gagal baca status job: %v", err))
		}
		if lastClaim == 0 {
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Belum ada job aktif.\n%s\nGunakan `.job ambil` untuk ambil job baru.", commands.FormatJobList()))
		}
		
		job := commands.FindJobByID(jobID)
		return b.replyText(ctx, chat, evt, commands.JobProgressMessage(job.ID, 0, job.Target))
	}
}

func (b *bot) handleDaily(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	if b.faucetBlocked(walletID(info)) {
		return b.replyText(ctx, chat, evt, faucetOffText)
	}
	cfg := b.ecoConfig()
	res, err := b.wallet.DailyClaim(walletID(info), commands.DateWIB(time.Now()), cfg.Daily, cfg.Bonus, dailyStreakMaxBonusDay)
	if err != nil {
		return err
	}
	if !res.Claimed {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu sudah klaim daily hari ini (WIB). Streak: %d hari. Saldo: %d koin", res.Streak, res.Coins))
	}
	b.recordMission(walletID(info), "daily")
	note := b.autoCollectNotice(walletID(info), res.Reward)
	if note != "" {
		coins, err := b.wallet.Wallet(walletID(info))
		if err != nil {
			logx.Warnf("baca saldo setelah daily: %v", err)
		} else {
			res.Coins = coins
		}
	}
	streakLine := fmt.Sprintf("Streak: %d hari", res.Streak)
	if bonus := res.Reward - cfg.Daily; bonus > 0 {
		streakLine += fmt.Sprintf(" (bonus +%d)", bonus)
	}
	if res.Reset {
		streakLine += "\nStreak sebelumnya terputus, mulai dari 1 lagi."
	}
	if taxedBal, taxNote := b.applyWealthTaxNotice(walletID(info)); taxNote != "" {
		res.Coins = taxedBal
		note += taxNote
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Daily +%d koin!%s\n%s\nSaldo sekarang: %d koin", res.Reward, note, streakLine, res.Coins))
}

func (b *bot) resolveTargetWallet(ctx context.Context, chat types.JID, isGroup bool, raw string) string {
	if !isGroup {
		return walletIDFromJID(raw)
	}
	gctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	members, _, err := b.groupMembers(gctx, chat)
	if err == nil {
		if m, ok := guard.FindMember(members, []string{guard.UserPart(raw)}); ok {
			if m.PhoneNumber != "" {
				return walletIDFromJID(m.PhoneNumber)
			}
			if m.JID != "" {
				return walletIDFromJID(m.JID)
			}
		}
	}
	return walletIDFromJID(raw)
}

func (b *bot) handleTransfer(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	ci := contextInfo(evt.Message)
	fields := strings.Fields(args)
	var targetRaw, amountStr string
	if ci != nil && strings.TrimSpace(ci.GetParticipant()) != "" {
		targetRaw = strings.TrimSpace(ci.GetParticipant())
		if len(fields) > 0 {
			amountStr = fields[len(fields)-1]
		}
	} else if ci != nil && len(ci.GetMentionedJID()) > 0 {
		targetRaw = ci.GetMentionedJID()[0]
		if len(fields) > 0 {
			amountStr = fields[len(fields)-1]
		}
	} else if len(fields) >= 2 {
		targetRaw = fields[0]
		amountStr = fields[1]
	}
	if targetRaw == "" || amountStr == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .transfer @member 100, reply pesan member dengan .transfer 100, atau .transfer 628xxxx 100")
	}
	amount, err := strconv.ParseInt(amountStr, 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
	}
	from := walletID(info)
	to := b.resolveTargetWallet(ctx, chat, evt.Info.IsGroup || chat.Server == types.GroupServer, targetRaw)
	if from == to {
		return b.replyText(ctx, chat, evt, "Tidak bisa transfer ke diri sendiri.")
	}
	tax := commands.TaxAmount(amount, b.ecoConfig().Tax)
	if err := b.wallet.TransferCoins(from, to, amount, tax); err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficient):
			coins, _ := b.wallet.Wallet(from)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin", coins))
		case errors.Is(err, db.ErrInvalidAmount):
			return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
		default:
			return err
		}
	}
	coins, _ := b.wallet.Wallet(from)
	text := fmt.Sprintf("Berhasil transfer %d koin.\nSaldo kamu sekarang: %d koin", amount, coins)
	if tax > 0 {
		text += fmt.Sprintf("\nPajak %d koin masuk kas bot, penerima menerima %d koin.", tax, amount-tax)
	}
	return b.replyText(ctx, chat, evt, text)
}

func (b *bot) handlePeringkat(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	top, err := b.wallet.TopWallets(10)
	if err != nil {
		return err
	}
	if len(top) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada yang punya koin. Klaim .daily dulu yuk!")
	}
	var sb strings.Builder
	sb.WriteString("🏆 Peringkat koin:\n")
	for i, w := range top {
		sb.WriteString(fmt.Sprintf("%d. %s - %d koin\n", i+1, w.UserID, w.Coins))
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

// creditPoolPayout membayar hadiah dari kas bot (taruhan yang sudah masuk kas).
// Pajak (bila aktif) ditahan di kas: hanya jumlah bersih yang keluar kas, dan
// pajaknya dicatat lewat RecordTax. Mengembalikan saldo dan jumlah bersih.
func (b *bot) creditPoolPayout(userID string, amount int64, source string) (coins, net int64, ok bool) {
	if amount <= 0 {
		return 0, 0, false
	}
	tax := commands.TaxAmount(amount, b.ecoConfig().Tax)
	net = amount - tax
	if _, err := b.wallet.CreditFromPool(userID, net, source); err != nil {
		logx.Errorf("bayar hadiah dari kas bot: %v", err)
		return 0, 0, false
	}
	if tax > 0 {
		if err := b.wallet.RecordTax(tax); err != nil {
			logx.Warnf("catat pajak hadiah: %v", err)
		}
	}
	coins, err := b.wallet.Wallet(userID)
	if err != nil {
		return net, net, true
	}
	return coins, net, true
}

// addFreeGameCoins memberi hadiah game gratis dengan batas harian per pengguna.
// ok=false berarti penyimpanan gagal; granted=0 dengan ok=true berarti batas tercapai.
func (b *bot) addFreeGameCoins(userID string, amount int64) (granted, coins int64, ok bool) {
	if amount <= 0 {
		return 0, 0, true
	}
	cfg := b.ecoConfig()
	if !cfg.Faucet && !b.isOwnerWallet(userID) {
		c, _ := b.wallet.Wallet(userID)
		return 0, c, true
	}
	g, err := b.wallet.ClaimFreeGameReward(userID, commands.DateWIB(time.Now()), amount, cfg.GameCap)
	if err != nil {
		logx.Errorf("tambah koin game: %v", err)
		return 0, 0, false
	}
	c, err := b.wallet.Wallet(userID)
	if err != nil {
		return g, 0, true
	}
	return g, c, true
}

func (b *bot) finishGame(ctx context.Context, chat types.JID, evt *events.Message, info types.MessageInfo, reply string, done, won bool, reward int64, staked bool) error {
	id := walletID(info)
	if done {
		switch {
		case won:
			b.recordGameStat(id, true)
		case strings.Contains(reply, "Seri!"):
			// seri tidak dihitung menang atau kalah
		default:
			b.recordGameStat(id, false)
		}
	}
	if done && won && reward > 0 {
		if staked {
			if coins, net, ok := b.creditPoolPayout(id, reward, "game"); ok {
				note := b.autoCollectNotice(id, net)
				if note != "" {
					if bal, err := b.wallet.Wallet(id); err != nil {
						logx.Warnf("baca saldo setelah hadiah game: %v", err)
					} else {
						coins = bal
					}
				}
				taxNote := ""
				if tax := reward - net; tax > 0 {
					taxNote = fmt.Sprintf(" (termasuk pajak %d koin ke kas bot)", tax)
				}
				reply += fmt.Sprintf("\n🪙 +%d koin%s%s (saldo: %d)", net, taxNote, note, coins)
			}
		} else {
			granted, coins, ok := b.addFreeGameCoins(id, reward)
			switch {
			case ok && granted > 0:
				note := b.autoCollectNotice(id, granted)
				if note != "" {
					if bal, err := b.wallet.Wallet(id); err != nil {
						logx.Warnf("baca saldo setelah hadiah game: %v", err)
					} else {
						coins = bal
					}
				}
				reply += fmt.Sprintf("\n🪙 +%d koin%s (saldo: %d)", granted, note, coins)
			case ok && granted == 0:
				if b.faucetBlocked(id) {
					reply += "\n🪙 Hadiah game gratis sedang dimatikan owner."
				} else {
					reply += fmt.Sprintf("\n🪙 Hadiah game gratis hari ini sudah mencapai batas %d koin.", b.ecoConfig().GameCap)
				}
			}
		}
	}
	return b.replyText(ctx, chat, evt, reply)
}

func (b *bot) handleEkonomi(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	days, ok := commands.ParseEkonomiDays(r.args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .ekonomi [1|7|30] (jumlah hari, default 1).")
	}
	loc := wibLocation()
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start := today.AddDate(0, 0, -int(days)+1)
	stats, err := b.wallet.EconomyStats(start.UnixMilli(), today.Add(24*time.Hour).UnixMilli())
	if err != nil {
		return err
	}
	label := "hari ini WIB"
	if days > 1 {
		label = fmt.Sprintf("%d hari terakhir WIB", days)
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📊 *Ekonomi Ashveil (%s)*\n", label))
	sb.WriteString(fmt.Sprintf("• Uang beredar: %d koin (dompet %d + bank %d + kas bot %d)\n",
		stats.WalletTotal+stats.BankTotal+stats.PoolTotal, stats.WalletTotal, stats.BankTotal, stats.PoolTotal))
	sb.WriteString(fmt.Sprintf("• Dicetak: %d koin\n", stats.Minted))
	sb.WriteString(fmt.Sprintf("• Ditarik dari dompet: %d koin\n", stats.Withdrawn))
	sb.WriteString(fmt.Sprintf("• Dibayar dari kas bot: %d koin\n", stats.Released))
	sb.WriteString(fmt.Sprintf("• Pajak terkumpul ke kas bot: %d koin\n", stats.TaxTotal))
	if len(stats.TopSources) == 0 {
		sb.WriteString("• Belum ada sumber koin pada rentang ini.")
	} else {
		sb.WriteString("• Sumber koin terbesar:\n")
		max := len(stats.TopSources)
		if max > 5 {
			max = 5
		}
		for i := 0; i < max; i++ {
			sb.WriteString(fmt.Sprintf("  %d. %s: %d koin\n", i+1, stats.TopSources[i].Source, stats.TopSources[i].Amount))
		}
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleMutasi(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	limit, ok := commands.ParseMutasiLimit(r.args)
	if !ok {
		return b.replyText(ctx, chat, evt, "Pakai: .mutasi [jumlah] (default 10, maks 20).")
	}
	entries, err := b.wallet.Ledger(walletID(info), limit)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada mutasi koin untuk kamu.")
	}
	var sb strings.Builder
	sb.WriteString("🧾 *Mutasi koin kamu:*\n")
	for _, e := range entries {
		sign := "+"
		if e.Amount < 0 {
			sign = "-"
		}
		amt := e.Amount
		if amt < 0 {
			amt = -amt
		}
		sb.WriteString(fmt.Sprintf("• %s | %s | %s%d koin\n", commands.FormatTimeWIB(e.CreatedAt), e.Source, sign, amt))
	}
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleBank(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	id := walletID(info)
	fields := strings.Fields(strings.ToLower(args))
	if len(fields) == 0 {
		coins, err := b.wallet.Wallet(id)
		if err != nil {
			return err
		}
		bank, err := b.wallet.Bank(id)
		if err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("🏦 *Bank kamu*\n• Dompet: %d koin\n• Tabungan (aman dari rampok): %d koin\n• Total: %d koin\nPakai: .bank setor <jumlah> | .bank tarik <jumlah>", coins, bank, coins+bank))
	}
	if len(fields) != 2 || (fields[0] != "setor" && fields[0] != "tarik") {
		return b.replyText(ctx, chat, evt, "Pakai: .bank setor <jumlah> atau .bank tarik <jumlah>.")
	}
	amount, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
	}
	var coins, bank int64
	if fields[0] == "setor" {
		coins, bank, err = b.wallet.DepositBank(id, amount)
	} else {
		coins, bank, err = b.wallet.WithdrawBank(id, amount)
	}
	if err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficient):
			if fields[0] == "setor" {
				bal, _ := b.wallet.Wallet(id)
				return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo dompet tidak cukup. Dompet sekarang: %d koin", bal))
			}
			bal, _ := b.wallet.Bank(id)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo tabungan tidak cukup. Tabungan sekarang: %d koin", bal))
		case errors.Is(err, db.ErrInvalidAmount):
			return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
		default:
			return err
		}
	}
	verb := "disetor ke bank"
	if fields[0] == "tarik" {
		verb = "ditarik dari bank ke dompet"
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("🏦 Berhasil %s %d koin.\n• Dompet: %d koin\n• Tabungan: %d koin", verb, amount, coins, bank))
}

func (b *bot) handleKasbot(r *cmdRequest) error {
	ctx, evt, chat, args := r.ctx, r.evt, r.chat, r.args
	if !b.requireOwner(r) {
		return nil
	}
	fields := strings.Fields(strings.ToLower(args))
	if len(fields) == 0 {
		pool, err := b.wallet.BotPool()
		if err != nil {
			return err
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("🏦 Kas bot: %d koin\nPakai: .kasbot tambah <jumlah> | .kasbot kurangi <jumlah>", pool))
	}
	if len(fields) != 2 || (fields[0] != "tambah" && fields[0] != "kurangi") {
		return b.replyText(ctx, chat, evt, "Pakai: .kasbot tambah <jumlah> atau .kasbot kurangi <jumlah>.")
	}
	amount, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
	}
	delta, source := amount, "kasbot_tambah"
	if fields[0] == "kurangi" {
		delta, source = -amount, "kasbot_kurangi"
	}
	pool, err := b.wallet.AdjustPool(delta, source)
	if err != nil {
		if errors.Is(err, db.ErrPoolInsufficient) {
			cur, _ := b.wallet.BotPool()
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Kas bot tidak cukup dikurangi. Kas sekarang: %d koin", cur))
		}
		return err
	}
	logx.Infof("kas bot diubah owner: delta=%d kas=%d", delta, pool)
	return b.replyText(ctx, chat, evt, fmt.Sprintf("🏦 Kas bot sekarang: %d koin", pool))
}

// parseTargetAmount membaca target dan jumlah dari reply/mention/argumen,
// dipakai bersama .addkoin dan .tarikoin (owner).
func (b *bot) parseTargetAmount(r *cmdRequest) (target, amountStr string) {
	ci := contextInfo(r.evt.Message)
	fields := strings.Fields(r.args)
	if ci != nil && strings.TrimSpace(ci.GetParticipant()) != "" {
		target = strings.TrimSpace(ci.GetParticipant())
		if len(fields) > 0 {
			amountStr = fields[len(fields)-1]
		}
	} else if ci != nil && len(ci.GetMentionedJID()) > 0 {
		target = ci.GetMentionedJID()[0]
		if len(fields) > 0 {
			amountStr = fields[len(fields)-1]
		}
	} else if len(fields) >= 2 {
		target, amountStr = fields[0], fields[1]
	}
	return target, amountStr
}

func (b *bot) handleTarikKoin(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	const usage = "Pakai: .tarikoin @member 100, reply pesan member dengan .tarikoin 100, atau .tarikoin 628xxxx 100"
	targetRaw, amountStr := b.parseTargetAmount(r)
	if targetRaw == "" || amountStr == "" {
		return b.replyText(ctx, chat, evt, usage)
	}
	amount, err := strconv.ParseInt(amountStr, 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
	}
	target := b.resolveTargetWallet(ctx, chat, r.isGroup, targetRaw)
	balance, err := b.wallet.WithdrawCoins(target, amount)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrInsufficient):
			coins, _ := b.wallet.Wallet(target)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo %s tidak cukup (saldo sekarang: %d koin).", target, coins))
		case errors.Is(err, db.ErrInvalidAmount):
			return b.replyText(ctx, chat, evt, "Jumlah harus angka positif.")
		default:
			return err
		}
	}
	logx.Infof("koin ditarik owner: jumlah=%d target=%s", amount, target)
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Berhasil menarik %d koin dari %s.\nSaldo sekarang: %d koin", amount, target, balance))
}

var ecoSettingKeys = map[string]string{
	"daily":     "eco_daily",
	"bonus":     "eco_bonus",
	"batasgame": "eco_game_cap",
	"pajak":     "eco_tax",
}

func (b *bot) handleSetEkonomi(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	if !b.requireOwner(r) {
		return nil
	}
	cfg := b.ecoConfig()
	fields := strings.Fields(strings.ToLower(r.args))
	if len(fields) == 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"⚙️ *Setelan ekonomi*\n• daily: %d koin\n• bonus streak: %d koin/hari\n• batasgame: %d koin/hari\n• pajak: %d%%\n• faucet: %s\nPakai: .setekonomi <daily|bonus|batasgame|pajak> <angka>, .setekonomi faucet on|off, .setekonomi reset",
			cfg.Daily, cfg.Bonus, cfg.GameCap, cfg.Tax, map[bool]string{true: "on", false: "off"}[cfg.Faucet]))
	}
	key := fields[0]
	if key == "reset" {
		for _, k := range ecoSettingKeys {
			if err := b.settings.SetSetting(k, ""); err != nil {
				return err
			}
		}
		if err := b.settings.SetSetting("eco_faucet", "on"); err != nil {
			return err
		}
		logx.Infof("setelan ekonomi direset owner")
		return b.replyText(ctx, chat, evt, "⚙️ Setelan ekonomi dikembalikan ke default.")
	}
	if key == "faucet" {
		if len(fields) != 2 || (fields[1] != "on" && fields[1] != "off") {
			return b.replyText(ctx, chat, evt, "Pakai: .setekonomi faucet on atau .setekonomi faucet off.")
		}
		if err := b.settings.SetSetting("eco_faucet", fields[1]); err != nil {
			return err
		}
		logx.Infof("faucet ekonomi diubah owner: %s", fields[1])
		return b.replyText(ctx, chat, evt, fmt.Sprintf("⚙️ Faucet koin sekarang %s.", fields[1]))
	}
	setting, ok := commands.EcoSettingByKey(key)
	if !ok || len(fields) != 2 {
		return b.replyText(ctx, chat, evt, "Pakai: .setekonomi <daily|bonus|batasgame|pajak> <angka>, .setekonomi faucet on|off, atau .setekonomi reset.")
	}
	n, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || n < setting.Min || n > setting.Max {
		suffix := " koin"
		if setting.Percent {
			suffix = "%"
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("%s harus antara %d dan %d%s.", setting.Label, setting.Min, setting.Max, suffix))
	}
	if err := b.settings.SetSetting(ecoSettingKeys[key], strconv.FormatInt(n, 10)); err != nil {
		return err
	}
	logx.Infof("setelan ekonomi diubah owner: %s=%d", key, n)
	suffix := " koin"
	if setting.Percent {
		suffix = "%"
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("⚙️ %s sekarang: %d%s.", setting.Label, n, suffix))
}

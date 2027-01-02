package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/ai"
	"ashveil/internal/commands"
	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

// aiTools memasang semua tool baca data bot untuk satu permintaan AI chat.
func (b *bot) aiTools(chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo) []ai.Tool {
	tools := b.economyAITools(chat, isGroup, evt, info)
	tools = append(tools, b.profileAITool(chat, isGroup, evt, info))
	tools = append(tools, b.personalAITool(info))
	tools = append(tools, b.marketAITool(info))
	return tools
}

// aiDataTarget menentukan ID dompet dari argumen target AI. Target dari
// reply/mention pesan pengguna dipercaya sebagai anggota grup; nomor dari
// argumen AI harus terverifikasi ada di daftar anggota grup.
func (b *bot) aiDataTarget(ctx context.Context, chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo, raw string) (targetID string, own bool, errMsg string) {
	selfID := walletID(info)
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" || lower == "saya" || lower == "aku" || lower == "gue" || lower == "sendiri" || lower == "pengirim" || lower == "user" || lower == "pengguna" {
		return selfID, true, ""
	}
	if guard.UserPart(raw) == guard.UserPart(selfID) && guard.UserPart(raw) != "" {
		return selfID, true, ""
	}
	if !isGroup {
		return "", false, "Di chat pribadi data hanya bisa untuk diri sendiri. Panggil tool ini lagi tanpa target."
	}

	targetIsPronoun := lower == "dia" || lower == "orang itu" || lower == "member itu" || lower == "user itu" || lower == "target" || lower == "nya"
	numPart := guard.UserPart(raw)
	if targetIsPronoun || numPart == "" {
		// Nama bebas tidak bisa dipetakan dari daftar anggota (tidak ada
		// nama tampilan), jadi hanya reply/mention pesan ini yang dipakai.
		if trusted := b.aiTrustedTarget(evt, info); trusted != "" {
			id := b.resolveGroupMemberWallet(ctx, chat, trusted)
			if id == "" {
				id = walletIDFromJID(trusted)
			}
			return id, id == selfID, ""
		}
		return "", false, "Target tidak jelas. Minta pengguna men-tag atau me-reply pesan orang yang dimaksud, lalu panggil tool ini lagi."
	}

	// Nomor/@mention dari argumen: wajib anggota grup ini.
	id := b.resolveGroupMemberWallet(ctx, chat, raw)
	if id == "" {
		return "", false, "Target bukan anggota grup ini atau tidak ditemukan. Minta pengguna men-tag atau me-reply pesan orang yang dimaksud, lalu panggil tool ini lagi."
	}
	return id, id == selfID, ""
}

// aiTrustedTarget mengambil target dari reply, lalu mention pertama
// yang bukan bot dan bukan pengirim, di pesan pengguna saat ini.
func (b *bot) aiTrustedTarget(evt *events.Message, info types.MessageInfo) string {
	if evt == nil {
		return ""
	}
	ci := contextInfo(evt.Message)
	if ci == nil {
		return ""
	}
	if p := strings.TrimSpace(ci.GetParticipant()); p != "" {
		return p
	}
	selfPart := guard.UserPart(walletID(info))
	botParts := map[string]bool{}
	for _, p := range b.botUserParts() {
		botParts[p] = true
	}
	for _, m := range ci.GetMentionedJID() {
		u := guard.UserPart(m)
		if u == "" || u == selfPart || botParts[u] {
			continue
		}
		return m
	}
	return ""
}

// resolveGroupMemberWallet memetakan nomor/JID ke ID dompet bila merupakan
// anggota grup; kosong bila tidak ditemukan atau info grup gagal dibaca.
func (b *bot) resolveGroupMemberWallet(ctx context.Context, chat types.JID, raw string) string {
	gctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	members, _, err := b.groupMembers(gctx, chat)
	if err != nil {
		return ""
	}
	m, ok := guard.FindMember(members, []string{guard.UserPart(raw)})
	if !ok {
		return ""
	}
	if m.PhoneNumber != "" {
		return walletIDFromJID(m.PhoneNumber)
	}
	if m.JID != "" {
		return walletIDFromJID(m.JID)
	}
	return ""
}

func stringArg(args map[string]any, key string) string {
	if s, ok := args[key].(string); ok {
		return s
	}
	return ""
}

func mutasiLimitArg(args map[string]any) int {
	n := 0
	switch v := args["jumlah"].(type) {
	case float64:
		n = int(v)
	case int:
		n = v
	case int64:
		n = int(v)
	}
	if n <= 0 {
		return 10
	}
	if n > 20 {
		return 20
	}
	return n
}

// --- data_profil ---

func (b *bot) profileAITool(chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo) ai.Tool {
	return ai.Tool{
		Name:        "data_profil",
		Description: "Ambil profil publik bot (statistik game/judi, gelar, status AFK, peringkat) untuk diri sendiri atau pengguna lain. target kosongkan untuk diri sendiri; untuk orang lain isi nomor/@mention anggota grup ini, atau kata dia bila targetnya dari reply/mention pesan pengguna. Data pribadi (profil AI, pinjaman, misi, item) tidak termasuk di tool ini.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target": map[string]any{
					"type":        "string",
					"description": "Kosong untuk diri sendiri. Untuk orang lain: nomor atau @mention anggota grup, atau dia untuk yang di-reply/di-mention pengguna.",
				},
			},
		},
		PromptRule: "- Jika pengguna bertanya tentang profil/statistik pemain (menang kalah game/judi, gelar, AFK, peringkat pemain tertentu), panggil tool data_profil. Untuk pengguna lain hanya data publik yang sudah tampil di .profile; jangan bocorkan profil AI, pinjaman, misi, atau item orang lain.",
		Run: func(ctx context.Context, args map[string]any) string {
			return b.runProfileAITool(ctx, chat, isGroup, evt, info, args)
		},
	}
}

func (b *bot) runProfileAITool(ctx context.Context, chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo, args map[string]any) string {
	targetID, own, msg := b.aiDataTarget(ctx, chat, isGroup, evt, info, strings.TrimSpace(stringArg(args, "target")))
	if msg != "" {
		return msg
	}
	label := "kamu (pengirim)"
	if !own {
		label = "pengguna " + targetID
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Profil %s:\n", label))

	if b.stats != nil {
		if st, err := b.stats.GetUserStats(targetID); err == nil {
			sb.WriteString(fmt.Sprintf("Game: %d menang / %d kalah\nJudi: %d menang / %d kalah\n", st.GameWin, st.GameLoss, st.BetWin, st.BetLoss))
		} else {
			logx.Warnf("tool data_profil statistik: %v", err)
		}
	}
	if b.shop != nil {
		if items, err := b.shop.GetUserItems(targetID, time.Now().UnixMilli()); err == nil {
			if badge := commands.HighestBadge(items); badge != "" {
				sb.WriteString(fmt.Sprintf("Gelar: %s\n", badge))
			}
		}
	}
	if b.wallet != nil {
		if rank, total, err := b.wallet.WalletRank(targetID); err == nil && total > 0 && rank <= total {
			sb.WriteString(fmt.Sprintf("Peringkat koin: #%d dari %d\n", rank, total))
		}
	}
	if b.afk != nil {
		if reason, since, isAFK := b.findAFK(afkJIDKeys(targetID)); isAFK {
			line := fmt.Sprintf("Status: AFK sejak %s", commands.FormatTimeWIB(since))
			if strings.TrimSpace(reason) != "" {
				line += " (" + reason + ")"
			}
			sb.WriteString(line)
		} else {
			sb.WriteString("Status: Aktif")
		}
	}
	return strings.TrimSpace(sb.String())
}

// --- data_pribadi (hanya pengirim) ---

func (b *bot) personalAITool(info types.MessageInfo) ai.Tool {
	return ai.Tool{
		Name:        "data_pribadi",
		Description: "Ambil data pribadi pengirim sendiri: pinjaman, misi harian, investasi, portofolio aset, atau item toko. jenis wajib diisi. Tool ini tidak punya target dan hanya membaca milik pengirim pesan.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"jenis": map[string]any{
					"type":        "string",
					"enum":        []string{"pinjaman", "misi", "investasi", "portofolio", "toko"},
					"description": "Data pribadi pengirim yang diminta.",
				},
			},
			"required": []string{"jenis"},
		},
		PromptRule: "- Jika pengguna bertanya tentang data miliknya sendiri (pinjaman aktif, progres misi, investasi, portofolio saham/aset, item toko), panggil tool data_pribadi. Data ini hanya untuk pengirim pesan; bila pengguna minta data pribadi orang lain, jawab tidak bisa dan arahkan ke perintah .profile/.pasar yang publik.",
		Run: func(ctx context.Context, args map[string]any) string {
			return b.runPersonalAITool(ctx, info, args)
		},
	}
}

func (b *bot) runPersonalAITool(_ context.Context, info types.MessageInfo, args map[string]any) string {
	selfID := walletID(info)
	switch strings.ToLower(strings.TrimSpace(stringArg(args, "jenis"))) {
	case "pinjaman":
		return b.personalLoanText(selfID)
	case "misi":
		return b.personalMissionText(selfID)
	case "investasi":
		return b.personalInvestmentText(selfID)
	case "portofolio":
		return b.portfolioText(selfID)
	case "toko":
		return b.personalShopText(selfID)
	default:
		return "Jenis data tidak dikenal. Pakai salah satu: pinjaman, misi, investasi, portofolio, toko."
	}
}

func (b *bot) personalLoanText(userID string) string {
	if b.loans == nil {
		return "Data pinjaman belum tersedia."
	}
	loan, ok, err := b.loans.GetLoan(userID)
	if err != nil {
		logx.Warnf("tool data_pribadi pinjaman: %v", err)
		return "Data pinjaman tidak bisa dibaca saat ini."
	}
	if !ok {
		return "Kamu tidak punya pinjaman aktif."
	}
	nowMs := time.Now().UnixMilli()
	// Perkiraan denda hanya untuk tampilan; denda resmi diterapkan
	// ApplyLoanPenalty saat .pinjaman/.bayar dibuka.
	totalDue := loan.TotalDue
	lateNote := ""
	if nowMs > loan.DueAt {
		daysLate := int((nowMs - loan.DueAt) / (24 * 3600 * 1000))
		if daysLate > 10 {
			daysLate = 10
		}
		for d := loan.PenaltyDays; d < daysLate; d++ {
			pen := (totalDue - loan.Paid) * 5 / 100
			if pen < 1 {
				pen = 1
			}
			totalDue += pen
		}
		lateNote = fmt.Sprintf("\nStatus: TELAT %s (perkiraan total tagihan sudah termasuk denda ±5%% per hari telat)", commands.FormatDurationShort(time.Duration(nowMs-loan.DueAt)*time.Millisecond))
	} else {
		lateNote = fmt.Sprintf("\nSisa waktu: %s", commands.FormatDurationShort(time.Duration(loan.DueAt-nowMs)*time.Millisecond))
	}
	return fmt.Sprintf("Pinjaman aktif kamu:\nPokok: %d koin\nTotal tagihan: %d koin\nSudah dibayar: %d koin\nSisa: %d koin\nJatuh tempo: %s%s",
		loan.Principal, totalDue, loan.Paid, totalDue-loan.Paid, commands.FormatTimeWIB(loan.DueAt), lateNote)
}

func (b *bot) personalMissionText(userID string) string {
	if b.missions == nil {
		return "Data misi belum tersedia."
	}
	date := commands.DateWIB(time.Now())
	progress, err := b.missions.GetMissions(userID, date)
	if err != nil {
		logx.Warnf("tool data_pribadi misi: %v", err)
		return "Data misi tidak bisa dibaca saat ini."
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Misi harian kamu (%s WIB):\n", date))
	for _, m := range commands.DailyMissions() {
		p := progress[m.Key]
		cur := p.Progress
		if cur > m.Target {
			cur = m.Target
		}
		status := fmt.Sprintf("%d/%d", cur, m.Target)
		switch {
		case p.Claimed:
			status = "sudah diklaim"
		case cur >= m.Target:
			status = "siap diklaim"
		}
		sb.WriteString(fmt.Sprintf("- %s (+%d koin): %s\n", m.Title, m.Reward, status))
	}
	return strings.TrimSpace(sb.String())
}

func (b *bot) personalInvestmentText(userID string) string {
	if b.investments == nil {
		return "Data investasi belum tersedia."
	}
	inv, ok, err := b.investments.GetInvestment(userID)
	if err != nil {
		logx.Warnf("tool data_pribadi investasi: %v", err)
		return "Data investasi tidak bisa dibaca saat ini."
	}
	if !ok {
		return fmt.Sprintf("Kamu tidak punya investasi aktif. Mulai dengan .invest <jumlah> (minimal %d koin).", commands.MinInvestAmount)
	}
	nowMs := time.Now().UnixMilli()
	status := "Sudah jatuh tempo, bisa dicairkan dengan .tarikinvest."
	if nowMs < inv.MatureAt {
		status = fmt.Sprintf("Belum jatuh tempo, sisa %s.", commands.FormatDurationShort(time.Duration(inv.MatureAt-nowMs)*time.Millisecond))
	}
	return fmt.Sprintf("Investasi aktif kamu:\nModal: %d koin\nEstimasi hasil: +%d koin (total %d koin)\nJatuh tempo: %s\n%s",
		inv.Principal, inv.Profit, inv.Principal+inv.Profit, commands.FormatTimeWIB(inv.MatureAt), status)
}

func (b *bot) personalShopText(userID string) string {
	if b.shop == nil {
		return "Data item toko belum tersedia."
	}
	nowMs := time.Now().UnixMilli()
	items, err := b.shop.GetUserItems(userID, nowMs)
	if err != nil {
		logx.Warnf("tool data_pribadi toko: %v", err)
		return "Data item toko tidak bisa dibaca saat ini."
	}
	if len(items) == 0 {
		return "Kamu belum punya item dari toko. Cek .toko untuk daftar item dan gelar."
	}
	var sb strings.Builder
	sb.WriteString("Item toko milikmu:\n")
	for _, it := range commands.ShopItems() {
		exp, ok := items[it.Code]
		if !ok {
			continue
		}
		if exp == 0 {
			sb.WriteString(fmt.Sprintf("- %s (%s): permanen\n", it.Code, it.Name))
		} else {
			sb.WriteString(fmt.Sprintf("- %s (%s): aktif %s lagi\n", it.Code, it.Name, commands.FormatDurationShort(time.Duration(exp-nowMs)*time.Millisecond)))
		}
	}
	return strings.TrimSpace(sb.String())
}

// portfolioText merangkum kepemilikan aset pengirim pada harga jual sekarang.
func (b *bot) portfolioText(userID string) string {
	if b.market == nil {
		return "Data portofolio belum tersedia."
	}
	now := time.Now()
	b.recordMarketSnapshot(now)
	holdings, err := b.market.GetHoldings(userID)
	if err != nil {
		logx.Warnf("tool portofolio: %v", err)
		return "Data portofolio tidak bisa dibaca saat ini."
	}
	if len(holdings) == 0 {
		return "Portofolio asetmu kosong. Cek harga dengan .pasar."
	}
	units := map[string]int64{}
	cost := map[string]int64{}
	for _, h := range holdings {
		units[h.Asset] = h.Units
		cost[h.Asset] = h.CostBasis
	}
	var sb strings.Builder
	sb.WriteString("Portofolio asetmu:\n")
	var totalVal, totalCost int64
	for _, q := range commands.MarketQuotes(now, b.marketSeeds()) {
		u, ok := units[q.Asset.Code]
		if !ok {
			continue
		}
		val := u * q.SellPrice()
		pnl := val - cost[q.Asset.Code]
		totalVal += val
		totalCost += cost[q.Asset.Code]
		sign := "+"
		if pnl < 0 {
			sign = ""
		}
		sb.WriteString(fmt.Sprintf("- %s: %d unit, nilai %d koin (%s%d)\n", q.Asset.Code, u, val, sign, pnl))
	}
	totalPnl := totalVal - totalCost
	sign := "+"
	if totalPnl < 0 {
		sign = ""
	}
	sb.WriteString(fmt.Sprintf("Total nilai aset: %d koin (%s%d)", totalVal, sign, totalPnl))
	return strings.TrimSpace(sb.String())
}

// --- data_pasar ---

func (b *bot) marketAITool(info types.MessageInfo) ai.Tool {
	return ai.Tool{
		Name:        "data_pasar",
		Description: "Ambil harga pasar aset virtual (ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM) yang berubah tiap 30 menit, portofolio pengirim, atau rekomendasi pengelola keuangan. jenis: harga (semua aset atau satu bila aset diisi), portofolio (milik pengirim), rekomendasi (wajib langganan keuangan aktif; beri aset untuk satu aset saja).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"jenis": map[string]any{
					"type":        "string",
					"enum":        []string{"harga", "portofolio", "rekomendasi"},
					"description": "Jenis data pasar yang diminta.",
				},
				"aset": map[string]any{
					"type":        "string",
					"description": "Kode aset opsional (ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM) untuk harga satu aset atau rekomendasi satu aset.",
				},
			},
			"required": []string{"jenis"},
		},
		PromptRule: "- Jika pengguna bertanya tentang harga aset/pasar, portofolio sahamnya, atau meminta rekomendasi aset, panggil tool data_pasar dan sebut hanya angka dari hasil tool; jangan mengarang harga atau tren. Rekomendasi hanya boleh disampaikan bila tool mengembalikan laporan; bila tool bilang belum berlangganan, sampaikan paket dan harganya apa adanya.",
		Run: func(ctx context.Context, args map[string]any) string {
			return b.runMarketAITool(ctx, info, args)
		},
	}
}

func (b *bot) runMarketAITool(_ context.Context, info types.MessageInfo, args map[string]any) string {
	selfID := walletID(info)
	assetRaw := strings.TrimSpace(stringArg(args, "aset"))
	now := time.Now()
	switch strings.ToLower(strings.TrimSpace(stringArg(args, "jenis"))) {
	case "harga":
		b.recordMarketSnapshot(now)
		var quotes []commands.AssetQuote
		if assetRaw != "" {
			q, ok := commands.QuoteForAsset(assetRaw, now, b.marketSeeds())
			if !ok {
				return "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM."
			}
			quotes = []commands.AssetQuote{q}
		} else {
			quotes = commands.MarketQuotes(now, b.marketSeeds())
		}
		var sb strings.Builder
		sb.WriteString("Harga pasar sekarang (update tiap 30 menit):\n")
		for _, q := range quotes {
			sb.WriteString(fmt.Sprintf("- %s (%s): beli %d / jual %d koin/unit, tren 30 menit %+.1f%%\n",
				q.Asset.Code, q.Asset.Name, q.BuyPrice(), q.SellPrice(), percentOf(q.Price, q.PrevPrice)))
		}
		sb.WriteString(fmt.Sprintf("Update harga berikutnya: %s lagi", commands.FormatDurationShort(commands.NextMarketUpdate(now))))
		return strings.TrimSpace(sb.String())
	case "portofolio":
		return b.portfolioText(selfID)
	case "rekomendasi":
		sub, active := b.financeSubActive(selfID)
		if !active {
			return "Rekomendasi pengelola keuangan adalah fitur langganan berbayar koin:\n" + financeTierLines() + "\nAktifkan dengan .keuangan langganan <dasar|ahli|sultan>."
		}
		return b.financeRecommendationText(selfID, sub, assetRaw)
	default:
		return "Jenis data tidak dikenal. Pakai salah satu: harga, portofolio, rekomendasi."
	}
}

func percentOf(now, before int64) float64 {
	if before <= 0 {
		return 0
	}
	return float64(now-before) * 100 / float64(before)
}

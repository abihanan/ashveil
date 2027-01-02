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

// Tool data_ekonomi untuk AI: hanya-baca, tanpa SQL dari model. Target
// selain diri sendiri hanya boleh anggota grup ini dan wajib berasal dari
// reply/mention pesan pengguna atau nomor yang terverifikasi sebagai
// anggota grup; di chat pribadi target selalu diri sendiri.
func (b *bot) economyAITools(chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo) []ai.Tool {
	if b.wallet == nil {
		return nil
	}
	return []ai.Tool{{
		Name:        "data_ekonomi",
		Description: "Ambil data ekonomi bot (saldo, bank/tabungan, peringkat, mutasi) untuk dijawab ke pengguna. jenis wajib diisi: saldo, bank, peringkat, atau mutasi. target kosongkan untuk diri sendiri; untuk pengguna lain isi nomor/@mention anggota grup ini, atau kata dia bila targetnya dari reply/mention pesan pengguna. Mutasi hanya untuk pengirim sendiri.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"jenis": map[string]any{
					"type":        "string",
					"enum":        []string{"saldo", "bank", "peringkat", "mutasi"},
					"description": "Jenis data yang diminta pengguna.",
				},
				"target": map[string]any{
					"type":        "string",
					"description": "Kosong untuk diri sendiri. Untuk orang lain: nomor atau @mention anggota grup, atau dia untuk yang di-reply/di-mention pengguna.",
				},
				"jumlah": map[string]any{
					"type":        "integer",
					"description": "Khusus mutasi: jumlah entri yang diminta (default 10, maks 20).",
				},
			},
			"required": []string{"jenis"},
		},
		PromptRule: "- Jika pengguna bertanya tentang ekonomi (saldo, bank/tabungan, peringkat, mutasi), panggil tool data_ekonomi dulu dan sebut hanya angka dari hasil tool; jangan mengarang angka. Mutasi hanya boleh untuk pengirim sendiri. Untuk pengguna lain, target hanya boleh dari nomor anggota grup ini atau pesan yang di-reply/di-mention pengguna; bila hasil tool bilang target tidak jelas, minta pengguna men-tag atau me-reply orangnya.",
		Run: func(ctx context.Context, args map[string]any) string {
			return b.runEconomyAITool(ctx, chat, isGroup, evt, info, args)
		},
	}}
}

func (b *bot) runEconomyAITool(ctx context.Context, chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo, args map[string]any) string {
	jenis := strings.ToLower(strings.TrimSpace(stringArg(args, "jenis")))
	targetRaw := strings.TrimSpace(stringArg(args, "target"))
	switch jenis {
	case "saldo", "bank", "peringkat", "mutasi":
	default:
		return "Jenis data tidak dikenal. Pakai salah satu: saldo, bank, peringkat, mutasi."
	}

	if jenis == "peringkat" {
		top, err := b.wallet.TopWallets(10)
		if err != nil {
			logx.Warnf("tool data_ekonomi peringkat: %v", err)
			return "Data peringkat tidak bisa dibaca saat ini."
		}
		if len(top) == 0 {
			return "Belum ada yang punya koin."
		}
		var sb strings.Builder
		sb.WriteString("Peringkat koin teratas:\n")
		for i, w := range top {
			sb.WriteString(fmt.Sprintf("%d. %s - %d koin\n", i+1, w.UserID, w.Coins))
		}
		return strings.TrimSpace(sb.String())
	}

	targetID, own, msg := b.economyAITarget(ctx, chat, isGroup, evt, info, targetRaw)
	if msg != "" {
		return msg
	}

	coins, err := b.wallet.Wallet(targetID)
	if err != nil {
		logx.Warnf("tool data_ekonomi saldo: %v", err)
		return "Data ekonomi tidak bisa dibaca saat ini."
	}
	bankAmt, err := b.wallet.Bank(targetID)
	if err != nil {
		logx.Warnf("tool data_ekonomi bank: %v", err)
		return "Data ekonomi tidak bisa dibaca saat ini."
	}

	label := "kamu (pengirim)"
	if !own {
		label = "pengguna " + targetID
	}

	switch jenis {
	case "bank":
		return fmt.Sprintf("Data bank %s:\nDompet: %d koin\nTabungan: %d koin\nTotal: %d koin", label, coins, bankAmt, coins+bankAmt)
	case "mutasi":
		if !own {
			return "Mutasi hanya bisa dilihat pemiliknya sendiri. Untuk melihat mutasimu sendiri, panggil tool ini lagi tanpa target."
		}
		entries, err := b.wallet.Ledger(targetID, mutasiLimitArg(args))
		if err != nil {
			logx.Warnf("tool data_ekonomi mutasi: %v", err)
			return "Data mutasi tidak bisa dibaca saat ini."
		}
		if len(entries) == 0 {
			return "Belum ada mutasi koin untuk kamu."
		}
		var sb strings.Builder
		sb.WriteString("Mutasi koin kamu:\n")
		for _, e := range entries {
			sign := "+"
			amt := e.Amount
			if amt < 0 {
				sign = "-"
				amt = -amt
			}
			sb.WriteString(fmt.Sprintf("- %s | %s | %s%d koin\n", commands.FormatTimeWIB(e.CreatedAt), e.Source, sign, amt))
		}
		return strings.TrimSpace(sb.String())
	default: // saldo
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Data ekonomi %s:\n", label))
		sb.WriteString(fmt.Sprintf("Dompet: %d koin\nTabungan: %d koin\nTotal: %d koin\n", coins, bankAmt, coins+bankAmt))
		if rank, total, rerr := b.wallet.WalletRank(targetID); rerr == nil && total > 0 && rank <= total {
			sb.WriteString(fmt.Sprintf("Peringkat: #%d dari %d\n", rank, total))
		}
		if b.stats != nil {
			if st, serr := b.stats.GetUserStats(targetID); serr == nil {
				sb.WriteString(fmt.Sprintf("Game: %d menang / %d kalah\nJudi: %d menang / %d kalah", st.GameWin, st.GameLoss, st.BetWin, st.BetLoss))
			}
		}
		return strings.TrimSpace(sb.String())
	}
}

// economyAITarget menentukan ID dompet dari argumen target AI. Target dari
// reply/mention pesan pengguna dipercaya sebagai anggota grup; nomor dari
// argumen AI harus terverifikasi ada di daftar anggota grup.
func (b *bot) economyAITarget(ctx context.Context, chat types.JID, isGroup bool, evt *events.Message, info types.MessageInfo, raw string) (targetID string, own bool, errMsg string) {
	selfID := walletID(info)
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" || lower == "saya" || lower == "aku" || lower == "gue" || lower == "sendiri" || lower == "pengirim" || lower == "user" || lower == "pengguna" {
		return selfID, true, ""
	}
	if guard.UserPart(raw) == guard.UserPart(selfID) && guard.UserPart(raw) != "" {
		return selfID, true, ""
	}
	if !isGroup {
		return "", false, "Di chat pribadi data ekonomi hanya bisa untuk diri sendiri. Panggil tool ini lagi tanpa target."
	}

	targetIsPronoun := lower == "dia" || lower == "orang itu" || lower == "member itu" || lower == "user itu" || lower == "target" || lower == "nya"
	numPart := guard.UserPart(raw)
	if targetIsPronoun || numPart == "" {
		// Nama bebas tidak bisa dipetakan dari daftar anggota (tidak ada
		// nama tampilan), jadi hanya reply/mention pesan ini yang dipakai.
		if trusted := b.economyAITrustedTarget(evt, info); trusted != "" {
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

// economyAITrustedTarget mengambil target dari reply, lalu mention pertama
// yang bukan bot dan bukan pengirim, di pesan pengguna saat ini.
func (b *bot) economyAITrustedTarget(evt *events.Message, info types.MessageInfo) string {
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

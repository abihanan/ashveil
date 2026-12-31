package bot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

func (b *bot) checkOverdueBlock(ctx context.Context, evt *events.Message, chat types.JID, info types.MessageInfo) (bool, error) {
	id := walletID(info)
	nowMs := time.Now().UnixMilli()
	loan, ok, added, err := b.loans.ApplyLoanPenalty(id, nowMs)
	if err != nil {
		logx.Warnf("cek denda pinjaman: %v", err)
		return false, nil
	}
	if !ok || nowMs <= loan.DueAt {
		return false, nil
	}
	sisa := loan.TotalDue - loan.Paid
	extra := ""
	if added > 0 {
		extra = fmt.Sprintf(" (+denda telat %d koin)", added)
	}
	return true, b.replyText(ctx, chat, evt, fmt.Sprintf(
		"⚠️ Pinjaman kamu sebesar %d koin%s sudah melewati jatuh tempo (%s).\nLunasi dulu dengan .bayar sebelum memakai fitur ini.",
		sisa, extra, commands.FormatTimeWIB(loan.DueAt),
	))
}

func (b *bot) autoCollectNotice(userID string, earned int64) string {
	if earned <= 0 {
		return ""
	}
	col, rem, err := b.loans.CollectOverdueLoan(userID, earned, time.Now().UnixMilli())
	if err != nil {
		logx.Warnf("potong pinjaman telat: %v", err)
		return ""
	}
	if col <= 0 {
		return ""
	}
	if rem == 0 {
		return fmt.Sprintf("\n💸 Otomatis potong %d koin untuk melunasi pinjaman telat!", col)
	}
	return fmt.Sprintf("\n💸 Otomatis potong %d koin untuk cicil pinjaman telat (sisa tagihan: %d koin).", col, rem)
}

func (b *bot) flushOverdueLoans() {
	if !b.wa.IsConnected() {
		return
	}
	nowMs := time.Now().UnixMilli()
	due, err := b.loans.DueLoans(nowMs)
	if err != nil {
		logx.Errorf("ambil pinjaman jatuh tempo: %v", err)
		return
	}
	for _, l := range due {
		updated, ok, _, err := b.loans.ApplyLoanPenalty(l.UserID, nowMs)
		if err != nil {
			logx.Errorf("denda pinjaman jatuh tempo: %v", err)
			continue
		}
		if !ok {
			continue
		}
		jid, err := types.ParseJID(l.ChatJID)
		if err != nil {
			logx.Errorf("JID pinjaman tidak valid: %v", err)
			if err := b.loans.MarkLoanReminded(l.UserID, nowMs); err != nil {
				logx.Errorf("tandai pengingat pinjaman: %v", err)
			}
			continue
		}
		sisa := updated.TotalDue - updated.Paid
		mention := guard.UserPart(l.UserID)
		text := fmt.Sprintf("⏰ *Pengingat Pinjaman*\nTagihan sebesar %d koin sudah melewati jatuh tempo (%s). Ketik .bayar untuk melunasi.", sisa, commands.FormatTimeWIB(updated.DueAt))
		var msg *waE2E.Message
		if jid.Server == types.GroupServer && mention != "" {
			text = fmt.Sprintf("⏰ *Pengingat Pinjaman* @%s\nTagihan sebesar %d koin sudah melewati jatuh tempo (%s). Ketik .bayar untuk melunasi.", mention, sisa, commands.FormatTimeWIB(updated.DueAt))
			msg = &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					Text:        proto.String(text),
					ContextInfo: &waE2E.ContextInfo{MentionedJID: []string{l.UserID}},
				},
			}
		} else {
			msg = &waE2E.Message{Conversation: proto.String(text)}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = b.wa.SendMessage(ctx, jid, msg)
		cancel()
		if err != nil {
			logx.Errorf("kirim pengingat pinjaman: %v", err)
			continue
		}
		if err := b.loans.MarkLoanReminded(l.UserID, nowMs); err != nil {
			logx.Errorf("tandai pengingat pinjaman: %v", err)
		} else {
			logx.Successf("pengingat pinjaman terkirim chat=%s", chatKind(jid.Server == types.GroupServer, jid))
		}
	}
}

func (b *bot) loanVerifyMgr() *commands.LoanVerifyManager {
	if b.loanVerify == nil {
		b.loanVerify = commands.NewLoanVerifyManager()
	}
	return b.loanVerify
}

func (b *bot) handlePinjam(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	fields := strings.Fields(args)
	if len(fields) == 0 {
		pool, _ := b.wallet.BotPool()
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"Pakai: .pinjam <jumlah> [tenggat]\nContoh: .pinjam 100 1h (tenggat: 1j–7h, mis. 12j, 1h, 3h, 7h; default 1 hari)\nBunga: %d%% | Memakai verifikasi 2 langkah\n🏦 Kas pinjaman bot saat ini: %d koin",
			commands.LoanInterestPercent, pool,
		))
	}
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}

	id := walletID(info)
	mgr := b.loanVerifyMgr()
	sub := strings.ToLower(fields[0])
	switch sub {
	case "batal", "cancel":
		if mgr.CancelPending(id) {
			return b.replyText(ctx, chat, evt, "Pengajuan pinjaman dibatalkan.")
		}
		return b.replyText(ctx, chat, evt, "Tidak ada pengajuan pinjaman yang menunggu verifikasi.")
	case "konfirmasi", "verifikasi", "otp", "ok", "confirm":
		if len(fields) < 2 {
			return b.replyText(ctx, chat, evt, "Pakai: .pinjam konfirmasi <kode>")
		}
		p, errMsg, ok := mgr.VerifyPending(id, fields[1])
		if !ok {
			return b.replyText(ctx, chat, evt, errMsg)
		}
		now := time.Now()
		nowMs := now.UnixMilli()
		dueMs := now.Add(p.Tenor).UnixMilli()
		bal, err := b.loans.BorrowCoins(id, p.Amount, p.TotalDue, nowMs, dueMs)
		if err != nil {
			switch {
			case errors.Is(err, db.ErrLoanActive):
				return b.replyText(ctx, chat, evt, "Kamu masih punya pinjaman aktif. Lunasi dulu dengan .bayar (cek detail: .pinjaman).")
			case errors.Is(err, db.ErrPoolInsufficient):
				pool, _ := b.wallet.BotPool()
				return b.replyText(ctx, chat, evt, fmt.Sprintf("Kas pinjaman bot belum cukup. Kas tersedia: %d koin.", pool))
			default:
				return err
			}
		}
		if err := b.loans.SetLoanChatJID(id, chat.ToNonAD().String()); err != nil {
			logx.Warnf("simpan chat pinjaman: %v", err)
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"💸 Pinjaman disetujui!\n• Pokok: %d koin\n• Bunga (%d%%): %d koin\n• Total bayar: %d koin\n• Tenggat (%s): %s\n🪙 Saldo kamu: %d koin",
			p.Amount, commands.LoanInterestPercent, p.TotalDue-p.Amount, p.TotalDue, p.TenorLabel, commands.FormatTimeWIB(dueMs), bal,
		))
	}

	amount, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || amount <= 0 {
		return b.replyText(ctx, chat, evt, "Jumlah pinjaman harus angka positif.")
	}
	tenorRaw := ""
	if len(fields) > 1 {
		tenorRaw = fields[1]
	}
	tenor, tenorLabel, ok := commands.ParseLoanTenor(tenorRaw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Tenggat tidak valid. Pilih antara 1 jam sampai 7 hari (mis. 12j, 1h, 3h, 7h).")
	}

	if _, hasLoan, err := b.loans.GetLoan(id); err != nil {
		return err
	} else if hasLoan {
		return b.replyText(ctx, chat, evt, "Kamu masih punya pinjaman aktif. Lunasi dulu dengan .bayar (cek detail: .pinjaman).")
	}
	pool, err := b.wallet.BotPool()
	if err != nil {
		return err
	}
	if pool < amount {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kas pinjaman bot belum cukup. Kas tersedia: %d koin.", pool))
	}

	interest, totalDue := commands.CalculateLoan(amount)
	pending := mgr.CreatePending(id, amount, totalDue, tenor, tenorLabel)

	summary := fmt.Sprintf(
		"🔐 *Verifikasi 2 Langkah Pinjaman*\n• Pokok: %d koin\n• Bunga (%d%%): %d koin\n• Total bayar: %d koin\n• Tenggat: %s\n• Kode verifikasi: *%s* (berlaku 2 menit)\n\nKetik `.pinjam konfirmasi %s` untuk mencairkan, atau `.pinjam batal` untuk membatalkan.",
		amount, commands.LoanInterestPercent, interest, totalDue, tenorLabel, pending.Code, pending.Code,
	)

	if chat.Server == types.GroupServer && b.wa != nil && !info.Sender.IsEmpty() {
		dm := fmt.Sprintf(
			"🔐 *Kode Verifikasi Pinjaman*\nPokok: %d koin (total bayar %d koin, tenggat %s)\nKode: *%s* (berlaku 2 menit)\n\nKetik `.pinjam konfirmasi %s` di grup untuk mencairkan.",
			amount, totalDue, tenorLabel, pending.Code, pending.Code,
		)
		if err := b.sendText(ctx, info.Sender.ToNonAD(), dm); err == nil {
			return b.replyText(ctx, chat, evt, fmt.Sprintf(
				"🔐 Kode verifikasi 2 langkah untuk pinjaman %d koin (total bayar %d koin, tenggat %s) sudah dikirim ke chat pribadi kamu (berlaku 2 menit).\nKetik `.pinjam konfirmasi <kode>` di sini untuk mencairkan, atau `.pinjam batal` untuk membatalkan.",
				amount, totalDue, tenorLabel,
			))
		}
	}
	return b.replyText(ctx, chat, evt, summary)
}

func (b *bot) handleBayar(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	raw := strings.TrimSpace(strings.ToLower(args))
	var amount int64
	if raw != "" && raw != "lunas" && raw != "all" && raw != "semua" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return b.replyText(ctx, chat, evt, "Pakai: .bayar [jumlah] (kosongkan untuk lunasi semua).")
		}
		amount = n
	}

	id := walletID(info)
	if _, _, _, err := b.loans.ApplyLoanPenalty(id, time.Now().UnixMilli()); err != nil {
		logx.Warnf("denda pinjaman sebelum bayar: %v", err)
	}
	paidNow, rem, bal, err := b.loans.RepayLoan(id, amount)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrLoanNotFound):
			return b.replyText(ctx, chat, evt, "Kamu tidak punya pinjaman aktif.")
		case errors.Is(err, db.ErrInsufficient):
			coins, _ := b.wallet.Wallet(id)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin.", coins))
		default:
			return err
		}
	}

	if rem == 0 {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("✅ Pinjaman lunas! Dibayar %d koin.\n🪙 Saldo sekarang: %d koin", paidNow, bal))
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("💵 Cicilan diterima: %d koin.\n• Sisa tagihan: %d koin\n🪙 Saldo sekarang: %d koin", paidNow, rem, bal))
}

func (b *bot) handlePinjaman(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	pool, err := b.wallet.BotPool()
	if err != nil {
		return err
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🏦 Kas pinjaman bot: %d koin\n", pool))

	nowMs := time.Now().UnixMilli()
	loan, ok, _, err := b.loans.ApplyLoanPenalty(walletID(info), nowMs)
	if err != nil {
		return err
	}
	if !ok {
		sb.WriteString("Kamu tidak punya pinjaman aktif. Ketik .pinjam <jumlah> [tenggat] untuk meminjam.")
		return b.replyText(ctx, chat, evt, sb.String())
	}

	sisa := loan.TotalDue - loan.Paid
	status := fmt.Sprintf("sisa %s", commands.FormatDurationShort(time.Duration(loan.DueAt-nowMs)*time.Millisecond))
	if nowMs > loan.DueAt {
		status = fmt.Sprintf("⚠️ TELAT %s", commands.FormatDurationShort(time.Duration(nowMs-loan.DueAt)*time.Millisecond))
		if loan.PenaltyDays > 0 {
			status += fmt.Sprintf(", denda %dx5%%", loan.PenaltyDays)
		}
	}
	sb.WriteString(fmt.Sprintf(
		"\n📋 Pinjaman aktif kamu:\n• Pokok: %d koin\n• Total tagihan: %d koin\n• Sudah dibayar: %d koin\n• Sisa: %d koin\n• Jatuh tempo: %s (%s)",
		loan.Principal, loan.TotalDue, loan.Paid, sisa, commands.FormatTimeWIB(loan.DueAt), status,
	))
	return b.replyText(ctx, chat, evt, sb.String())
}

func (b *bot) handleInvest(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	id := walletID(info)
	fields := strings.Fields(args)
	if len(fields) == 0 {
		pool, _ := b.wallet.BotPool()
		bal, _ := b.wallet.Wallet(id)
		maxAmt := commands.MaxInvestAmount(bal)
		inv, ok, err := b.investments.GetInvestment(id)
		if err != nil {
			return err
		}
		if ok {
			nowMs := time.Now().UnixMilli()
			status := "✅ Sudah jatuh tempo! Ketik .tarikinvest untuk cairkan pokok + bagi hasil."
			if nowMs < inv.MatureAt {
				sisa := commands.FormatDurationShort(time.Duration(inv.MatureAt-nowMs) * time.Millisecond)
				status = fmt.Sprintf("⏳ Sisa %s (tarik cepat lewat .tarikinvest akan menghanguskan bagi hasil).", sisa)
			}
			return b.replyText(ctx, chat, evt, fmt.Sprintf(
				"📈 Investasi aktif kamu:\n• Modal: %d koin\n• Estimasi hasil: +%d koin (total %d koin)\n• Jatuh tempo: %s\n%s\n🏦 Kas bot saat ini: %d koin",
				inv.Principal, inv.Profit, inv.Principal+inv.Profit, commands.FormatTimeWIB(inv.MatureAt), status, pool,
			))
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf(
			"📈 *Investasi Kas Bot*\nModalmu ikut diputar di kas pinjaman bot.\nPakai: .invest <jumlah> [tenggat]\n• Min: %d koin | Maks: %d%% saldo (%d koin)\n• Tenor & hasil: <24j (+2%%), 1-2h (+4%%), 3-6h (+7%%), 7h (+10%%)\n• Contoh: .invest 200 3h\n🏦 Kas bot saat ini: %d koin",
			commands.MinInvestAmount, commands.InvestMaxPercent, maxAmt, pool,
		))
	}

	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	amount, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || amount < commands.MinInvestAmount {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Minimal investasi adalah %d koin.", commands.MinInvestAmount))
	}
	bal, err := b.wallet.Wallet(id)
	if err != nil {
		return err
	}
	maxAmt := commands.MaxInvestAmount(bal)
	if amount > maxAmt {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Batas investasi maksimal %d%% dari saldo kamu (%d koin). Saldo: %d koin.", commands.InvestMaxPercent, maxAmt, bal))
	}

	tenorRaw := ""
	if len(fields) > 1 {
		tenorRaw = fields[1]
	}
	tenor, tenorLabel, ok := commands.ParseLoanTenor(tenorRaw)
	if !ok {
		return b.replyText(ctx, chat, evt, "Tenggat tidak valid. Pilih antara 1 jam sampai 7 hari (mis. 12j, 1h, 3h, 7h).")
	}

	rate, profit := commands.CalculateInvestment(amount, tenor)
	now := time.Now()
	matureMs := now.Add(tenor).UnixMilli()
	newBal, err := b.investments.CreateInvestment(id, amount, profit, now.UnixMilli(), matureMs)
	if err != nil {
		switch {
		case errors.Is(err, db.ErrInvestActive):
			return b.replyText(ctx, chat, evt, "Kamu masih punya investasi aktif. Ketik .invest untuk cek atau .tarikinvest untuk mencairkan.")
		case errors.Is(err, db.ErrInsufficient):
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo kamu tidak cukup. Saldo sekarang: %d koin.", bal))
		default:
			return err
		}
	}

	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"📈 Investasi berhasil!\n• Modal: %d koin (masuk ke kas bot)\n• Tenor: %s (+%d%%)\n• Estimasi hasil: +%d koin (total %d koin)\n• Jatuh tempo: %s\n🪙 Sisa saldo: %d koin",
		amount, tenorLabel, rate, profit, amount+profit, commands.FormatTimeWIB(matureMs), newBal,
	))
}

func (b *bot) handleWithdrawInvest(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	id := walletID(info)
	principal, profit, newBal, matured, err := b.investments.WithdrawInvestment(id, time.Now().UnixMilli())
	if err != nil {
		switch {
		case errors.Is(err, db.ErrInvestNotFound):
			return b.replyText(ctx, chat, evt, "Kamu tidak punya investasi aktif.")
		case errors.Is(err, db.ErrPoolInsufficient):
			pool, _ := b.wallet.BotPool()
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Kas bot sedang diputar oleh peminjam (tersedia %d koin). Coba lagi setelah ada yang melunasi pinjaman.", pool))
		default:
			return err
		}
	}
	if matured {
		note := b.autoCollectNotice(id, principal+profit)
		if note != "" {
			newBal, _ = b.wallet.Wallet(id)
		}
		return b.replyText(ctx, chat, evt, fmt.Sprintf("🎉 Investasi cair!\n• Pokok: %d koin\n• Bagi hasil: +%d koin%s\n🪙 Saldo sekarang: %d koin", principal, profit, note, newBal))
	}
	note := b.autoCollectNotice(id, principal)
	if note != "" {
		newBal, _ = b.wallet.Wallet(id)
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("💸 Investasi ditarik lebih awal (bagi hasil hangus).\n• Pokok dikembalikan: %d koin%s\n🪙 Saldo sekarang: %d koin", principal, note, newBal))
}

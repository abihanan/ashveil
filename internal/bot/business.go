package bot

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/db"
)

func (b *bot) handleUsaha(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	fields := strings.Fields(args)
	if len(fields) > 0 {
		switch strings.ToLower(fields[0]) {
		case "beli", "buka", "tambah", "buy":
			rest := ""
			if len(fields) > 1 {
				rest = fields[1]
			}
			return b.handleBeliUsaha(&cmdRequest{ctx: ctx, evt: evt, chat: chat, args: rest, info: info})
		case "klaim", "panen", "ambil", "claim":
			return b.handleClaimUsaha(r)
		}
	}

	id := walletID(info)
	nowMs := time.Now().UnixMilli()
	bal, _ := b.wallet.Wallet(id)
	owned, err := b.businesses.GetBusinesses(id)
	if err != nil {
		return err
	}
	ownedMap := make(map[string]db.UserBusiness, len(owned))
	for _, u := range owned {
		ownedMap[u.Code] = u
	}

	var sb strings.Builder
	sb.WriteString("🏢 *Usaha & Bisnis Nyata*\n")
	var readyTotal int64
	for _, spec := range commands.Businesses() {
		u, has := ownedMap[spec.Code]
		status := ""
		if has {
			hrs := (nowMs - u.LastClaimedAt) / (3600 * 1000)
			if hrs > commands.MaxBusinessHours {
				hrs = commands.MaxBusinessHours
			}
			if hrs < 0 {
				hrs = 0
			}
			earned := hrs * spec.IncomePerHour * int64(u.Units)
			readyTotal += earned
			status = fmt.Sprintf(" ✅ (%d/%d unit | siap panen: %d koin)", u.Units, commands.MaxBusinessUnits, earned)
		}
		sb.WriteString(fmt.Sprintf("• *%s* (%s)\n  Modal: %d koin | Hasil: %d/jam%s\n", spec.Code, spec.Name, spec.Price, spec.IncomePerHour, status))
	}
	sb.WriteString(fmt.Sprintf("\n💰 Total siap panen: %d koin (akumulasi maks. %d jam)\n🪙 Saldo: %d koin\nPakai: .usaha beli <kode> | .usaha klaim", readyTotal, commands.MaxBusinessHours, bal))
	return b.replyText(ctx, chat, evt, sb.String())
}

func (b *bot) handleBeliUsaha(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if blocked, err := b.checkOverdueBlock(ctx, evt, chat, info); blocked {
		return err
	}
	code := strings.TrimSpace(args)
	if code == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .usaha beli <kode> (contoh: .usaha beli warung atau .usaha beli sawit).")
	}
	spec, ok := commands.FindBusiness(code)
	if !ok {
		return b.replyText(ctx, chat, evt, "Kode usaha tidak ditemukan. Cek daftar usaha lewat .usaha.")
	}
	id := walletID(info)
	units, newBal, err := b.businesses.BuyBusiness(id, spec.Code, spec.Price, commands.MaxBusinessUnits, time.Now().UnixMilli())
	if err != nil {
		switch {
		case errors.Is(err, db.ErrBusinessMaxed):
			return b.replyText(ctx, chat, evt, fmt.Sprintf("%s kamu sudah mencapai batas maksimal (%d unit).", spec.Name, commands.MaxBusinessUnits))
		case errors.Is(err, db.ErrInsufficient):
			bal, _ := b.wallet.Wallet(id)
			return b.replyText(ctx, chat, evt, fmt.Sprintf("Saldo tidak cukup untuk membeli %s (butuh %d koin, saldo %d koin).", spec.Name, spec.Price, bal))
		default:
			return err
		}
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"🎉 Berhasil membeli %s (%d koin)!\n• Total unit: %d/%d (%d koin/jam)\n🪙 Sisa saldo: %d koin",
		spec.Name, spec.Price, units, commands.MaxBusinessUnits, spec.IncomePerHour*int64(units), newBal,
	))
}

func (b *bot) handleClaimUsaha(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	id := walletID(info)
	total, newBal, details, err := b.businesses.ClaimBusinesses(id, time.Now().UnixMilli(), commands.BusinessIncomeMap(), commands.MaxBusinessHours)
	if err != nil {
		return err
	}
	if total <= 0 {
		return b.replyText(ctx, chat, evt, "Belum ada hasil usaha yang bisa dipanen (minimal tunggu 1 jam sejak beli/panen terakhir).")
	}
	var lines []string
	for _, d := range details {
		name := d.Code
		if spec, ok := commands.FindBusiness(d.Code); ok {
			name = spec.Name
		}
		lines = append(lines, fmt.Sprintf("• %s (%d unit, %d jam): +%d koin", name, d.Units, d.Hours, d.Earned))
	}
	note := b.autoCollectNotice(id, total)
	if note != "" {
		newBal, _ = b.wallet.Wallet(id)
	}
	if taxedBal, taxNote := b.applyWealthTaxNotice(id); taxNote != "" {
		newBal = taxedBal
		note += taxNote
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf(
		"🌾 *Panen Usaha (+%d koin)*\n%s%s\n🪙 Saldo sekarang: %d koin",
		total, strings.Join(lines, "\n"), note, newBal,
	))
}

package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"

	"ashveil/internal/commands"
	"ashveil/internal/db"
	"ashveil/internal/guard"
	"ashveil/internal/logx"
)

// recordMarketSnapshot menyimpan harga bucket sekarang sekali per bucket.
// Dipanggil loop pasar dan on-demand dari handler pasar/tool AI.
func (b *bot) recordMarketSnapshot(now time.Time) {
	if b.priceHistory == nil || b.market == nil {
		return
	}
	bucket := commands.MarketBucket(now)
	b.marketMu.Lock()
	if bucket == b.lastMarketBucket {
		b.marketMu.Unlock()
		return
	}
	b.lastMarketBucket = bucket
	b.marketMu.Unlock()

	quotes := commands.MarketQuotes(now, b.marketSeeds())
	points := make([]db.PricePoint, 0, len(quotes))
	for _, q := range quotes {
		points = append(points, db.PricePoint{Asset: q.Asset.Code, Bucket: bucket, Price: q.Price})
	}
	if err := b.priceHistory.RecordPrices(points); err != nil {
		logx.Errorf("simpan snapshot harga: %v", err)
		return
	}
	// Pangkas riwayat sekali sehari supaya tabel tidak tumbuh tanpa batas.
	if bucket%48 == 0 {
		if err := b.priceHistory.PrunePriceHistory(bucket - 48*90); err != nil {
			logx.Errorf("pangkas riwayat harga: %v", err)
		}
	}
}

// flushMarketWatch mencatat snapshot lalu memeriksa alert harga pada
// bucket baru; alert yang terpicu dikirim sekali ke chat pembuatnya.
func (b *bot) flushMarketWatch() {
	now := time.Now()
	b.recordMarketSnapshot(now)
	if b.priceAlerts == nil || b.market == nil || !b.wa.IsConnected() {
		return
	}
	// Alert diperiksa tiap tick (bukan hanya saat bucket berganti)
	// agar alert yang dibuat di tengah bucket tetap terpicu tepat waktu.
	alerts, err := b.priceAlerts.ActivePriceAlerts()
	if err != nil {
		logx.Errorf("ambil alert harga: %v", err)
		return
	}
	if len(alerts) == 0 {
		return
	}
	prices := map[string]int64{}
	for _, q := range commands.MarketQuotes(now, b.marketSeeds()) {
		prices[q.Asset.Code] = q.Price
	}
	for _, a := range alerts {
		price, ok := prices[a.Asset]
		if !ok {
			continue
		}
		triggered := (a.Direction == "atas" && price >= a.TargetPrice) ||
			(a.Direction == "bawah" && price <= a.TargetPrice)
		if !triggered {
			continue
		}
		jid, err := types.ParseJID(a.ChatJID)
		if err != nil {
			logx.Errorf("JID alert harga tidak valid: %v", err)
			continue
		}
		text := fmt.Sprintf("🔔 Alert harga %s terpicu: sekarang %d koin (target %s %d koin).", a.Asset, price, a.Direction, a.TargetPrice)
		if err := b.sendText(context.Background(), jid, text); err != nil {
			logx.Errorf("kirim alert harga: %v", err)
			continue
		}
		if err := b.priceAlerts.MarkPriceAlertFired(a.ID, now.UnixMilli()); err != nil {
			logx.Errorf("tandai alert harga: %v", err)
		}
	}
}

const maxPriceAlertsPerUser = 10

// alertChatJID memilih tujuan pesan alert: chat pribadi pembuatnya bila
// ID dompetnya nomor telepon, selain itu chat asal pesan.
func alertChatJID(chat types.JID, info types.MessageInfo) string {
	if uid := walletID(info); uid != "" && guard.UserPart(uid) == uid {
		return types.NewJID(uid, types.DefaultUserServer).String()
	}
	return chat.ToNonAD().String()
}

func (b *bot) handleAlert(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if b.priceAlerts == nil {
		return b.replyText(ctx, chat, evt, "Fitur alert harga belum tersedia.")
	}
	fields := strings.Fields(args)
	if len(fields) != 3 {
		return b.replyText(ctx, chat, evt, "Pakai: .alert <aset> <atas|bawah> <harga> (mis. .alert GOLD atas 700). Cek .pasar untuk harga sekarang.")
	}
	q, ok := commands.QuoteForAsset(fields[0], time.Now(), b.marketSeeds())
	if !ok {
		return b.replyText(ctx, chat, evt, "Aset tidak dikenal. Pilihan: ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM (cek .pasar).")
	}
	dir := strings.ToLower(fields[1])
	switch dir {
	case "atas", "diatas", "di atas", ">=":
		dir = "atas"
	case "bawah", "dibawah", "di bawah", "<=":
		dir = "bawah"
	default:
		return b.replyText(ctx, chat, evt, "Arah harus 'atas' atau 'bawah'. Pakai: .alert <aset> <atas|bawah> <harga>")
	}
	target, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || target <= 0 {
		return b.replyText(ctx, chat, evt, "Harga target harus angka positif.")
	}
	// Target yang sudah terpenuhi harga sekarang ditolak, bukan diam-diam
	// menunggu bucket berikutnya yang mungkin sudah berubah arah.
	if (dir == "atas" && q.Price >= target) || (dir == "bawah" && q.Price <= target) {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Harga %s sekarang %d koin sudah melewati target %s %d koin. Buat target lain, atau cek harga terbaru dengan .pasar.", q.Asset.Code, q.Price, dir, target))
	}
	id := walletID(info)
	count, err := b.priceAlerts.CountActivePriceAlerts(id)
	if err != nil {
		return err
	}
	if count >= maxPriceAlertsPerUser {
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Kamu sudah punya %d alert aktif (maksimal). Hapus dengan .hapusalert <id> (lihat .alerts).", maxPriceAlertsPerUser))
	}
	b.recordMarketSnapshot(time.Now())
	a, err := b.priceAlerts.CreatePriceAlert(id, alertChatJID(chat, info), q.Asset.Code, dir, target, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("🔔 Alert dibuat (ID %d): %s %s %d koin. Harga sekarang %d koin; bot akan pesan ke chat pribadi kamu saat terpicu. Lihat: .alerts", a.ID, a.Asset, dir, target, q.Price))
}

func (b *bot) handleAlerts(r *cmdRequest) error {
	ctx, evt, chat, info := r.ctx, r.evt, r.chat, r.info
	if b.priceAlerts == nil {
		return b.replyText(ctx, chat, evt, "Fitur alert harga belum tersedia.")
	}
	list, err := b.priceAlerts.ListPriceAlerts(walletID(info))
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return b.replyText(ctx, chat, evt, "Belum ada alert harga aktif. Buat: .alert <aset> <atas|bawah> <harga>")
	}
	var sb strings.Builder
	sb.WriteString("🔔 Alert harga aktif:\n")
	for _, a := range list {
		sb.WriteString(fmt.Sprintf("- #%d %s %s %d koin\n", a.ID, a.Asset, a.Direction, a.TargetPrice))
	}
	sb.WriteString("Hapus: .hapusalert <id>")
	return b.replyText(ctx, chat, evt, strings.TrimSpace(sb.String()))
}

func (b *bot) handleHapusAlert(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
	if b.priceAlerts == nil {
		return b.replyText(ctx, chat, evt, "Fitur alert harga belum tersedia.")
	}
	id, err := strconv.ParseInt(strings.TrimSpace(args), 10, 64)
	if err != nil || id <= 0 {
		return b.replyText(ctx, chat, evt, "Pakai: .hapusalert <id> (lihat daftar di .alerts).")
	}
	ok, err := b.priceAlerts.DeletePriceAlert(walletID(info), id)
	if err != nil {
		return err
	}
	if !ok {
		return b.replyText(ctx, chat, evt, "Alert tidak ditemukan atau sudah tidak aktif.")
	}
	return b.replyText(ctx, chat, evt, fmt.Sprintf("Alert #%d dihapus.", id))
}

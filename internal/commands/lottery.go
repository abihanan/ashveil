package commands

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
)

const (
	LotteryFeePercent = 5
	LotteryTTL        = 30 * time.Minute
	MaxTicketsPerBuy  = 10
	maxLotteryRooms   = 200
)

type lotteryEntry struct {
	ID      string
	Name    string
	Tickets int
}

type lotteryRoom struct {
	HostID      string
	TicketPrice int64
	Entries     []*lotteryEntry
	Pool        []string // satu entri ID per tiket untuk undian berbobot
	UpdatedAt   time.Time
}

type LotteryResult struct {
	Text     string
	OK       bool
	Credits  []CoinCredit
	HouseFee int64
}

type LotteryManager struct {
	mu    sync.Mutex
	rooms map[string]*lotteryRoom
	now   func() time.Time
	pick  func(n int) int
}

func NewLotteryManager() *LotteryManager {
	return &LotteryManager{
		rooms: map[string]*lotteryRoom{},
		now:   time.Now,
		pick:  rand.IntN,
	}
}

func (m *LotteryManager) Cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
}

func (m *LotteryManager) cleanupLocked() {
	now := m.now()
	for k, r := range m.rooms {
		if now.Sub(r.UpdatedAt) > LotteryTTL {
			delete(m.rooms, k)
		}
	}
	for len(m.rooms) > maxLotteryRooms {
		var oldestKey string
		var oldest time.Time
		for k, r := range m.rooms {
			if oldestKey == "" || r.UpdatedAt.Before(oldest) {
				oldestKey, oldest = k, r.UpdatedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(m.rooms, oldestKey)
	}
}

func (m *LotteryManager) Status(chatKey string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	r, ok := m.rooms[chatKey]
	if !ok {
		return "", false
	}
	return m.roomTextLocked(r, "🎟️ *Lotere Grup*"), true
}

func (m *LotteryManager) TicketPrice(chatKey string) (int64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	r, ok := m.rooms[chatKey]
	if !ok {
		return 0, false
	}
	return r.TicketPrice, true
}

func (m *LotteryManager) Open(chatKey, hostID, hostName string, price int64) LotteryResult {
	if price <= 0 {
		return LotteryResult{Text: "Harga tiket harus angka positif."}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	if _, exists := m.rooms[chatKey]; exists {
		return LotteryResult{Text: "Masih ada lotere aktif di grup ini. Ketik .lotere join untuk ikut."}
	}
	if hostName == "" {
		hostName = "Pemain"
	}
	r := &lotteryRoom{
		HostID:      hostID,
		TicketPrice: price,
		Entries:     []*lotteryEntry{{ID: hostID, Name: hostName, Tickets: 1}},
		Pool:        []string{hostID},
		UpdatedAt:   m.now(),
	}
	m.rooms[chatKey] = r
	return LotteryResult{Text: m.roomTextLocked(r, "🎟️ *Lotere dibuka!*"), OK: true}
}

func (m *LotteryManager) Join(chatKey, playerID, name string, count int) LotteryResult {
	if count <= 0 || count > MaxTicketsPerBuy {
		return LotteryResult{Text: fmt.Sprintf("Jumlah tiket harus 1–%d per transaksi.", MaxTicketsPerBuy)}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	r, ok := m.rooms[chatKey]
	if !ok {
		return LotteryResult{Text: "Belum ada lotere aktif. Buka dengan .lotere <harga_tiket>."}
	}
	if name == "" {
		name = "Pemain"
	}
	var entry *lotteryEntry
	for _, e := range r.Entries {
		if e.ID == playerID {
			entry = e
			break
		}
	}
	if entry == nil {
		entry = &lotteryEntry{ID: playerID, Name: name}
		r.Entries = append(r.Entries, entry)
	}
	entry.Tickets += count
	for i := 0; i < count; i++ {
		r.Pool = append(r.Pool, playerID)
	}
	r.UpdatedAt = m.now()
	return LotteryResult{
		Text: m.roomTextLocked(r, fmt.Sprintf("🎫 %s membeli %d tiket!", name, count)),
		OK:   true,
	}
}

func (m *LotteryManager) Draw(chatKey, requesterID string) LotteryResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	r, ok := m.rooms[chatKey]
	if !ok {
		return LotteryResult{Text: "Belum ada lotere aktif."}
	}
	if r.HostID != requesterID {
		return LotteryResult{Text: "Hanya pembuka lotere yang bisa mengundi."}
	}
	if len(r.Entries) < 2 {
		return LotteryResult{Text: "Minimal 2 peserta berbeda untuk mengundi lotere."}
	}

	winnerID := r.Pool[m.pick(len(r.Pool))]
	winnerName := "Pemain"
	for _, e := range r.Entries {
		if e.ID == winnerID {
			winnerName = e.Name
			break
		}
	}

	pot := int64(len(r.Pool)) * r.TicketPrice
	fee := pot * LotteryFeePercent / 100
	if fee < 1 && pot >= 20 {
		fee = 1
	}
	prize := pot - fee
	delete(m.rooms, chatKey)

	return LotteryResult{
		Text: fmt.Sprintf(
			"🎉 *Hasil Lotere Grup!*\n• Total pot: %d koin (%d tiket)\n• Fee kas bot (%d%%): %d koin\n🏆 Pemenang: *%s* (+%d koin)!",
			pot, len(r.Pool), LotteryFeePercent, fee, winnerName, prize,
		),
		OK:       true,
		Credits:  []CoinCredit{{ID: winnerID, Amount: prize}},
		HouseFee: fee,
	}
}

func (m *LotteryManager) Cancel(chatKey, requesterID string) LotteryResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	r, ok := m.rooms[chatKey]
	if !ok {
		return LotteryResult{Text: "Belum ada lotere aktif."}
	}
	if r.HostID != requesterID {
		return LotteryResult{Text: "Hanya pembuka lotere yang bisa membatalkan."}
	}
	credits := make([]CoinCredit, 0, len(r.Entries))
	for _, e := range r.Entries {
		credits = append(credits, CoinCredit{ID: e.ID, Amount: int64(e.Tickets) * r.TicketPrice})
	}
	delete(m.rooms, chatKey)
	return LotteryResult{
		Text:    "❌ Lotere dibatalkan. Seluruh tiket dikembalikan ke peserta.",
		OK:      true,
		Credits: credits,
	}
}

func (m *LotteryManager) roomTextLocked(r *lotteryRoom, head string) string {
	pot := int64(len(r.Pool)) * r.TicketPrice
	var sb strings.Builder
	sb.WriteString(head + "\n")
	sb.WriteString(fmt.Sprintf("• Harga tiket: %d koin | Total pot: %d koin (%d tiket)\n", r.TicketPrice, pot, len(r.Pool)))
	sb.WriteString("• Peserta:\n")
	for _, e := range r.Entries {
		sb.WriteString(fmt.Sprintf("  - %s (%d tiket)\n", e.Name, e.Tickets))
	}
	sb.WriteString("Ikut: .lotere join [jumlah] | Undi: .lotere undi | Batal: .lotere batal")
	return sb.String()
}

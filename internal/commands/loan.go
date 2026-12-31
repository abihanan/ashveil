package commands

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	LoanInterestPercent = 10
	DefaultLoanTenor    = 24 * time.Hour
	MinLoanTenor        = 1 * time.Hour
	MaxLoanTenor        = 7 * 24 * time.Hour

	InvestMaxPercent = 70
	MinInvestAmount  = 10

	LoanOTPTTL         = 2 * time.Minute
	MaxLoanOTPAttempts = 3
	maxPendingLoans    = 500
)

type PendingLoan struct {
	UserID     string
	Amount     int64
	TotalDue   int64
	Tenor      time.Duration
	TenorLabel string
	Code       string
	Attempts   int
	ExpiresAt  time.Time
}

type LoanVerifyManager struct {
	mu      sync.Mutex
	pending map[string]*PendingLoan
	now     func() time.Time
	genCode func() string
}

func NewLoanVerifyManager() *LoanVerifyManager {
	return &LoanVerifyManager{
		pending: map[string]*PendingLoan{},
		now:     time.Now,
		genCode: func() string { return fmt.Sprintf("%06d", rand.IntN(1000000)) },
	}
}

func (m *LoanVerifyManager) Cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
}

func (m *LoanVerifyManager) cleanupLocked() {
	now := m.now()
	for k, p := range m.pending {
		if now.After(p.ExpiresAt) {
			delete(m.pending, k)
		}
	}
	for len(m.pending) > maxPendingLoans {
		var oldestKey string
		var oldest time.Time
		for k, p := range m.pending {
			if oldestKey == "" || p.ExpiresAt.Before(oldest) {
				oldestKey, oldest = k, p.ExpiresAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(m.pending, oldestKey)
	}
}

func (m *LoanVerifyManager) CreatePending(userID string, amount, totalDue int64, tenor time.Duration, tenorLabel string) PendingLoan {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	p := &PendingLoan{
		UserID:     userID,
		Amount:     amount,
		TotalDue:   totalDue,
		Tenor:      tenor,
		TenorLabel: tenorLabel,
		Code:       m.genCode(),
		ExpiresAt:  m.now().Add(LoanOTPTTL),
	}
	m.pending[userID] = p
	return *p
}

func (m *LoanVerifyManager) VerifyPending(userID, code string) (PendingLoan, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	p, ok := m.pending[userID]
	if !ok {
		return PendingLoan{}, "Tidak ada pengajuan pinjaman yang menunggu verifikasi (atau sudah kedaluwarsa). Ketik .pinjam <jumlah> [tenggat].", false
	}
	if strings.TrimSpace(code) != p.Code {
		p.Attempts++
		if p.Attempts >= MaxLoanOTPAttempts {
			delete(m.pending, userID)
			return PendingLoan{}, "Kode verifikasi salah 3 kali. Pengajuan pinjaman dibatalkan.", false
		}
		return PendingLoan{}, fmt.Sprintf("Kode verifikasi salah (%d/%d). Cek lagi kodemu.", p.Attempts, MaxLoanOTPAttempts), false
	}
	out := *p
	delete(m.pending, userID)
	return out, "", true
}

func (m *LoanVerifyManager) CancelPending(userID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked()
	if _, ok := m.pending[userID]; !ok {
		return false
	}
	delete(m.pending, userID)
	return true
}

// MaxInvestAmount mengembalikan batas maksimal investasi (70% dari saldo user).
func MaxInvestAmount(balance int64) int64 {
	if balance <= 0 {
		return 0
	}
	return balance * InvestMaxPercent / 100
}

// CalculateInvestment menghitung persentase imbal hasil berdasarkan tenor
// dan estimasi keuntungan (minimal 1 koin untuk nominal valid).
func CalculateInvestment(amount int64, tenor time.Duration) (ratePercent, profit int64) {
	if amount <= 0 {
		return 0, 0
	}
	switch {
	case tenor >= 7*24*time.Hour:
		ratePercent = 10
	case tenor >= 3*24*time.Hour:
		ratePercent = 7
	case tenor >= 24*time.Hour:
		ratePercent = 4
	default:
		ratePercent = 2
	}
	profit = amount * ratePercent / 100
	if profit < 1 {
		profit = 1
	}
	return ratePercent, profit
}

// CalculateLoan menghitung bunga 10% (dibulatkan ke atas agar pinjaman kecil
// tetap berbunga minimal 1 koin) dan total yang harus dikembalikan.
func CalculateLoan(amount int64) (interest, totalDue int64) {
	if amount <= 0 {
		return 0, 0
	}
	interest = (amount*LoanInterestPercent + 99) / 100
	return interest, amount + interest
}

// ParseLoanTenor membaca pilihan tenggat jatuh tempo seperti "12j", "1h", "3h", "7h"
// (atau "1d"/"24jam"). Kosong berarti default 1 hari (24 jam).
func ParseLoanTenor(raw string) (time.Duration, string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return DefaultLoanTenor, "1 hari", true
	}
	var unit string
	var numStr string
	for _, suf := range []string{"jam", "hari", "j", "h", "d"} {
		if strings.HasSuffix(s, suf) {
			unit = suf
			numStr = strings.TrimSpace(strings.TrimSuffix(s, suf))
			break
		}
	}
	if unit == "" || numStr == "" {
		return 0, "", false
	}
	n, err := strconv.Atoi(numStr)
	if err != nil || n <= 0 {
		return 0, "", false
	}
	var d time.Duration
	var label string
	switch unit {
	case "j", "jam":
		d = time.Duration(n) * time.Hour
		label = fmt.Sprintf("%d jam", n)
	case "h", "hari", "d":
		d = time.Duration(n) * 24 * time.Hour
		label = fmt.Sprintf("%d hari", n)
	}
	if d < MinLoanTenor || d > MaxLoanTenor {
		return 0, "", false
	}
	return d, label, true
}

func FormatTimeWIB(unixMs int64) string {
	wib := time.FixedZone("WIB", 7*3600)
	return time.UnixMilli(unixMs).In(wib).Format("02 Jan 2006 15:04 WIB")
}

func FormatDurationShort(d time.Duration) string {
	if d < time.Minute {
		return "kurang dari 1 menit"
	}
	totalMins := int(d.Minutes())
	days := totalMins / (24 * 60)
	hours := (totalMins % (24 * 60)) / 60
	mins := totalMins % 60
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d jam", hours))
	}
	if days == 0 && mins > 0 {
		parts = append(parts, fmt.Sprintf("%d menit", mins))
	}
	return strings.Join(parts, " ")
}

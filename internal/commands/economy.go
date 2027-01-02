package commands

import (
	"strconv"
	"strings"
)

// TaxAmount menghitung pajak persen bulat dari amount, dibulatkan ke bawah.
// Persen dibatasi 0-50 supaya penerima selalu menerima sebagian besar.
func TaxAmount(amount, percent int64) int64 {
	if amount <= 0 || percent <= 0 {
		return 0
	}
	if percent > 50 {
		percent = 50
	}
	return amount * percent / 100
}

// ParseEkonomiDays membaca rentang hari laporan .ekonomi (1, 7, atau 30).
// Kosong berarti 1 hari (hari ini WIB).
func ParseEkonomiDays(args string) (int64, bool) {
	s := strings.TrimSpace(args)
	if s == "" {
		return 1, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	switch n {
	case 1, 7, 30:
		return n, true
	}
	return 0, false
}

// ParseMutasiLimit membaca jumlah mutasi .mutasi (default 10, maks 20).
func ParseMutasiLimit(args string) (int, bool) {
	s := strings.TrimSpace(args)
	if s == "" {
		return 10, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	if n > 20 {
		n = 20
	}
	return n, true
}

// EcoSetting adalah satu setelan ekonomi yang bisa diubah owner.
type EcoSetting struct {
	Key     string
	Label   string
	Default int64
	Min     int64
	Max     int64
	Percent bool
}

// EcoSettings adalah daftar setelan .setekonomi selain saklar faucet.
var EcoSettings = []EcoSetting{
	{Key: "daily", Label: "hadiah daily", Default: 75, Min: 1, Max: 100000},
	{Key: "bonus", Label: "bonus streak daily per hari", Default: 5, Min: 0, Max: 1000},
	{Key: "batasgame", Label: "batas hadiah game gratis per hari", Default: 50, Min: 0, Max: 100000},
	{Key: "pajak", Label: "pajak transfer/jual aset/hadiah kas bot (%)", Default: 0, Min: 0, Max: 50, Percent: true},
}

// EcoSettingByKey mencari setelan berdasarkan nama pendeknya.
func EcoSettingByKey(key string) (EcoSetting, bool) {
	for _, s := range EcoSettings {
		if s.Key == key {
			return s, true
		}
	}
	return EcoSetting{}, false
}

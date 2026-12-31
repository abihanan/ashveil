package bot

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"
)

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		return "tidak diketahui"
	}
	version := strings.TrimSpace(info.Main.Version)
	rev := ""
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 7 {
			rev = s.Value[:7]
			break
		}
	}
	if version == "" || version == "(devel)" {
		if rev != "" {
			return "(devel) " + rev
		}
		if version == "" {
			return "tidak diketahui"
		}
		return version
	}
	return version
}

func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func (b *bot) databaseSizeText() string {
	path := b.dbPath
	if path == "" {
		path = "ashveil.db"
	}
	var total int64
	found := false
	for _, p := range []string{path, path + "-wal"} {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			total += fi.Size()
			found = true
		}
	}
	if !found {
		return "tidak ditemukan"
	}
	return formatBytes(total)
}

func (b *bot) statusText() string {
	uptime := "0 detik"
	if !b.startedAt.IsZero() {
		uptime = formatDuration(time.Since(b.startedAt))
	}
	conn := "tidak diketahui"
	if b.wa != nil {
		if b.wa.IsConnected() {
			conn = "terhubung"
		} else {
			conn = "terputus"
		}
	}
	searx := "nonaktif (SEARXNG_URL kosong)"
	if b.searcher != nil {
		searx = "aktif"
	}
	return fmt.Sprintf("Status bot\nUptime: %s\nVersi: %s\nKoneksi WhatsApp: %s\nUkuran database: %s\nSearxNG: %s",
		uptime, buildVersion(), conn, b.databaseSizeText(), searx)
}

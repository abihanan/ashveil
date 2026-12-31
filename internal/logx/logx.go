// Package logx menulis log bot dengan level berwarna.
// Warna mati otomatis saat output bukan terminal (mis. journald systemd);
// set ASHVEIL_COLOR=1 untuk memaksa warna dan NO_COLOR=1 untuk mematikannya.
package logx

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	reset   = "\033[0m"
	dim     = "\033[2m"
	red     = "\033[31m"
	green   = "\033[32m"
	yellow  = "\033[33m"
	cyan    = "\033[36m"
	magenta = "\033[35m"
)

var (
	mu    sync.Mutex
	color = detectColor()
)

func detectColor() bool {
	prepareTerminal()
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("ASHVEIL_COLOR"))); v != "" {
		switch v {
		case "0", "false", "off", "never", "no":
			return false
		case "1", "true", "on", "always", "yes":
			return true
		}
	}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	// systemd menandai stdout yang terhubung ke journal lewat JOURNAL_STREAM;
	// journalctl menampilkan kode warnanya apa adanya.
	if _, ok := os.LookupEnv("JOURNAL_STREAM"); ok {
		return true
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func write(level, tone, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	ts := time.Now().Format("15:04:05")
	mu.Lock()
	defer mu.Unlock()
	if color {
		fmt.Fprintf(os.Stdout, "%s%s%s %s%s%-5s%s %s\n", dim, ts, reset, tone, "\033[1m", level, reset, msg)
		return
	}
	fmt.Fprintf(os.Stdout, "%s %-5s %s\n", ts, level, msg)
}

// Infof mencatat informasi umum.
func Infof(format string, args ...any) {
	write("INFO", cyan, format, args...)
}

// Successf mencatat operasi yang berhasil.
func Successf(format string, args ...any) {
	write("OK", green, format, args...)
}

// Warnf mencatat peringatan yang tidak menghentikan bot.
func Warnf(format string, args ...any) {
	write("WARN", yellow, format, args...)
}

// Errorf mencatat kegagalan.
func Errorf(format string, args ...any) {
	write("ERROR", red, format, args...)
}

// Debugf mencatat detail tambahan; dipakai untuk aksi yang jarang terjadi.
func Debugf(format string, args ...any) {
	write("DEBUG", magenta, format, args...)
}

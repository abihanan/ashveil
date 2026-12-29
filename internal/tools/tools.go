// Package tools mencari binary eksternal (ffmpeg, yt-dlp) dengan urutan
// env -> path lokal project -> PATH supaya gampang dipindah ke hosting.
package tools

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrNotFound = errors.New("binary tidak ditemukan")

func find(envKey, name string, localPaths ...string) (string, error) {
	if p := strings.TrimSpace(os.Getenv(envKey)); p != "" {
		return absPath(p), nil
	}
	for _, p := range localPaths {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return absPath(p), nil
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", ErrNotFound
	}
	return absPath(p), nil
}

// absPath wajib dipakai sebelum exec.Command dengan cmd.Dir lain, karena
// path relatif dicari dari cmd.Dir, bukan dari folder kerja bot.
func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// FindFFmpeg: FFMPEG_PATH -> bin/ffmpeg(.exe) -> PATH.
func FindFFmpeg() (string, error) {
	exe := "ffmpeg"
	if runtime.GOOS == "windows" {
		exe = "ffmpeg.exe"
	}
	return find("FFMPEG_PATH", "ffmpeg", filepath.Join("bin", exe))
}

// FindYtDLP: YTDLP_PATH -> bin/yt-dlp(.exe) -> PATH.
func FindYtDLP() (string, error) {
	exe := "yt-dlp"
	if runtime.GOOS == "windows" {
		exe = "yt-dlp.exe"
	}
	return find("YTDLP_PATH", "yt-dlp", filepath.Join("bin", exe))
}

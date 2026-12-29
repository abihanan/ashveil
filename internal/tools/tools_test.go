package tools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFindUsesEnv(t *testing.T) {
	t.Setenv("FFMPEG_PATH", "/custom/ffmpeg")
	t.Setenv("YTDLP_PATH", "/custom/yt-dlp")
	wantFFmpeg, _ := filepath.Abs("/custom/ffmpeg")
	wantYtDLP, _ := filepath.Abs("/custom/yt-dlp")
	if got, err := FindFFmpeg(); err != nil || got != wantFFmpeg {
		t.Errorf("FindFFmpeg = %q, %v", got, err)
	}
	if got, err := FindYtDLP(); err != nil || got != wantYtDLP {
		t.Errorf("FindYtDLP = %q, %v", got, err)
	}
}

func TestFindYtDLPBinDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("YTDLP_PATH", "")
	t.Setenv("PATH", t.TempDir())

	name := "yt-dlp"
	if os.PathSeparator == '\\' {
		name = "yt-dlp.exe"
	}
	if err := os.MkdirAll("bin", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("bin", name), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindYtDLP()
	want, _ := filepath.Abs(filepath.Join("bin", name))
	if err != nil || got != want {
		t.Errorf("FindYtDLP = %q, %v; mau %q", got, err, want)
	}
}

func TestFindFFmpegBinDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("FFMPEG_PATH", "")
	t.Setenv("PATH", t.TempDir())

	name := "ffmpeg"
	if os.PathSeparator == '\\' {
		name = "ffmpeg.exe"
	}
	if err := os.MkdirAll("bin", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("bin", name), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := FindFFmpeg()
	want, _ := filepath.Abs(filepath.Join("bin", name))
	if err != nil || got != want {
		t.Errorf("FindFFmpeg = %q, %v; mau %q", got, err, want)
	}
}

func TestFindNotFound(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FFMPEG_PATH", "")
	t.Setenv("PATH", t.TempDir())
	if _, err := FindFFmpeg(); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, mau ErrNotFound", err)
	}
}

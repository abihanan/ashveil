package bot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/logx"
)

const (
	changelogDefaultCount = 10
	changelogMaxCount     = 20
)

func changelogDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			abs = dir
		}
		if seen[abs] {
			return
		}
		seen[abs] = true
		dirs = append(dirs, abs)
	}
	if wd, err := os.Getwd(); err == nil {
		add(wd)
	}
	if exe, err := os.Executable(); err == nil {
		add(filepath.Dir(exe))
	}
	return dirs
}

// readGitLog menjalankan git log dengan argumen tetap (tanpa shell) dan batas
// waktu supaya perintah chat tidak bisa memblokir bot.
func readGitLog(dir string, limit int) ([]commands.ChangelogEntry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "log", fmt.Sprintf("-%d", limit),
		"--no-merges", "--date=short", "--pretty=format:%h|%ad|%s")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_PAGER=cat", "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	entries := commands.ParseGitLog(string(out))
	if len(entries) == 0 {
		return nil, errors.New("tidak ada commit")
	}
	return entries, nil
}

func (b *bot) changelogEntries(limit int) ([]commands.ChangelogEntry, error) {
	var lastErr error
	for _, dir := range changelogDirs() {
		entries, err := readGitLog(dir, limit)
		if err == nil {
			return entries, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("folder bot tidak ditemukan")
	}
	return nil, lastErr
}

func (b *bot) handleChangelog(r *cmdRequest) error {
	ctx, evt, chat := r.ctx, r.evt, r.chat
	limit := changelogDefaultCount
	if raw := strings.TrimSpace(r.args); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return b.replyText(ctx, chat, evt, "Pakai: .changelog [jumlah] (1-20, default 10).")
		}
		if n > changelogMaxCount {
			n = changelogMaxCount
		}
		limit = n
	}
	entries, err := b.changelogEntries(limit)
	if err != nil {
		logx.Errorf("changelog git: %v", err)
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Riwayat update tidak tersedia (git tidak ditemukan atau folder bot bukan repo git). Versi: %s", buildVersion()))
	}
	return b.replyText(ctx, chat, evt, commands.FormatChangelog(entries, buildVersion()))
}

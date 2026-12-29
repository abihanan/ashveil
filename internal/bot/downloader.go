package bot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
	"ashveil/internal/tools"
)

const downloadCooldown = 20 * time.Second

// allowDownload menerapkan jeda per pengguna supaya bot tidak dibanjiri unduhan.
func (b *bot) allowDownload(userID string) (time.Duration, bool) {
	b.downloadMu.Lock()
	defer b.downloadMu.Unlock()
	now := time.Now()
	if last, ok := b.downloadLast[userID]; ok {
		if wait := downloadCooldown - now.Sub(last); wait > 0 {
			return wait, false
		}
	}
	b.downloadLast[userID] = now
	if len(b.downloadLast) > 500 {
		for k, t := range b.downloadLast {
			if now.Sub(t) > downloadCooldown*4 {
				delete(b.downloadLast, k)
			}
		}
	}
	return 0, true
}

func downloadKind(path string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")) {
	case "mp4", "webm", "mkv", "mov", "3gp", "flv":
		return "video"
	case "mp3", "m4a", "ogg", "opus", "wav", "aac", "flac":
		return "audio"
	case "jpg", "jpeg", "png", "webp", "gif":
		return "image"
	}
	return "document"
}

func (b *bot) handleDownload(ctx context.Context, evt *events.Message, chat types.JID, args string, info types.MessageInfo) error {
	raw := strings.TrimSpace(args)
	if raw == "" {
		return b.replyText(ctx, chat, evt, "Pakai: .download <link http(s)>")
	}
	url, err := commands.ValidateDownloadURL(raw)
	if err != nil {
		switch {
		case errors.Is(err, commands.ErrLocalURL):
			return b.replyText(ctx, chat, evt, "Link ke alamat jaringan lokal tidak diizinkan.")
		default:
			return b.replyText(ctx, chat, evt, "Link tidak valid. Hanya link http(s) yang didukung.")
		}
	}
	if wait, ok := b.allowDownload(walletID(info)); !ok {
		secs := int(wait.Seconds()) + 1
		return b.replyText(ctx, chat, evt, fmt.Sprintf("Tunggu %d detik sebelum download lagi.", secs))
	}
	ytdlp, err := tools.FindYtDLP()
	if err != nil {
		return b.replyText(ctx, chat, evt, "yt-dlp tidak ditemukan. Taruh di bin/yt-dlp.exe atau isi YTDLP_PATH.")
	}
	tmpDir, err := os.MkdirTemp("", "ashveil-dl-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	dctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	template := filepath.Join(tmpDir, "media.%(ext)s")
	cmd := exec.CommandContext(dctx, ytdlp, commands.DownloadArgs(url, template)...)
	cmd.Dir = tmpDir
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Println("[error] yt-dlp:", err, strings.TrimSpace(string(out)))
		if dctx.Err() == context.DeadlineExceeded {
			return b.replyText(ctx, chat, evt, "Download terlalu lama, dibatalkan.")
		}
		return b.replyText(ctx, chat, evt, "Gagal mengunduh media. Pastikan link bisa diakses dan ukurannya di bawah 50 MB.")
	}

	var files []string
	err = filepath.WalkDir(tmpDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !strings.HasSuffix(d.Name(), ".part") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return b.replyText(ctx, chat, evt, "Tidak ada media yang berhasil diunduh (mungkin terlalu besar atau format tidak didukung).")
	}
	path := files[0]
	for _, f := range files[1:] {
		if fi, err := os.Stat(f); err == nil {
			if pfi, err := os.Stat(path); err == nil && fi.Size() > pfi.Size() {
				path = f
			}
		}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Size() > commands.MaxDownloadBytes {
		return b.replyText(ctx, chat, evt, "Media terlalu besar (maksimal 50 MB).")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	mime := mimeForExt(path)
	name := filepath.Base(path)
	switch downloadKind(path) {
	case "video":
		return b.sendVideo(ctx, chat, evt, data, mime, 0, "", false)
	case "audio":
		return b.sendAudio(ctx, chat, evt, data, mime)
	case "image":
		return b.sendImage(ctx, chat, evt, data, mime, "", false)
	default:
		return b.sendDocument(ctx, chat, evt, data, mime, name, "")
	}
}

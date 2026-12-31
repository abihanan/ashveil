package bot

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ashveil/internal/commands"
	"ashveil/internal/logx"
	"ashveil/internal/tools"
)

// allowDownload dipertahankan sebagai pembungkus cooldown perintah download.
func (b *bot) allowDownload(userID string) (time.Duration, bool) {
	return b.allowHeavy(userID, "download")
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

func (b *bot) handleDownload(r *cmdRequest) error {
	ctx, evt, chat, args, info := r.ctx, r.evt, r.chat, r.args, r.info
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
	if wait, ok := b.allowHeavy(walletID(info), "download"); !ok {
		return b.replyText(ctx, chat, evt, cooldownText("download", wait))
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
		logx.Errorf("yt-dlp: %v %v", err, strings.TrimSpace(string(out)))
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

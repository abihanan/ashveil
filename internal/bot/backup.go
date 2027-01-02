package bot

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ashveil/internal/logx"
)

const (
	dailyBackupDir     = "backups"
	dailyBackupKeep    = 7
	dailyBackupHourWIB = 3
)

// flushDailyBackup menjalankan backup harian sekali sehari setelah
// pukul 03:00 WIB; dipanggil dari loop pengingat.
func (b *bot) flushDailyBackup() {
	nowWIB := time.Now().In(wibLocation())
	if nowWIB.Hour() < dailyBackupHourWIB {
		return
	}
	day := nowWIB.Format("2006-01-02")
	if b.lastBackupDay == day {
		return
	}
	b.lastBackupDay = day
	path, err := b.createDailyBackup(nowWIB)
	if err != nil {
		logx.Errorf("backup harian gagal: %v", err)
		return
	}
	logx.Successf("backup harian selesai: %s", path)
}

// createDailyBackup membuat zip ashveil.db + media/ ke backups/ dan merotasi
// salinan lama. Tidak pernah menyertakan sesi WhatsApp, .env, atau auth/.
func (b *bot) createDailyBackup(nowWIB time.Time) (string, error) {
	if err := os.MkdirAll(dailyBackupDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("backup-%s.zip", nowWIB.Format("2006-01-02"))
	outPath := filepath.Join(dailyBackupDir, name)
	tmpPath := outPath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(out)
	addFile := func(path, arcName string) error {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		w, err := zw.Create(arcName)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return err
	}
	dbPath := b.dbPath
	if dbPath == "" {
		dbPath = "ashveil.db"
	}
	cleanup := func(err error) (string, error) {
		zw.Close()
		out.Close()
		os.Remove(tmpPath)
		return "", err
	}
	if err := addFile(dbPath, "ashveil.db"); err != nil {
		return cleanup(err)
	}
	if info, err := os.Stat("media"); err == nil && info.IsDir() {
		err := filepath.WalkDir("media", func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel("media", path)
			if err != nil {
				return err
			}
			return addFile(path, filepath.ToSlash(filepath.Join("media", rel)))
		})
		if err != nil {
			return cleanup(err)
		}
	}
	if err := zw.Close(); err != nil {
		return cleanup(err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	b.rotateDailyBackups()
	return outPath, nil
}

func (b *bot) rotateDailyBackups() {
	entries, err := os.ReadDir(dailyBackupDir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "backup-") && strings.HasSuffix(e.Name(), ".zip") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > dailyBackupKeep {
		oldest := names[0]
		names = names[1:]
		if err := os.Remove(filepath.Join(dailyBackupDir, oldest)); err != nil {
			logx.Warnf("rotasi backup hapus %s: %v", oldest, err)
		}
	}
}

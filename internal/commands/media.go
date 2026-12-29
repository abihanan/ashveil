package commands

import (
	"path/filepath"
	"regexp"
	"strings"
)

var mediaNameRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// NormalizeMediaName memvalidasi dan menormalkan nama media. Nama dipakai
// sebagai bagian path file, jadi hanya huruf kecil, angka, '-' dan '_'.
func NormalizeMediaName(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !mediaNameRe.MatchString(s) {
		return "", false
	}
	return s, true
}

// MediaExt menentukan ekstensi file dari MIME; dipakai saat menyimpan media.
func MediaExt(mime string) string {
	mime = strings.ToLower(strings.TrimSpace(mime))
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	switch mime {
	case "image/jpeg", "image/jpg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "video/mp4":
		return "mp4"
	case "video/webm":
		return "webm"
	case "video/3gpp":
		return "3gp"
	case "audio/mpeg", "audio/mp3":
		return "mp3"
	case "audio/ogg", "audio/opus":
		return "ogg"
	case "audio/mp4":
		return "m4a"
	case "application/pdf":
		return "pdf"
	}
	ext := mime
	if i := strings.IndexByte(ext, '/'); i >= 0 {
		ext = ext[i+1:]
	}
	ext = strings.TrimPrefix(ext, "x-")
	if len(ext) >= 2 && len(ext) <= 5 && mediaNameRe.MatchString(ext) {
		return ext
	}
	return "bin"
}

// MediaPath membuat path relatif media yang aman dari traversal.
func MediaPath(name, ext string) string {
	return filepath.Join("media", name+"."+ext)
}

package media

import (
	"fmt"
	"math"
	"strconv"
)

// NormalizeTTSTempo membatasi tempo ke rentang ffmpeg atempo (0.5-2.0);
// nilai 0, NaN, atau Inf dianggap normal (1).
func NormalizeTTSTempo(tempo float64) float64 {
	if tempo == 0 || math.IsNaN(tempo) || math.IsInf(tempo, 0) {
		return 1.0
	}
	if tempo < 0.5 {
		return 0.5
	}
	if tempo > 2.0 {
		return 2.0
	}
	return tempo
}

// VoiceNoteArgs membuat argumen ffmpeg untuk mengubah audio TTS menjadi voice note
// OGG/Opus mono 48 kHz dengan tempo normal.
func VoiceNoteArgs(input, output string) []string {
	return VoiceNoteArgsTempo(input, output, 1.0)
}

// VoiceNoteArgsTempo seperti VoiceNoteArgs, dengan tempo bicara (atempo)
// selain 1 ditambahkan sebagai filter audio.
func VoiceNoteArgsTempo(input, output string, tempo float64) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-i", input,
		"-vn",
		"-ar", "48000",
		"-ac", "1",
	}
	if t := NormalizeTTSTempo(tempo); t != 1.0 {
		args = append(args, "-filter:a", "atempo="+strconv.FormatFloat(t, 'f', -1, 64))
	}
	return append(args,
		"-c:a", "libopus",
		"-b:a", "32k",
		"-f", "ogg",
		output,
	)
}

// VideoStickerArgs membuat argumen ffmpeg untuk mengubah video jadi
// WebP animasi 512x512 fps 15 tanpa suara.
func VideoStickerArgs(quality int, input, output string) []string {
	filter := fmt.Sprintf(
		"fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=white@0.0",
		videoStickerFPS, videoStickerSide, videoStickerSide, videoStickerSide, videoStickerSide,
	)
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-i", input,
		"-t", strconv.Itoa(MaxVideoStickerSeconds),
		"-vf", filter,
		"-an",
		"-vcodec", "libwebp",
		"-loop", "0",
		"-preset", "default",
		"-quality", strconv.Itoa(quality),
		"-f", "webp",
		output,
	}
}

// StickerAudioArgs membuat argumen ffmpeg untuk mengambil suara video lalu
// mengubahnya jadi Ogg Opus mono 48 kHz (format audio stiker bersuara).
// Durasi dipotong sama dengan durasi maksimal stiker video.
func StickerAudioArgs(input, output string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-i", input,
		"-vn",
		"-t", strconv.Itoa(MaxVideoStickerSeconds),
		"-ar", "48000",
		"-ac", "1",
		"-c:a", "libopus",
		"-b:a", stickerAudioBitrate,
		"-f", "ogg",
		output,
	}
}

// Package config membaca konfigurasi dari environment dan file .env.
package config

import (
	"math"
	"os"
	"strconv"
	"strings"
)

const DefaultNamaBot = "Ashveil"

const DefaultOpenRouterTTSModel = "fish-audio/s3-pro:free"

type Config struct {
	GeminiAPIKey       string
	GeminiModel        string
	OpenRouterAPIKey   string
	OpenRouterTTSModel string
	OpenRouterTTSVoice string
	TTSTempo           float64
	NamaBot            string
	OwnerNumber        string
	SaweriaURL         string
	SearxURL           string
}

// parseTTSTempo membaca TTS_TEMPO (0.5-2.0, 1 = normal); nilai tidak valid
// atau di luar rentang dibatasi ke rentang itu, kosong/invalid jadi 1.
func parseTTSTempo(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 1.0
	}
	if v < 0.5 {
		return 0.5
	}
	if v > 2.0 {
		return 2.0
	}
	return v
}

// Load membaca .env (kalau ada) tanpa menimpa environment yang sudah diset.
func Load(path string) Config {
	for k, v := range parseEnv(readFile(path)) {
		if _, ok := os.LookupEnv(k); !ok {
			os.Setenv(k, v)
		}
	}
	namaBot := strings.TrimSpace(os.Getenv("NAMABOT"))
	if namaBot == "" {
		namaBot = DefaultNamaBot
	}
	ttsModel := strings.TrimSpace(os.Getenv("OPENROUTER_TTS_MODEL"))
	if ttsModel == "" {
		ttsModel = DefaultOpenRouterTTSModel
	}
	return Config{
		GeminiAPIKey:       strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:        strings.TrimSpace(os.Getenv("GEMINI_MODEL")),
		OpenRouterAPIKey:   strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")),
		OpenRouterTTSModel: ttsModel,
		OpenRouterTTSVoice: strings.TrimSpace(os.Getenv("OPENROUTER_TTS_VOICE")),
		TTSTempo:           parseTTSTempo(os.Getenv("TTS_TEMPO")),
		NamaBot:            namaBot,
		OwnerNumber:        strings.TrimSpace(os.Getenv("OWNER_NUMBER")),
		SaweriaURL:         strings.TrimSpace(os.Getenv("SAWERIA_URL")),
		SearxURL:           strings.TrimSpace(os.Getenv("SEARXNG_URL")),
	}
}

func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func parseEnv(data string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}

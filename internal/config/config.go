// Package config membaca konfigurasi dari environment dan file .env.
package config

import (
	"os"
	"strings"
)

const DefaultNamaBot = "Ashveil"

type Config struct {
	GeminiAPIKey string
	GeminiModel  string
	NamaBot      string
	OwnerNumber  string
	SaweriaURL   string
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
	return Config{
		GeminiAPIKey: strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:  strings.TrimSpace(os.Getenv("GEMINI_MODEL")),
		NamaBot:      namaBot,
		OwnerNumber:  strings.TrimSpace(os.Getenv("OWNER_NUMBER")),
		SaweriaURL:   strings.TrimSpace(os.Getenv("SAWERIA_URL")),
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

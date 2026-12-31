package main

import (
	"os"

	"ashveil/internal/bot"
	"ashveil/internal/logx"
)

func main() {
	if err := bot.Run(); err != nil {
		logx.Errorf("Gagal menjalankan bot: %v", err)
		os.Exit(1)
	}
}

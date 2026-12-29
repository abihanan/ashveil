package main

import (
	"fmt"
	"os"

	"ashveil/internal/bot"
)

func main() {
	if err := bot.Run(); err != nil {
		fmt.Println("Gagal menjalankan bot:", err)
		os.Exit(1)
	}
}

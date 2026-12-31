package commands

import "strings"

// CommandInfo adalah metadata satu perintah untuk menu dan help; daftarnya
// dipegang registry di internal/bot supaya menu dan routing tidak berbeda.
type CommandInfo struct {
	Name     string
	Aliases  []string
	Usage    string
	Help     string
	Category string
	Menu     string // token ringkas di menu; kosong = "." + Name
	Main     bool   // tampil di menu ringkas; false = hanya di .menu lengkap
}

// MenuCategory adalah judul satu kelompok perintah di menu.
type MenuCategory struct {
	Name  string
	Emoji string
}

// MenuCategories adalah urutan kategori yang tampil di menu.
var MenuCategories = []MenuCategory{
	{"AI & Info", "🤖"},
	{"Stiker & Konversi", "🧩"},
	{"Utilitas", "⏰"},
	{"Ekonomi", "🪙"},
	{"Game", "🎮"},
	{"Judi", "🎰"},
	{"Media & Download", "📥"},
	{"Admin Grup", "👥"},
	{"Owner", "👑"},
}

// MenuText menampilkan menu ringkas; MenuText("lengkap") menampilkan semua perintah.
func MenuText(list []CommandInfo, args ...string) string {
	return MenuTextVersion(list, "", args...)
}

// MenuTextVersion menampilkan menu dengan baris versi build kalau versi diisi.
func MenuTextVersion(list []CommandInfo, version string, args ...string) string {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "lengkap", "full", "all", "semua":
			return fullMenuText(list, version)
		}
	}
	return simpleMenuText(list, version)
}

func menuVersionLine(version string) string {
	if strings.TrimSpace(version) == "" {
		return ""
	}
	return "Versi: " + strings.TrimSpace(version) + "\n"
}

func menuToken(c CommandInfo) string {
	if c.Menu != "" {
		return c.Menu
	}
	return "." + c.Name
}

func simpleMenuText(list []CommandInfo, version string) string {
	var b strings.Builder
	b.WriteString("🤖 *Ashveil*\n")
	b.WriteString(menuVersionLine(version))
	for _, cat := range MenuCategories {
		var tokens []string
		for _, c := range list {
			if c.Category != cat.Name || !c.Main {
				continue
			}
			tokens = append(tokens, menuToken(c))
		}
		if len(tokens) == 0 {
			continue
		}
		b.WriteString("\n" + cat.Emoji + " " + cat.Name + "\n" + strings.Join(tokens, " ") + "\n")
	}
	b.WriteString("\n🎚️ Game teks bisa pakai taruhan + level gaya judi, mis. .tebakangka 50 sulit (menang dibayar x5) atau .katla mudah (hadiah 5/10/25 koin).\n")
	b.WriteString("\nKetik .help <perintah> untuk cara pakai, atau .menu lengkap untuk semua perintah.\n")
	b.WriteString("Catatan: pertanyaan AI dan gambar yang dikirim ke bot diteruskan ke Google Gemini. Jangan kirim data sensitif.")
	return b.String()
}

func fullMenuText(list []CommandInfo, version string) string {
	var b strings.Builder
	b.WriteString("Semua perintah (.help <perintah> untuk cara pakai & alias):\n")
	b.WriteString(menuVersionLine(version))
	for _, cat := range MenuCategories {
		var tokens []string
		for _, c := range list {
			if c.Category != cat.Name {
				continue
			}
			tokens = append(tokens, menuToken(c))
		}
		if len(tokens) == 0 {
			continue
		}
		b.WriteString("\n" + cat.Emoji + " " + cat.Name + ":\n")
		line := "  "
		for _, tok := range tokens {
			if len(line) > 2 && len(line)+1+len(tok) > 48 {
				b.WriteString(line + "\n")
				line = "  "
			}
			if len(line) > 2 {
				line += " "
			}
			line += tok
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\nDi chat pribadi, teks biasa langsung dijawab AI. Di grup, tag, reply pesan bot, atau sebut nama bot dulu ya.\n")
	b.WriteString("Catatan: pertanyaan AI dan gambar yang dikirim ke bot diteruskan ke Google Gemini. Jangan kirim data sensitif.")
	return b.String()
}

// HelpText mengembalikan bantuan untuk satu perintah berdasarkan nama atau aliasnya.
func HelpText(list []CommandInfo, name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.TrimPrefix(key, ".")
	if key == "" {
		return "", false
	}
	for _, c := range list {
		if c.Name == key {
			return helpLine(c), true
		}
		for _, a := range c.Aliases {
			if a == key {
				return helpLine(c), true
			}
		}
	}
	return "", false
}

func helpLine(c CommandInfo) string {
	line := c.Usage + " - " + c.Help
	if len(c.Aliases) > 0 {
		aliases := make([]string, len(c.Aliases))
		for i, a := range c.Aliases {
			aliases[i] = "." + a
		}
		line += "\nAlias: " + strings.Join(aliases, ", ")
	}
	return line
}

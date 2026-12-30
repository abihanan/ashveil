package commands

import "strings"

type commandInfo struct {
	Name     string
	Aliases  []string
	Usage    string
	Help     string
	Category string
	Menu     string // token ringkas di menu; kosong = "." + Name
}

var commandList = []commandInfo{
	{Name: "ping", Category: "AI & Info", Usage: ".ping", Help: "cek bot nyala."},
	{Name: "menu", Category: "AI & Info", Usage: ".menu [lengkap]", Help: "tampilkan daftar perintah ringkas (.menu lengkap untuk semua)."},
	{Name: "help", Category: "AI & Info", Usage: ".help [command]", Help: "bantuan singkat untuk satu perintah."},
	{Name: "reset", Category: "AI & Info", Usage: ".reset", Help: "hapus riwayat chat AI kamu di chat ini."},
	{Name: "tanya", Category: "AI & Info", Usage: ".tanya <pertanyaan>", Help: "tanya AI tentang gambar (kirim gambar dengan caption .tanya, atau reply gambar)."},
	{Name: "ringkas", Category: "AI & Info", Usage: ".ringkas <teks>", Help: "ringkas teks atau pesan yang di-reply."},
	{Name: "tts", Category: "AI & Info", Usage: ".tts <teks>", Help: "jadikan teks sebagai pesan suara (atau reply teksnya; maks. 500 karakter)."},
	{Name: "saran", Category: "AI & Info", Usage: ".saran <saran>", Help: "kirim saran untuk pemilik bot lewat chat pribadi; disampaikan mulai jam 21:00 WIB."},
	{Name: "runtime", Aliases: []string{"rt"}, Category: "AI & Info", Usage: ".runtime", Help: "lihat lama bot berjalan."},
	{Name: "owner", Category: "AI & Info", Usage: ".owner", Help: "kirim kontak pemilik bot."},
	{Name: "donasi", Aliases: []string{"donate", "saweria", "support"}, Category: "AI & Info", Usage: ".donasi", Help: "dukung bot lewat Saweria (link + QR)."},
	{Name: "profilai", Aliases: []string{"aiprofile", "aiprofil"}, Category: "AI & Info", Usage: ".profilai nama|suka|catatan|hapus", Help: "atur profil AI kamu (nama panggilan, preferensi, catatan) yang diingat AI."},

	{Name: "stiker", Aliases: []string{"sticker", "s"}, Category: "Stiker & Konversi", Menu: ".sticker/.stiker/.s", Usage: ".sticker / .stiker / .s", Help: "jadikan gambar atau video (maks. 10 detik) sebagai stiker (caption atau reply)."},
	{Name: "setexif", Aliases: []string{"exif"}, Category: "Stiker & Konversi", Usage: ".setexif packname|author", Help: "atur watermark stiker (khusus owner)."},
	{Name: "toonce", Aliases: []string{"toviewonce"}, Category: "Stiker & Konversi", Usage: ".toonce", Help: "kirim ulang gambar/video sebagai sekali lihat (caption atau reply)."},
	{Name: "toqr", Category: "Stiker & Konversi", Usage: ".toqr <teks>", Help: "ubah teks/link jadi gambar QR."},

	{Name: "ingatkan", Category: "Utilitas", Usage: ".ingatkan <waktu> <pesan>", Help: "atur pengingat (HH:MM, 10m, 2j)."},
	{Name: "afk", Category: "Utilitas", Usage: ".afk [alasan]", Help: "tandai sedang AFK; otomatis kembali saat kamu mengirim pesan."},

	{Name: "profile", Aliases: []string{"profil"}, Category: "Ekonomi", Usage: ".profile [@member]", Help: "lihat profil: saldo, peringkat, statistik game/judi, AFK, dan profil AI."},
	{Name: "saldo", Category: "Ekonomi", Usage: ".saldo", Help: "lihat saldo koin kamu."},
	{Name: "daily", Category: "Ekonomi", Usage: ".daily", Help: "klaim koin harian (sekali sehari WIB)."},
	{Name: "transfer", Category: "Ekonomi", Usage: ".transfer @member 100", Help: "kirim koin ke pengguna lain (bisa juga reply pesan atau pakai nomor)."},
	{Name: "peringkat", Category: "Ekonomi", Usage: ".peringkat", Help: "10 pemilik koin terbanyak."},
	{Name: "redeem", Aliases: []string{"tebus"}, Category: "Ekonomi", Usage: ".redeem <kode>", Help: "tukar kode redeem jadi koin."},
	{Name: "pinjam", Aliases: []string{"loan", "hutang"}, Category: "Ekonomi", Usage: ".pinjam <jumlah> [tenggat] | konfirmasi <kode> | batal", Help: "pinjam koin dari kas hasil judi bot dengan verifikasi 2 langkah (bunga 10%, tenggat 1j-7h)."},
	{Name: "bayar", Aliases: []string{"cicil", "lunas", "bayarpinjam"}, Category: "Ekonomi", Usage: ".bayar [jumlah]", Help: "cicil atau lunasi pinjaman koin (kosongkan untuk lunas)."},
	{Name: "pinjaman", Aliases: []string{"kas", "kasbot", "cekpinjam"}, Category: "Ekonomi", Usage: ".pinjaman", Help: "lihat kas pinjaman bot dan status pinjaman aktifmu."},
	{Name: "invest", Aliases: []string{"investasi", "deposito", "dep"}, Category: "Ekonomi", Usage: ".invest <jumlah> [tenggat]", Help: "investasikan maks. 70% saldo ke kas bot (tenor 1j-7h, hasil 2%-10%)."},
	{Name: "tarikinvest", Aliases: []string{"cairinvest", "tarikdep", "cairkan"}, Category: "Ekonomi", Usage: ".tarikinvest", Help: "cairkan investasi (tarik sebelum jatuh tempo menghanguskan hasil)."},
	{Name: "pasar", Aliases: []string{"market", "saham", "portofolio", "porto"}, Category: "Ekonomi", Usage: ".pasar", Help: "lihat harga aset (ASH/VEIL/GOLD) yang update tiap 30 menit dan portofoliomu."},
	{Name: "beli", Aliases: []string{"belisaham", "buy"}, Category: "Ekonomi", Usage: ".beli <aset> <jumlah|all>", Help: "beli unit aset di pasar (.pasar)."},
	{Name: "jual", Aliases: []string{"jualsaham", "sell"}, Category: "Ekonomi", Usage: ".jual <aset> <jumlah|all>", Help: "jual unit aset yang kamu miliki."},
	{Name: "rampok", Aliases: []string{"rob", "copet", "maling"}, Category: "Ekonomi", Usage: ".rampok @member", Help: "coba curi koin member di grup (gagal = denda masuk kas bot)."},
	{Name: "misi", Aliases: []string{"missions", "quest"}, Category: "Ekonomi", Usage: ".misi [klaim]", Help: "lihat progres misi harian atau klaim hadiahnya (.misi klaim)."},
	{Name: "klaimmisi", Aliases: []string{"claimmisi"}, Category: "Ekonomi", Usage: ".klaimmisi", Help: "klaim semua hadiah misi harian yang sudah selesai."},
	{Name: "toko", Aliases: []string{"shop", "store"}, Category: "Ekonomi", Usage: ".toko [beli <kode>]", Help: "lihat daftar gelar profil & item toko."},
	{Name: "belitoko", Aliases: []string{"buyitem", "beligelar"}, Category: "Ekonomi", Usage: ".belitoko <kode>", Help: "beli gelar atau item dari .toko."},

	{Name: "tebak", Category: "Game", Usage: ".tebak [mudah|sedang|sulit|jawaban]", Help: "game tebak kata; level di argumen pertama saat mulai (default sedang)."},
	{Name: "kuismath", Aliases: []string{"math"}, Category: "Game", Usage: ".kuismath [mudah|sedang|sulit|jawaban]", Help: "game soal matematika per level (sulit ada pembagian)."},
	{Name: "tebakangka", Category: "Game", Usage: ".tebakangka [mudah|sedang|sulit|angka]", Help: "game tebak angka per level rentang 1-50 / 1-100 / 1-1000."},
	{Name: "katla", Category: "Game", Usage: ".katla [mudah|sedang|sulit|kata]", Help: "game tebak kata 5 huruf; level mengatur jumlah kesempatan (8/6/4)."},
	{Name: "hangman", Category: "Game", Usage: ".hangman [mudah|sedang|sulit|huruf/kata]", Help: "game hangman per level kata & kesempatan salah."},
	{Name: "family100", Category: "Game", Usage: ".family100 [mudah|sedang|sulit|jawaban]", Help: "game family 100; level sulit membatasi jawaban salah."},
	{Name: "kuis", Aliases: []string{"trivia"}, Category: "Game", Usage: ".kuis [mudah|sedang|sulit|A-D]", Help: "kuis pilihan ganda per bank soal level."},
	{Name: "caklontong", Aliases: []string{"lontong"}, Category: "Game", Usage: ".caklontong [mudah|sedang|sulit|jawaban]", Help: "tebak-tebakan caklontong; level mengatur kesempatan (5/3/1)."},
	{Name: "tebakemoji", Aliases: []string{"emoji"}, Category: "Game", Usage: ".tebakemoji [mudah|sedang|sulit|jawaban]", Help: "tebak kata/frasa dari emoji; level mengatur kesempatan (5/3/1)."},
	{Name: "tebakbendera", Aliases: []string{"bendera"}, Category: "Game", Usage: ".tebakbendera [mudah|sedang|sulit|negara]", Help: "tebak negara dari bendera; level mengatur kesempatan (5/3/1)."},
	{Name: "tebakgambar", Category: "Game", Usage: ".tebakgambar [mudah|sedang|sulit|jawaban]", Help: "tebak gambar dari foto; level mengatur kesempatan (5/3/1)."},
	{Name: "tebakkata", Category: "Game", Usage: ".tebakkata [mudah|sedang|sulit|jawaban]", Help: "tebak kata dari petunjuk kata-kata; level mengatur kesempatan."},
	{Name: "tebakkalimat", Category: "Game", Usage: ".tebakkalimat [mudah|sedang|sulit|jawaban]", Help: "tebak kalimat yang belum lengkap; level mengatur kesempatan."},
	{Name: "tebaklagu", Aliases: []string{"tebaklirik"}, Category: "Game", Usage: ".tebaklagu [mudah|sedang|sulit|jawaban]", Help: "tebak judul lagu dari potongan lirik; level mengatur kesempatan."},
	{Name: "tebaktebakan", Category: "Game", Usage: ".tebaktebakan [mudah|sedang|sulit|jawaban]", Help: "tebak-tebakan lucu; level mengatur kesempatan (5/3/1)."},
	{Name: "tekateki", Category: "Game", Usage: ".tekateki [mudah|sedang|sulit|jawaban]", Help: "teka-teki; level mengatur kesempatan (5/3/1)."},
	{Name: "asahotak", Category: "Game", Usage: ".asahotak [mudah|sedang|sulit|jawaban]", Help: "soal asah otak; level mengatur kesempatan."},
	{Name: "siapakahaku", Category: "Game", Usage: ".siapakahaku [mudah|sedang|sulit|jawaban]", Help: "tebak aku dari deskripsi; level mengatur kesempatan."},
	{Name: "susunkata", Category: "Game", Usage: ".susunkata [mudah|sedang|sulit|jawaban]", Help: "susun huruf acak jadi kata yang benar; level mengatur kesempatan."},
	{Name: "tebakkimia", Category: "Game", Usage: ".tebakkimia [mudah|sedang|sulit|lambang]", Help: "tebak lambang unsur kimia; level mengatur kesempatan."},
	{Name: "tebakkabupaten", Category: "Game", Usage: ".tebakkabupaten [mudah|sedang|sulit|jawaban]", Help: "tebak kabupaten/kota dari gambar lambang/tempat; level mengatur kesempatan."},
	{Name: "tictactoe", Aliases: []string{"ttt", "ttc"}, Category: "Game", Usage: ".tictactoe [mudah|sedang|sulit|1-9]", Help: "tic-tac-toe melawan bot per level (sulit = minimax tak terkalahkan)."},
	{Name: "suit", Category: "Game", Usage: ".suit batu|gunting|kertas", Help: "suit melawan bot."},
	{Name: "werewolf", Aliases: []string{"ww"}, Category: "Game", Usage: ".werewolf [join|start|kill|vote|status|cancel]", Help: "game werewolf grup (min. 3 pemain, peran dikirim lewat chat pribadi)."},

	{Name: "blackjack", Aliases: []string{"bj", "21"}, Category: "Judi", Usage: ".bj <taruhan> / .bj hit|stand|batal", Help: "blackjack melawan dealer (taruhan koin); di grup jadi meja bersama (.bj join, .bj start)."},
	{Name: "slot", Category: "Judi", Usage: ".slot <taruhan>", Help: "slot 3 reel (taruhan koin)."},
	{Name: "roulette", Aliases: []string{"roul", "rolet"}, Category: "Judi", Usage: ".roulette <taruhan> merah|hitam|hijau|<angka>", Help: "roulette 0-36 (taruhan koin)."},
	{Name: "dadu", Aliases: []string{"dice"}, Category: "Judi", Usage: ".dadu <taruhan> <1-6>", Help: "tebak hasil dadu, menang x5 (taruhan koin)."},
	{Name: "koin", Aliases: []string{"coinflip", "flip"}, Category: "Judi", Usage: ".koin <taruhan> angka|gambar", Help: "lempar koin, menang x2 (taruhan koin)."},
	{Name: "tanding", Aliases: []string{"pvp", "tantang", "suitpvp"}, Category: "Judi", Usage: ".tanding suit|koin|dadu @lawan <taruhan> [pilihan]", Help: "taruhan PvP di grup; lawan ketik .tanding terima [pilihan] atau .tanding tolak."},
	{Name: "lotere", Aliases: []string{"lottery", "undian"}, Category: "Judi", Usage: ".lotere <harga_tiket> | join [jumlah] | undi | batal", Help: "undian lotere grup; pemenang acak ambil pot (fee 5% ke kas bot)."},

	{Name: "addmedia", Category: "Media & Download", Usage: ".addmedia <nama>", Help: "simpan media dengan nama pemicu (khusus owner)."},
	{Name: "delmedia", Category: "Media & Download", Usage: ".delmedia <nama>", Help: "hapus media tersimpan (khusus owner)."},
	{Name: "listmedia", Category: "Media & Download", Usage: ".listmedia", Help: "daftar media tersimpan (khusus owner)."},
	{Name: "download", Category: "Media & Download", Usage: ".download <link>", Help: "unduh media dari link http(s) (maks. 50 MB)."},

	{Name: "kick", Category: "Admin Grup", Usage: ".kick @member", Help: "keluarkan member dari grup (admin grup, bot harus admin)."},
	{Name: "add", Category: "Admin Grup", Usage: ".add 628xxxx", Help: "tambahkan nomor ke grup (admin grup, bot harus admin)."},
	{Name: "promote", Aliases: []string{"prom"}, Category: "Admin Grup", Usage: ".promote @member", Help: "angkat member jadi admin (admin grup, bot harus admin)."},
	{Name: "demote", Aliases: []string{"dem"}, Category: "Admin Grup", Usage: ".demote @member", Help: "turunkan admin grup (admin grup, bot harus admin)."},
	{Name: "tagall", Aliases: []string{"tag"}, Category: "Admin Grup", Usage: ".tagall <pesan>", Help: "tag semua member grup (admin grup, bot harus admin)."},
	{Name: "setname", Aliases: []string{"sname", "setsubject"}, Category: "Admin Grup", Usage: ".setname <nama>", Help: "ganti nama grup (admin grup, bot harus admin)."},
	{Name: "setdesc", Aliases: []string{"sdesc", "setdesk"}, Category: "Admin Grup", Usage: ".setdesc <deskripsi>", Help: "ganti deskripsi grup (admin grup, bot harus admin)."},
	{Name: "setppgroup", Aliases: []string{"setppgrup", "setppgc", "spgc"}, Category: "Admin Grup", Usage: ".setppgroup", Help: "ganti foto grup dari gambar (caption/reply; admin grup, bot harus admin)."},
	{Name: "editinfo", Aliases: []string{"einfo"}, Category: "Admin Grup", Usage: ".editinfo open|close", Help: "izinkan/tutup edit info grup (admin grup, bot harus admin)."},
	{Name: "linkgroup", Aliases: []string{"linkgrup", "linkgc", "lgc"}, Category: "Admin Grup", Usage: ".linkgroup", Help: "lihat link undangan grup (admin grup, bot harus admin)."},
	{Name: "revoke", Aliases: []string{"resetlink"}, Category: "Admin Grup", Usage: ".revoke", Help: "reset link undangan grup (admin grup, bot harus admin)."},
	{Name: "group", Aliases: []string{"grup"}, Category: "Admin Grup", Usage: ".group open|close", Help: "buka/tutup grup untuk semua member (admin grup, bot harus admin)."},
	{Name: "opentime", Aliases: []string{"otime"}, Category: "Admin Grup", Usage: ".opentime <durasi>", Help: "buka grup otomatis setelah durasi (mis. 10 menit)."},
	{Name: "closetime", Aliases: []string{"ctime"}, Category: "Admin Grup", Usage: ".closetime <durasi>", Help: "tutup grup otomatis setelah durasi (mis. 1 jam)."},
	{Name: "groupsettings", Aliases: []string{"gs"}, Category: "Admin Grup", Usage: ".groupsettings <game|media|ai> <on|off>", Help: "atur fitur grup: game, media, atau balasan chat AI (admin grup/owner)."},
	{Name: "listonline", Aliases: []string{"lon", "liston"}, Category: "Admin Grup", Usage: ".listonline", Help: "lihat member yang sedang online (admin grup)."},

	{Name: "mode", Category: "Owner", Usage: ".mode public|self", Help: "mode bot: public atau self (khusus owner)."},
	{Name: "autoread", Aliases: []string{"aread"}, Category: "Owner", Usage: ".autoread on|off", Help: "centang otomatis pesan masuk (khusus owner)."},
	{Name: "aichat", Aliases: []string{"ai"}, Category: "Owner", Usage: ".aichat on|off | .aichat tts on|off", Help: "nyalakan/matikan balasan chat AI di semua chat; 'tts on/off' mengatur balasan chat AI sebagai pesan suara atau teks (khusus owner)."},
	{Name: "setnamaai", Aliases: []string{"setainama", "ainama"}, Category: "Owner", Usage: ".setnamaai <nama1>, <nama2> | reset", Help: "atur nama AI, bisa lebih dari satu (pisahkan koma, maks. 5); 'reset' kembali ke NAMABOT (khusus owner)."},
	{Name: "setpersonality", Aliases: []string{"setkepribadian", "persona", "setpersona"}, Category: "Owner", Usage: ".setpersonality <nama> <kepribadian> | <nama> hapus | reset | reload", Help: "atur kepribadian AI untuk tiap nama (maks. 300 karakter via perintah); 'reload' memuat personalities.md (heading ## NamaAI, menimpa perintah untuk nama yang sama) (khusus owner)."},
	{Name: "restart", Aliases: []string{"rs"}, Category: "Owner", Usage: ".restart", Help: "restart bot (khusus owner)."},
	{Name: "shutdown", Aliases: []string{"sd"}, Category: "Owner", Usage: ".shutdown", Help: "matikan bot (khusus owner)."},
	{Name: "backup", Aliases: []string{"exportdata", "ambildata", "exp"}, Category: "Owner", Usage: ".backup", Help: "kirim zip data bot lewat chat pribadi (khusus owner)."},
	{Name: "block", Category: "Owner", Usage: ".block @member / 628xxxx", Help: "blokir kontak (khusus owner)."},
	{Name: "unblock", Category: "Owner", Usage: ".unblock @member / 628xxxx", Help: "buka blokir kontak (khusus owner)."},
	{Name: "leave", Category: "Owner", Usage: ".leave", Help: "keluarkan bot dari grup ini (khusus owner)."},
	{Name: "status", Category: "Owner", Usage: ".status <teks>", Help: "kirim status WhatsApp (khusus owner; bisa dengan gambar/video/audio)."},
	{Name: "setpp", Aliases: []string{"setppbot"}, Category: "Owner", Usage: ".setpp", Help: "ganti foto profil bot dari gambar (caption/reply; khusus owner)."},
	{Name: "addkoin", Aliases: []string{"topup", "tambahkoin"}, Category: "Owner", Usage: ".addkoin @member 100", Help: "tambah koin ke pengguna lain (khusus owner)."},
	{Name: "buatredeem", Aliases: []string{"genredeem"}, Category: "Owner", Usage: ".buatredeem <koin> [maks pakai]", Help: "buat kode redeem koin (khusus owner)."},
	{Name: "listredeem", Category: "Owner", Usage: ".listredeem", Help: "daftar kode redeem (khusus owner)."},
	{Name: "hapusredeem", Aliases: []string{"delredeem"}, Category: "Owner", Usage: ".hapusredeem <kode>", Help: "hapus kode redeem (khusus owner)."},
	{Name: "announce", Aliases: []string{"announcement", "pengumuman", "umumkan"}, Category: "Owner", Usage: ".announce <teks>", Help: "kirim pengumuman ke semua grup yang diikuti bot (khusus owner)."},
	{Name: "setsaweria", Aliases: []string{"setdonasi"}, Category: "Owner", Usage: ".setsaweria <link|username|reset>", Help: "atur link donasi Saweria (khusus owner)."},
}

var menuCategories = []struct {
	Name  string
	Emoji string
}{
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

// mainCommands adalah perintah penting yang tampil di menu ringkas.
var mainCommands = map[string]bool{
	"ping": true, "menu": true, "help": true, "reset": true, "tanya": true, "ringkas": true, "tts": true, "saran": true,
	"runtime": true, "owner": true, "donasi": true,
	"stiker": true, "toonce": true, "toqr": true,
	"ingatkan": true, "afk": true,
	"profile": true, "saldo": true, "daily": true, "transfer": true, "peringkat": true, "redeem": true, "pinjam": true, "bayar": true, "pinjaman": true, "invest": true, "tarikinvest": true, "pasar": true, "beli": true, "jual": true, "rampok": true, "misi": true, "toko": true, "belitoko": true,
	"tebak": true, "kuismath": true, "tebakgambar": true, "tebaklagu": true, "tebaktebakan": true, "kuis": true, "tictactoe": true, "suit": true, "werewolf": true,
	"blackjack": true, "slot": true, "roulette": true, "dadu": true, "koin": true, "tanding": true, "lotere": true,
	"download": true,
	"kick":     true, "add": true, "promote": true, "demote": true, "tagall": true, "groupsettings": true,
	"mode": true, "aichat": true, "setnamaai": true, "setpersonality": true, "backup": true, "addkoin": true, "buatredeem": true, "announce": true,
}

func menuToken(c commandInfo) string {
	if c.Menu != "" {
		return c.Menu
	}
	return "." + c.Name
}

// MenuText menampilkan menu ringkas; MenuText("lengkap") menampilkan semua perintah.
func MenuText(args ...string) string {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "lengkap", "full", "all", "semua":
			return fullMenuText()
		}
	}
	return simpleMenuText()
}

func simpleMenuText() string {
	var b strings.Builder
	b.WriteString("🤖 *Ashveil*\n")
	for _, cat := range menuCategories {
		var tokens []string
		for _, c := range commandList {
			if c.Category != cat.Name || !mainCommands[c.Name] {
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

func fullMenuText() string {
	var b strings.Builder
	b.WriteString("Semua perintah (.help <perintah> untuk cara pakai & alias):\n")
	for _, cat := range menuCategories {
		var tokens []string
		for _, c := range commandList {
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
func HelpText(name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.TrimPrefix(key, ".")
	if key == "" {
		return "", false
	}
	for _, c := range commandList {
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

func helpLine(c commandInfo) string {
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

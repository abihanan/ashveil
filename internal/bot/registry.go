package bot

import (
	"context"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"ashveil/internal/commands"
)

// cmdRequest adalah satu permintaan perintah yang diteruskan ke handler.
// Semua handler perintah menerima bentuk yang sama ini.
type cmdRequest struct {
	ctx     context.Context
	evt     *events.Message
	chat    types.JID
	args    string
	info    types.MessageInfo
	isGroup bool
	cmd     string // token perintah yang diketik, mis. "otime" atau "ping"
	mode    string // mode isi grup yang aktif saat perintah dijalankan
}

// cmdEntry adalah satu baris registry perintah: metadata menu/help dan handler-nya.
type cmdEntry struct {
	Info    commands.CommandInfo
	Handler func(b *bot, r *cmdRequest) error
}

// commandRegistry adalah satu-satunya tempat daftar perintah, alias, menu, dan
// handler; routing, .menu, .help, dan prompt AI semuanya membacanya.
var commandRegistry = []cmdEntry{
	{
		Info:    commands.CommandInfo{Name: "ping", Category: "AI & Info", Usage: ".ping", Help: "cek bot nyala.", Main: true},
		Handler: (*bot).handlePing,
	},
	{
		Info:    commands.CommandInfo{Name: "menu", Category: "AI & Info", Usage: ".menu [lengkap]", Help: "tampilkan daftar perintah ringkas (.menu lengkap untuk semua).", Main: true},
		Handler: (*bot).handleMenu,
	},
	{
		Info:    commands.CommandInfo{Name: "help", Category: "AI & Info", Usage: ".help [command]", Help: "bantuan singkat untuk satu perintah.", Main: true},
		Handler: (*bot).handleHelp,
	},
	{
		Info:    commands.CommandInfo{Name: "reset", Category: "AI & Info", Usage: ".reset", Help: "hapus riwayat chat AI kamu di chat ini.", Main: true},
		Handler: (*bot).handleReset,
	},
	{
		Info:    commands.CommandInfo{Name: "tanya", Category: "AI & Info", Usage: ".tanya <pertanyaan>", Help: "tanya AI tentang gambar (kirim gambar dengan caption .tanya, atau reply gambar).", Main: true},
		Handler: (*bot).handleTanya,
	},
	{
		Info:    commands.CommandInfo{Name: "ringkas", Category: "AI & Info", Usage: ".ringkas <teks>", Help: "ringkas teks atau pesan yang di-reply.", Main: true},
		Handler: (*bot).handleRingkas,
	},
	{
		Info:    commands.CommandInfo{Name: "cari", Aliases: []string{"search"}, Category: "AI & Info", Usage: ".cari <kata kunci>", Help: "cari informasi di web lewat SearxNG.", Main: true},
		Handler: (*bot).handleCari,
	},
	{
		Info:    commands.CommandInfo{Name: "tts", Category: "AI & Info", Usage: ".tts <teks>", Help: "jadikan teks sebagai pesan suara (atau reply teksnya; maks. 500 karakter).", Main: true},
		Handler: (*bot).handleTTS,
	},
	{
		Info:    commands.CommandInfo{Name: "saran", Category: "AI & Info", Usage: ".saran <saran>", Help: "kirim saran untuk pemilik bot lewat chat pribadi; disampaikan mulai jam 21:00 WIB.", Main: true},
		Handler: (*bot).handleSaran,
	},
	{
		Info:    commands.CommandInfo{Name: "runtime", Aliases: []string{"rt"}, Category: "AI & Info", Usage: ".runtime", Help: "lihat lama bot berjalan.", Main: true},
		Handler: (*bot).handleRuntime,
	},
	{
		Info:    commands.CommandInfo{Name: "changelog", Aliases: []string{"update", "riwayat"}, Category: "AI & Info", Usage: ".changelog [jumlah]", Help: "ringkasan update terbaru dari commit git (default 10, maks. 20).", Main: true},
		Handler: (*bot).handleChangelog,
	},
	{
		Info:    commands.CommandInfo{Name: "owner", Category: "AI & Info", Usage: ".owner", Help: "kirim kontak pemilik bot.", Main: true},
		Handler: (*bot).handleOwnerContact,
	},
	{
		Info:    commands.CommandInfo{Name: "donasi", Aliases: []string{"donate", "saweria", "support"}, Category: "AI & Info", Usage: ".donasi", Help: "dukung bot lewat Saweria (link + QR).", Main: true},
		Handler: (*bot).handleDonasi,
	},
	{
		Info:    commands.CommandInfo{Name: "profilai", Aliases: []string{"aiprofile", "aiprofil"}, Category: "AI & Info", Usage: ".profilai nama|suka|catatan|hapus", Help: "atur profil AI kamu (nama panggilan, preferensi, catatan) yang diingat AI."},
		Handler: (*bot).handleProfileAI,
	},
	{
		Info:    commands.CommandInfo{Name: "stiker", Aliases: []string{"sticker", "s"}, Category: "Stiker & Konversi", Menu: ".sticker/.stiker/.s", Usage: ".sticker [gif|suara]", Help: "jadikan gambar atau video (maks. 10 detik) sebagai stiker (caption atau reply, mis. .stiker). Untuk video bersuara bot menawarkan pilihan 1 = stiker biasa (GIF) atau 2 = stiker bersuara; bisa juga langsung .sticker gif / .sticker suara.", Main: true},
		Handler: (*bot).handleSticker,
	},
	{
		Info:    commands.CommandInfo{Name: "setexif", Aliases: []string{"exif"}, Category: "Stiker & Konversi", Usage: ".setexif packname|author", Help: "atur watermark stiker (khusus owner)."},
		Handler: (*bot).handleSetExif,
	},
	{
		Info:    commands.CommandInfo{Name: "toonce", Aliases: []string{"toviewonce"}, Category: "Stiker & Konversi", Usage: ".toonce", Help: "kirim ulang gambar/video sebagai sekali lihat (caption atau reply).", Main: true},
		Handler: (*bot).handleToOnce,
	},
	{
		Info:    commands.CommandInfo{Name: "toqr", Category: "Stiker & Konversi", Usage: ".toqr <teks>", Help: "ubah teks/link jadi gambar QR.", Main: true},
		Handler: (*bot).handleToQR,
	},
	{
		Info:    commands.CommandInfo{Name: "ingatkan", Category: "Utilitas", Usage: ".ingatkan <waktu> <pesan>", Help: "atur pengingat (HH:MM, 10m, 2j).", Main: true},
		Handler: (*bot).handleIngatkan,
	},
	{
		Info:    commands.CommandInfo{Name: "afk", Category: "Utilitas", Usage: ".afk [alasan]", Help: "tandai sedang AFK; otomatis kembali saat kamu mengirim pesan.", Main: true},
		Handler: (*bot).handleAFK,
	},
	{
		Info:    commands.CommandInfo{Name: "profile", Aliases: []string{"profil"}, Category: "Ekonomi", Usage: ".profile [@member]", Help: "lihat profil: saldo, peringkat, statistik game/judi, AFK, dan profil AI.", Main: true},
		Handler: (*bot).handleProfile,
	},
	{
		Info:    commands.CommandInfo{Name: "saldo", Category: "Ekonomi", Usage: ".saldo", Help: "lihat saldo koin kamu.", Main: true},
		Handler: (*bot).handleSaldo,
	},
	{
		Info:    commands.CommandInfo{Name: "mutasi", Aliases: []string{"transaksi"}, Category: "Ekonomi", Usage: ".mutasi [jumlah]", Help: "lihat mutasi koin kamu terakhir (default 10, maks 20).", Main: true},
		Handler: (*bot).handleMutasi,
	},
	{
		Info:    commands.CommandInfo{Name: "bank", Aliases: []string{"tabungan", "nabung"}, Category: "Ekonomi", Usage: ".bank [setor|tarik <jumlah>]", Help: "tabungan koin yang aman dari rampok; setor/tarik dari dompet.", Main: true},
		Handler: (*bot).handleBank,
	},
	{
		Info:    commands.CommandInfo{Name: "daily", Category: "Ekonomi", Usage: ".daily", Help: "klaim koin harian (sekali sehari WIB); hadiah + bonus streak harian, reset kalau bolos.", Main: true},
		Handler: (*bot).handleDaily,
	},
	{
		Info:    commands.CommandInfo{Name: "job", Aliases: []string{"kerja", "dailyjob"}, Category: "Ekonomi", Usage: ".job | .job ambil | .job klaim", Help: "lihat pekerjaan harian atau ambil pekerjaan baru (.job ambil) atau klaim hadiah (.job klaim).", Main: true},
		Handler: (*bot).handleDailyJob,
	},
	{
		Info:    commands.CommandInfo{Name: "transfer", Category: "Ekonomi", Usage: ".transfer @member 100", Help: "kirim koin ke pengguna lain (bisa juga reply pesan atau pakai nomor).", Main: true},
		Handler: (*bot).handleTransfer,
	},
	{
		Info:    commands.CommandInfo{Name: "peringkat", Category: "Ekonomi", Usage: ".peringkat", Help: "10 pemilik koin terbanyak.", Main: true},
		Handler: (*bot).handlePeringkat,
	},
	{
		Info:    commands.CommandInfo{Name: "redeem", Aliases: []string{"tebus"}, Category: "Ekonomi", Usage: ".redeem <kode>", Help: "tukar kode redeem jadi koin.", Main: true},
		Handler: (*bot).handleRedeem,
	},
	{
		Info:    commands.CommandInfo{Name: "pajak", Aliases: []string{"tax", "pajakkaya"}, Category: "Ekonomi", Usage: ".pajak", Help: "cek aturan dan estimasi pajak kekayaan harian (koin > 100.000).", Main: true},
		Handler: (*bot).handlePajak,
	},
	{
		Info:    commands.CommandInfo{Name: "usaha", Aliases: []string{"bisnis", "business"}, Category: "Ekonomi", Usage: ".usaha [beli <kode> | klaim]", Help: "buka usaha nyata (warung, kafe, laundry, sawit, properti) & panen hasil tiap jam.", Main: true},
		Handler: (*bot).handleUsaha,
	},
	{
		Info:    commands.CommandInfo{Name: "beliusaha", Aliases: []string{"buybiz"}, Category: "Ekonomi", Usage: ".beliusaha <kode>", Help: "beli atau tambah unit usaha dari daftar .usaha."},
		Handler: (*bot).handleBeliUsaha,
	},
	{
		Info:    commands.CommandInfo{Name: "klaimusaha", Aliases: []string{"panen", "claimusaha"}, Category: "Ekonomi", Usage: ".klaimusaha", Help: "panen seluruh hasil usaha yang terkumpul."},
		Handler: (*bot).handleClaimUsaha,
	},
	{
		Info:    commands.CommandInfo{Name: "pinjam", Aliases: []string{"loan", "hutang"}, Category: "Ekonomi", Usage: ".pinjam <jumlah> [tenggat] | konfirmasi <kode> | batal", Help: "pinjam koin dari kas hasil judi bot dengan verifikasi 2 langkah (bunga 10%, tenggat 1j-7h).", Main: true},
		Handler: (*bot).handlePinjam,
	},
	{
		Info:    commands.CommandInfo{Name: "bayar", Aliases: []string{"cicil", "lunas", "bayarpinjam"}, Category: "Ekonomi", Usage: ".bayar [jumlah]", Help: "cicil atau lunasi pinjaman koin (kosongkan untuk lunas).", Main: true},
		Handler: (*bot).handleBayar,
	},
	{
		Info:    commands.CommandInfo{Name: "pinjaman", Aliases: []string{"kas", "cekpinjam"}, Category: "Ekonomi", Usage: ".pinjaman", Help: "lihat kas pinjaman bot dan status pinjaman aktifmu.", Main: true},
		Handler: (*bot).handlePinjaman,
	},
	{
		Info:    commands.CommandInfo{Name: "invest", Aliases: []string{"investasi", "deposito", "dep"}, Category: "Ekonomi", Usage: ".invest <jumlah> [tenggat]", Help: "investasikan maks. 70% saldo ke kas bot (tenor 1j-7h, hasil 2%-10%).", Main: true},
		Handler: (*bot).handleInvest,
	},
	{
		Info:    commands.CommandInfo{Name: "tarikinvest", Aliases: []string{"cairinvest", "tarikdep", "cairkan"}, Category: "Ekonomi", Usage: ".tarikinvest", Help: "cairkan investasi (tarik sebelum jatuh tempo menghanguskan hasil).", Main: true},
		Handler: (*bot).handleWithdrawInvest,
	},
	{
		Info:    commands.CommandInfo{Name: "pasar", Aliases: []string{"market", "saham", "portofolio", "porto"}, Category: "Ekonomi", Usage: ".pasar", Help: "lihat harga aset (ASH/VEIL/GOLD/SILV/OIL/FOOD/GEM) yang update tiap 30 menit dan portofoliomu.", Main: true},
		Handler: (*bot).handlePasar,
	},
	{
		Info:    commands.CommandInfo{Name: "keuangan", Aliases: []string{"finance", "pengelola"}, Category: "Ekonomi", Usage: ".keuangan [langganan <dasar|ahli|sultan>|rekomendasi [aset]]", Help: "pengelola keuangan langganan (mulai 1.000.000 koin/30 hari): rekomendasi aset dari tren harga, paket Ahli ke atas juga menyarankan portofoliomu.", Main: true},
		Handler: (*bot).handleKeuangan,
	},
	{
		Info:    commands.CommandInfo{Name: "alert", Aliases: []string{"alertharga", "pricealert"}, Category: "Ekonomi", Usage: ".alert <aset> <atas|bawah> <harga>", Help: "pasang alert harga satu kali; bot mengirim pesan ke chat ini saat harga aset menyentuh target.", Main: true},
		Handler: (*bot).handleAlert,
	},
	{
		Info:    commands.CommandInfo{Name: "alerts", Category: "Ekonomi", Usage: ".alerts", Help: "lihat alert harga aktif milikmu.", Main: true},
		Handler: (*bot).handleAlerts,
	},
	{
		Info:    commands.CommandInfo{Name: "hapusalert", Category: "Ekonomi", Usage: ".hapusalert <id>", Help: "hapus alert harga berdasarkan ID dari .alerts.", Main: true},
		Handler: (*bot).handleHapusAlert,
	},
	{
		Info:    commands.CommandInfo{Name: "beli", Aliases: []string{"belisaham", "buy"}, Category: "Ekonomi", Usage: ".beli <aset> <jumlah|all>", Help: "beli unit aset di pasar (.pasar).", Main: true},
		Handler: (*bot).handleBeli,
	},
	{
		Info:    commands.CommandInfo{Name: "jual", Aliases: []string{"jualsaham", "sell"}, Category: "Ekonomi", Usage: ".jual <aset> <jumlah|all>", Help: "jual unit aset yang kamu miliki.", Main: true},
		Handler: (*bot).handleJual,
	},
	{
		Info:    commands.CommandInfo{Name: "rampok", Aliases: []string{"rob", "copet", "maling"}, Category: "Ekonomi", Usage: ".rampok @member", Help: "coba curi koin member di grup (gagal = denda masuk kas bot).", Main: true},
		Handler: (*bot).handleRampok,
	},
	{
		Info:    commands.CommandInfo{Name: "misi", Aliases: []string{"missions", "quest"}, Category: "Ekonomi", Usage: ".misi [klaim]", Help: "lihat progres misi harian atau klaim hadiahnya (.misi klaim).", Main: true},
		Handler: (*bot).handleMisi,
	},
	{
		Info:    commands.CommandInfo{Name: "klaimmisi", Aliases: []string{"claimmisi"}, Category: "Ekonomi", Usage: ".klaimmisi", Help: "klaim semua hadiah misi harian yang sudah selesai."},
		Handler: (*bot).handleClaimMisi,
	},
	{
		Info:    commands.CommandInfo{Name: "toko", Aliases: []string{"shop", "store"}, Category: "Ekonomi", Usage: ".toko [beli <kode>]", Help: "lihat daftar gelar profil & item toko.", Main: true},
		Handler: (*bot).handleToko,
	},
	{
		Info:    commands.CommandInfo{Name: "belitoko", Aliases: []string{"buyitem", "beligelar"}, Category: "Ekonomi", Usage: ".belitoko <kode>", Help: "beli gelar atau item dari .toko.", Main: true},
		Handler: (*bot).handleBeliToko,
	},
	{
		Info:    commands.CommandInfo{Name: "nyerah", Aliases: []string{"surrender", "menyerah"}, Category: "Game", Usage: ".nyerah", Help: "menyerah dari game solo yang sedang dimainkan; jawaban dibocorkan dan taruhan hangus. Bisa juga ketik nyerah sebagai jawaban.", Main: true},
		Handler: (*bot).handleSurrender,
	},
	{
		Info:    commands.CommandInfo{Name: "tebak", Category: "Game", Usage: ".tebak [mudah|sedang|sulit|jawaban]", Help: "game tebak kata; level di argumen pertama saat mulai (default sedang).", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebak") },
	},
	{
		Info:    commands.CommandInfo{Name: "kuismath", Aliases: []string{"math"}, Category: "Game", Usage: ".kuismath [mudah|sedang|sulit|jawaban]", Help: "game soal matematika per level: aritmetika, aljabar, geometri, persen, kecepatan, rata-rata, pecahan; jawaban angka bulat/desimal; di grup jadi lobi bersama.", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "kuismath") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakangka", Category: "Game", Usage: ".tebakangka [mudah|sedang|sulit|angka]", Help: "game tebak angka per level rentang 1-50 / 1-100 / 1-1000."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakangka") },
	},
	{
		Info:    commands.CommandInfo{Name: "katla", Category: "Game", Usage: ".katla [mudah|sedang|sulit|kata]", Help: "game tebak kata 5 huruf; level mengatur jumlah kesempatan (8/6/4)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "katla") },
	},
	{
		Info:    commands.CommandInfo{Name: "hangman", Category: "Game", Usage: ".hangman [mudah|sedang|sulit|huruf/kata]", Help: "game hangman per level kata & kesempatan salah."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "hangman") },
	},
	{
		Info:    commands.CommandInfo{Name: "family100", Category: "Game", Usage: ".family100 [mudah|sedang|sulit|jawaban]", Help: "game family 100; level sulit membatasi jawaban salah."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "family100") },
	},
	{
		Info:    commands.CommandInfo{Name: "kuis", Aliases: []string{"trivia"}, Category: "Game", Usage: ".kuis [mudah|sedang|sulit|A-D]", Help: "kuis pilihan ganda per level; di grup jadi lobi bersama (.kuis join, .kuis start, siapa cepat benar menang; tiap pemain punya jatah salah per level).", Main: true},
		Handler: (*bot).handleKuis,
	},
	{
		Info:    commands.CommandInfo{Name: "caklontong", Aliases: []string{"lontong"}, Category: "Game", Usage: ".caklontong [mudah|sedang|sulit|jawaban]", Help: "tebak-tebakan caklontong; level mengatur kesempatan (5/3/1)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "caklontong") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakemoji", Aliases: []string{"emoji"}, Category: "Game", Usage: ".tebakemoji [mudah|sedang|sulit|jawaban]", Help: "tebak kata/frasa dari emoji; level mengatur kesempatan (5/3/1)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakemoji") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakbendera", Aliases: []string{"bendera"}, Category: "Game", Usage: ".tebakbendera [mudah|sedang|sulit|negara]", Help: "tebak negara dari bendera; level mengatur kesempatan (5/3/1)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakbendera") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakgambar", Category: "Game", Usage: ".tebakgambar [mudah|sedang|sulit|jawaban]", Help: "tebak gambar dari foto; level mengatur kesempatan (5/3/1).", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakgambar") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakkata", Category: "Game", Usage: ".tebakkata [mudah|sedang|sulit|jawaban]", Help: "tebak kata dari petunjuk kata-kata; level mengatur kesempatan."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakkata") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakkalimat", Category: "Game", Usage: ".tebakkalimat [mudah|sedang|sulit|jawaban]", Help: "tebak kalimat yang belum lengkap; level mengatur kesempatan."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakkalimat") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebaklagu", Aliases: []string{"tebaklirik"}, Category: "Game", Usage: ".tebaklagu [mudah|sedang|sulit|jawaban]", Help: "tebak judul lagu dari potongan lirik; level mengatur kesempatan.", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebaklagu") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebaktebakan", Category: "Game", Usage: ".tebaktebakan [mudah|sedang|sulit|jawaban]", Help: "tebak-tebakan lucu; level mengatur kesempatan (5/3/1).", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebaktebakan") },
	},
	{
		Info:    commands.CommandInfo{Name: "tekateki", Category: "Game", Usage: ".tekateki [mudah|sedang|sulit|jawaban]", Help: "teka-teki; level mengatur kesempatan (5/3/1)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tekateki") },
	},
	{
		Info:    commands.CommandInfo{Name: "asahotak", Category: "Game", Usage: ".asahotak [mudah|sedang|sulit|jawaban]", Help: "soal asah otak; level mengatur kesempatan."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "asahotak") },
	},
	{
		Info:    commands.CommandInfo{Name: "siapakahaku", Category: "Game", Usage: ".siapakahaku [mudah|sedang|sulit|jawaban]", Help: "tebak aku dari deskripsi; level mengatur kesempatan."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "siapakahaku") },
	},
	{
		Info:    commands.CommandInfo{Name: "susunkata", Category: "Game", Usage: ".susunkata [mudah|sedang|sulit|jawaban]", Help: "susun huruf acak jadi kata yang benar; level mengatur kesempatan."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "susunkata") },
	},
	{
		Info:    commands.CommandInfo{Name: "kuiskimia", Aliases: []string{"kimia"}, Category: "Game", Usage: ".kuiskimia [mudah|sedang|sulit|jawaban]", Help: "kuis kimia campuran hitungan mol/konsentrasi/pH/STP dan pilihan ganda konsep unsur, rumus, konfigurasi, ikatan, asam-basa; di grup jadi lobi bersama.", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "kuiskimia") },
	},
	{
		Info:    commands.CommandInfo{Name: "kuiscoding", Aliases: []string{"coding", "kuiscode", "devquiz", "ngoding"}, Category: "Game", Usage: ".kuiscoding [mudah|sedang|sulit|A-D]", Help: "kuis pemrograman (Go, Python, JS, SQL, Git, Big-O, arsitektur & debugging).", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "kuiscoding") },
	},
	{
		Info:    commands.CommandInfo{Name: "tebakkabupaten", Category: "Game", Usage: ".tebakkabupaten [mudah|sedang|sulit|jawaban]", Help: "tebak kabupaten/kota dari gambar lambang/tempat; level mengatur kesempatan."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleGame(r, "tebakkabupaten") },
	},
	{
		Info:    commands.CommandInfo{Name: "tictactoe", Aliases: []string{"ttt", "ttc"}, Category: "Game", Usage: ".tictactoe [mudah|sedang|sulit|1-9] / .tictactoe @lawan [taruhan]", Help: "tic-tac-toe melawan bot per level; di grup bisa duel lawan member (tag/reply, lawan ketik .ttt terima atau .ttt tolak, boleh taruhan).", Main: true},
		Handler: (*bot).handleTicTacToe,
	},
	{
		Info:    commands.CommandInfo{Name: "suit", Category: "Game", Usage: ".suit batu|gunting|kertas", Help: "suit melawan bot; di grup jadi suit serentak (.suit start oleh host, pemenang pilihan yang mengalahkan semua pilihan lain).", Main: true},
		Handler: (*bot).handleSuit,
	},
	{
		Info:    commands.CommandInfo{Name: "werewolf", Aliases: []string{"ww"}, Category: "Game", Usage: ".werewolf [join|start|kill|vote|status|cancel]", Help: "game werewolf grup (min. 3 pemain, peran dikirim lewat chat pribadi).", Main: true},
		Handler: (*bot).handleWerewolf,
	},
	{
		Info:    commands.CommandInfo{Name: "blackjack", Aliases: []string{"bj", "21"}, Category: "Judi", Usage: ".bj <taruhan> / .bj hit|stand|batal", Help: "blackjack melawan dealer (taruhan koin); di grup jadi meja bersama (.bj join, .bj start).", Main: true},
		Handler: (*bot).handleBlackjack,
	},
	{
		Info:    commands.CommandInfo{Name: "slot", Category: "Judi", Usage: ".slot <taruhan> / .slot join <taruhan> / .slot start", Help: "slot 3 reel (taruhan koin); di grup jadi meja bersama, reel diputar per pemain.", Main: true},
		Handler: (*bot).handleSlot,
	},
	{
		Info:    commands.CommandInfo{Name: "roulette", Aliases: []string{"roul", "rolet"}, Category: "Judi", Usage: ".roulette <taruhan> merah|hitam|hijau|<angka> / join / start", Help: "roulette 0-36 (taruhan koin); di grup jadi meja bersama dengan satu hasil untuk semua.", Main: true},
		Handler: (*bot).handleRoulette,
	},
	{
		Info:    commands.CommandInfo{Name: "dadu", Aliases: []string{"dice"}, Category: "Judi", Usage: ".dadu <taruhan> <1-6> / join / start", Help: "tebak hasil dadu, menang x5 (taruhan koin); di grup jadi meja bersama dengan satu hasil untuk semua.", Main: true},
		Handler: (*bot).handleDadu,
	},
	{
		Info:    commands.CommandInfo{Name: "koin", Aliases: []string{"coinflip", "flip"}, Category: "Judi", Usage: ".koin <taruhan> angka|gambar / join / start", Help: "lempar koin, menang x2 (taruhan koin); di grup jadi meja bersama dengan satu hasil untuk semua.", Main: true},
		Handler: (*bot).handleKoin,
	},
	{
		Info:    commands.CommandInfo{Name: "tanding", Aliases: []string{"pvp", "tantang", "suitpvp"}, Category: "Judi", Usage: ".tanding suit|koin|dadu @lawan <taruhan> [pilihan]", Help: "taruhan PvP di grup; lawan ketik .tanding terima [pilihan] atau .tanding tolak.", Main: true},
		Handler: (*bot).handlePvp,
	},
	{
		Info:    commands.CommandInfo{Name: "lotere", Aliases: []string{"lottery", "undian"}, Category: "Judi", Usage: ".lotere <harga_tiket> | join [jumlah] | undi | batal", Help: "undian lotere grup; pemenang acak ambil pot (fee 5% ke kas bot).", Main: true},
		Handler: (*bot).handleLotere,
	},
	{
		Info:    commands.CommandInfo{Name: "addmedia", Category: "Media & Download", Usage: ".addmedia <nama>", Help: "simpan media dengan nama pemicu (khusus owner)."},
		Handler: (*bot).handleAddMedia,
	},
	{
		Info:    commands.CommandInfo{Name: "delmedia", Category: "Media & Download", Usage: ".delmedia <nama>", Help: "hapus media tersimpan (khusus owner)."},
		Handler: (*bot).handleDelMedia,
	},
	{
		Info:    commands.CommandInfo{Name: "listmedia", Category: "Media & Download", Usage: ".listmedia", Help: "daftar media tersimpan (khusus owner)."},
		Handler: (*bot).handleListMedia,
	},
	{
		Info:    commands.CommandInfo{Name: "download", Category: "Media & Download", Usage: ".download <link>", Help: "unduh media dari link http(s) (maks. 50 MB).", Main: true},
		Handler: (*bot).handleDownload,
	},
	{
		Info:    commands.CommandInfo{Name: "kick", Category: "Admin Grup", Usage: ".kick @member", Help: "keluarkan member dari grup (admin grup, bot harus admin).", Main: true},
		Handler: (*bot).handleKick,
	},
	{
		Info:    commands.CommandInfo{Name: "add", Category: "Admin Grup", Usage: ".add 628xxxx", Help: "tambahkan nomor ke grup (admin grup, bot harus admin).", Main: true},
		Handler: (*bot).handleAdd,
	},
	{
		Info:    commands.CommandInfo{Name: "promote", Aliases: []string{"prom"}, Category: "Admin Grup", Usage: ".promote @member", Help: "angkat member jadi admin (admin grup, bot harus admin).", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { r.cmd = "promote"; return b.handleRole(r) },
	},
	{
		Info:    commands.CommandInfo{Name: "demote", Aliases: []string{"dem"}, Category: "Admin Grup", Usage: ".demote @member", Help: "turunkan admin grup (admin grup, bot harus admin).", Main: true},
		Handler: func(b *bot, r *cmdRequest) error { r.cmd = "demote"; return b.handleRole(r) },
	},
	{
		Info:    commands.CommandInfo{Name: "tagall", Aliases: []string{"tag"}, Category: "Admin Grup", Usage: ".tagall <pesan>", Help: "tag semua member grup (admin grup, bot harus admin).", Main: true},
		Handler: (*bot).handleTagAll,
	},
	{
		Info:    commands.CommandInfo{Name: "setname", Aliases: []string{"sname", "setsubject"}, Category: "Admin Grup", Usage: ".setname <nama>", Help: "ganti nama grup (admin grup, bot harus admin)."},
		Handler: (*bot).handleSetName,
	},
	{
		Info:    commands.CommandInfo{Name: "setdesc", Aliases: []string{"sdesc", "setdesk"}, Category: "Admin Grup", Usage: ".setdesc <deskripsi>", Help: "ganti deskripsi grup (admin grup, bot harus admin)."},
		Handler: (*bot).handleSetDesc,
	},
	{
		Info:    commands.CommandInfo{Name: "setppgroup", Aliases: []string{"setppgrup", "setppgc", "spgc"}, Category: "Admin Grup", Usage: ".setppgroup", Help: "ganti foto grup dari gambar (caption/reply; admin grup, bot harus admin)."},
		Handler: (*bot).handleSetPPGroup,
	},
	{
		Info:    commands.CommandInfo{Name: "editinfo", Aliases: []string{"einfo"}, Category: "Admin Grup", Usage: ".editinfo open|close", Help: "izinkan/tutup edit info grup (admin grup, bot harus admin)."},
		Handler: (*bot).handleEditInfo,
	},
	{
		Info:    commands.CommandInfo{Name: "linkgroup", Aliases: []string{"linkgrup", "linkgc", "lgc"}, Category: "Admin Grup", Usage: ".linkgroup", Help: "lihat link undangan grup (admin grup, bot harus admin)."},
		Handler: (*bot).handleLinkGroup,
	},
	{
		Info:    commands.CommandInfo{Name: "revoke", Aliases: []string{"resetlink"}, Category: "Admin Grup", Usage: ".revoke", Help: "reset link undangan grup (admin grup, bot harus admin)."},
		Handler: (*bot).handleRevoke,
	},
	{
		Info:    commands.CommandInfo{Name: "group", Aliases: []string{"grup"}, Category: "Admin Grup", Usage: ".group open|close", Help: "buka/tutup grup untuk semua member (admin grup, bot harus admin)."},
		Handler: (*bot).handleGroupOpenClose,
	},
	{
		Info:    commands.CommandInfo{Name: "opentime", Aliases: []string{"otime"}, Category: "Admin Grup", Usage: ".opentime <durasi>", Help: "buka grup otomatis setelah durasi (mis. 10 menit)."},
		Handler: (*bot).handleOpenCloseTime,
	},
	{
		Info:    commands.CommandInfo{Name: "closetime", Aliases: []string{"ctime"}, Category: "Admin Grup", Usage: ".closetime <durasi>", Help: "tutup grup otomatis setelah durasi (mis. 1 jam)."},
		Handler: (*bot).handleOpenCloseTime,
	},
	{
		Info:    commands.CommandInfo{Name: "groupsettings", Aliases: []string{"gs"}, Category: "Admin Grup", Usage: ".groupsettings <game|media|ai> <on|off>", Help: "atur fitur grup: game, media, atau balasan chat AI (admin grup/owner).", Main: true},
		Handler: (*bot).handleGroupSettings,
	},
	{
		Info:    commands.CommandInfo{Name: "setmode", Category: "Admin Grup", Usage: ".setmode [nama]", Help: "lihat atau ganti mode isi grup ini (admin grup/owner).", Main: true},
		Handler: (*bot).handleSetMode,
	},
	{
		Info:    commands.CommandInfo{Name: "listonline", Aliases: []string{"lon", "liston"}, Category: "Admin Grup", Usage: ".listonline", Help: "lihat member yang sedang online (admin grup)."},
		Handler: (*bot).handleListOnline,
	},
	{
		Info:    commands.CommandInfo{Name: "mode", Category: "Owner", Usage: ".mode public|self", Help: "mode bot: public atau self (khusus owner).", Main: true},
		Handler: (*bot).handleMode,
	},
	{
		Info:    commands.CommandInfo{Name: "autoread", Aliases: []string{"aread"}, Category: "Owner", Usage: ".autoread on|off", Help: "centang otomatis pesan masuk (khusus owner)."},
		Handler: (*bot).handleAutoread,
	},
	{
		Info:    commands.CommandInfo{Name: "aichat", Aliases: []string{"ai"}, Category: "Owner", Usage: ".aichat on|off | .aichat tts on|off", Help: "nyalakan/matikan balasan chat AI di semua chat; 'tts on/off' mengatur balasan chat AI sebagai pesan suara atau teks (khusus owner).", Main: true},
		Handler: (*bot).handleAIChat,
	},
	{
		Info:    commands.CommandInfo{Name: "setnamaai", Aliases: []string{"setainama", "ainama"}, Category: "Owner", Usage: ".setnamaai <nama1>, <nama2> | reset", Help: "atur nama AI, bisa lebih dari satu (pisahkan koma, maks. 5); 'reset' kembali ke NAMABOT (khusus owner).", Main: true},
		Handler: (*bot).handleAINames,
	},
	{
		Info:    commands.CommandInfo{Name: "setpersonality", Aliases: []string{"setkepribadian", "persona", "setpersona"}, Category: "Owner", Usage: ".setpersonality <nama> <kepribadian> | <nama> hapus | reset | reload", Help: "atur kepribadian AI untuk tiap nama (maks. 300 karakter via perintah); 'reload' memuat folder personalities/<nama>.md atau personalities.md (menimpa perintah untuk nama yang sama) (khusus owner).", Main: true},
		Handler: (*bot).handleAIPersonality,
	},
	{
		Info:    commands.CommandInfo{Name: "restart", Aliases: []string{"rs"}, Category: "Owner", Usage: ".restart", Help: "restart bot (khusus owner)."},
		Handler: (*bot).handleRestart,
	},
	{
		Info:    commands.CommandInfo{Name: "shutdown", Aliases: []string{"sd"}, Category: "Owner", Usage: ".shutdown", Help: "matikan bot (khusus owner)."},
		Handler: (*bot).handleShutdown,
	},
	{
		Info:    commands.CommandInfo{Name: "backup", Aliases: []string{"exportdata", "ambildata", "exp"}, Category: "Owner", Usage: ".backup", Help: "kirim zip data bot lewat chat pribadi (khusus owner).", Main: true},
		Handler: (*bot).handleBackup,
	},
	{
		Info:    commands.CommandInfo{Name: "block", Category: "Owner", Usage: ".block @member / 628xxxx", Help: "blokir kontak (khusus owner)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleBlock(r, true) },
	},
	{
		Info:    commands.CommandInfo{Name: "unblock", Category: "Owner", Usage: ".unblock @member / 628xxxx", Help: "buka blokir kontak (khusus owner)."},
		Handler: func(b *bot, r *cmdRequest) error { return b.handleBlock(r, false) },
	},
	{
		Info:    commands.CommandInfo{Name: "leave", Category: "Owner", Usage: ".leave", Help: "keluarkan bot dari grup ini (khusus owner)."},
		Handler: (*bot).handleLeave,
	},
	{
		Info:    commands.CommandInfo{Name: "status", Category: "Owner", Usage: ".status | .status <teks>", Help: "tanpa teks di chat pribadi tampilkan kesehatan bot (uptime, versi, koneksi WhatsApp, ukuran database, SearxNG); dengan teks/media kirim status WhatsApp (khusus owner)."},
		Handler: (*bot).handleStatus,
	},
	{
		Info:    commands.CommandInfo{Name: "setpp", Aliases: []string{"setppbot"}, Category: "Owner", Usage: ".setpp", Help: "ganti foto profil bot dari gambar (caption/reply; khusus owner)."},
		Handler: (*bot).handleSetPP,
	},
	{
		Info:    commands.CommandInfo{Name: "addkoin", Aliases: []string{"topup", "tambahkoin"}, Category: "Owner", Usage: ".addkoin @member 100", Help: "tambah koin ke pengguna lain (khusus owner).", Main: true},
		Handler: (*bot).handleAddCoins,
	},
	{
		Info:    commands.CommandInfo{Name: "buatredeem", Aliases: []string{"genredeem"}, Category: "Owner", Usage: ".buatredeem <koin> [maks pakai]", Help: "buat kode redeem koin (khusus owner).", Main: true},
		Handler: (*bot).handleCreateRedeem,
	},
	{
		Info:    commands.CommandInfo{Name: "listredeem", Category: "Owner", Usage: ".listredeem", Help: "daftar kode redeem (khusus owner)."},
		Handler: (*bot).handleListRedeem,
	},
	{
		Info:    commands.CommandInfo{Name: "hapusredeem", Aliases: []string{"delredeem"}, Category: "Owner", Usage: ".hapusredeem <kode>", Help: "hapus kode redeem (khusus owner)."},
		Handler: (*bot).handleDeleteRedeem,
	},
	{
		Info:    commands.CommandInfo{Name: "announce", Aliases: []string{"announcement", "pengumuman", "umumkan"}, Category: "Owner", Usage: ".announce <teks>", Help: "kirim pengumuman ke semua grup yang diikuti bot (khusus owner).", Main: true},
		Handler: (*bot).handleAnnounce,
	},
	{
		Info:    commands.CommandInfo{Name: "setsaweria", Aliases: []string{"setdonasi"}, Category: "Owner", Usage: ".setsaweria <link|username|reset>", Help: "atur link donasi Saweria (khusus owner)."},
		Handler: (*bot).handleSetSaweria,
	},
	{
		Info:    commands.CommandInfo{Name: "ban", Category: "Owner", Usage: ".ban @member [alasan] | reply | 628xxxx", Help: "ban pengguna dari bot secara permanen (khusus owner).", Main: true},
		Handler: (*bot).handleBan,
	},
	{
		Info:    commands.CommandInfo{Name: "unban", Category: "Owner", Usage: ".unban @member | reply | 628xxxx", Help: "cabut ban pengguna (khusus owner)."},
		Handler: (*bot).handleUnban,
	},
	{
		Info:    commands.CommandInfo{Name: "timeout", Aliases: []string{"tmo"}, Category: "Owner", Usage: ".timeout @member <durasi> [alasan]", Help: "timeout pengguna sementara (30s/10m/2h/7d, maks. 30 hari; khusus owner).", Main: true},
		Handler: (*bot).handleTimeout,
	},
	{
		Info:    commands.CommandInfo{Name: "untimeout", Aliases: []string{"unto", "untmo"}, Category: "Owner", Usage: ".untimeout @member | reply | 628xxxx", Help: "cabut timeout pengguna (khusus owner)."},
		Handler: (*bot).handleUntimeout,
	},
	{
		Info:    commands.CommandInfo{Name: "warn", Aliases: []string{"peringatkan"}, Category: "Owner", Usage: ".warn @member [alasan] | reply | 628xxxx", Help: "beri peringatan ke pengguna (khusus owner)."},
		Handler: (*bot).handleWarn,
	},
	{
		Info:    commands.CommandInfo{Name: "unwarn", Aliases: []string{"hapuswarn"}, Category: "Owner", Usage: ".unwarn @member | reply | 628xxxx", Help: "hapus semua peringatan pengguna (khusus owner)."},
		Handler: (*bot).handleUnwarn,
	},
	{
		Info:    commands.CommandInfo{Name: "warns", Aliases: []string{"warnings"}, Category: "Owner", Usage: ".warns @member | reply | 628xxxx", Help: "lihat peringatan pengguna (khusus owner)."},
		Handler: (*bot).handleWarns,
	},
	{
		Info:    commands.CommandInfo{Name: "listsanction", Aliases: []string{"daftarban", "listban"}, Category: "Owner", Usage: ".listsanction", Help: "lihat daftar user yang dibanned atau di-timeout (khusus owner).", Main: true},
		Handler: (*bot).handleListSanction,
	},
	{
		Info:    commands.CommandInfo{Name: "cekuser", Aliases: []string{"userinfo"}, Category: "Owner", Usage: ".cekuser @member | reply | 628xxxx", Help: "lihat status sanksi dan jumlah peringatan pengguna (khusus owner).", Main: true},
		Handler: (*bot).handleCheckUser,
	},
	{
		Info:    commands.CommandInfo{Name: "ekonomi", Aliases: []string{"economy"}, Category: "Owner", Usage: ".ekonomi [1|7|30]", Help: "lihat uang beredar, koin dicetak/ditarik, pajak, dan sumber koin terbesar pada rentang hari (khusus owner).", Main: true},
		Handler: (*bot).handleEkonomi,
	},
	{
		Info:    commands.CommandInfo{Name: "kasbot", Category: "Owner", Usage: ".kasbot [tambah|kurangi <jumlah>]", Help: "lihat dan ubah kas bot (khusus owner).", Main: true},
		Handler: (*bot).handleKasbot,
	},
	{
		Info:    commands.CommandInfo{Name: "tarikoin", Aliases: []string{"potongkoin"}, Category: "Owner", Usage: ".tarikoin @member 100", Help: "tarik koin dari dompet pengguna (khusus owner).", Main: true},
		Handler: (*bot).handleTarikKoin,
	},
	{
		Info:    commands.CommandInfo{Name: "setekonomi", Category: "Owner", Usage: ".setekonomi [daily|bonus|batasgame|pajak <angka>|faucet on|off|reset]", Help: "lihat/ubah setelan ekonomi: hadiah daily, bonus streak, batas game gratis, pajak, saklar faucet (khusus owner).", Main: true},
		Handler: (*bot).handleSetEkonomi,
	},
}

var (
	commandLookup   map[string]*cmdEntry
	commandInfoList []commands.CommandInfo
)

// init membangun lookup token -> entry dan metadata menu/help; memakai init
// supaya tidak terjadi initialization cycle dengan commandRegistry.
func init() {
	commandLookup = make(map[string]*cmdEntry, len(commandRegistry)*2)
	commandInfoList = make([]commands.CommandInfo, 0, len(commandRegistry))
	for i := range commandRegistry {
		e := &commandRegistry[i]
		commandLookup[e.Info.Name] = e
		for _, a := range e.Info.Aliases {
			commandLookup[a] = e
		}
		commandInfoList = append(commandInfoList, e.Info)
	}
	initModes()
}

// commandInfos mengembalikan metadata menu/help dari registry.
func commandInfos() []commands.CommandInfo {
	return commandInfoList
}

func (b *bot) handlePing(r *cmdRequest) error {
	return b.replyText(r.ctx, r.chat, r.evt, "pong")
}

func (b *bot) handleMenu(r *cmdRequest) error {
	return b.replyText(r.ctx, r.chat, r.evt, b.menuTextFor(r.mode, r.args))
}

func (b *bot) handleReset(r *cmdRequest) error {
	b.ai.Reset(historyKey(r.info))
	return b.replyText(r.ctx, r.chat, r.evt, "Riwayat chat sudah direset.")
}

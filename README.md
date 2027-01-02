# Codename Ashveil

Bot WhatsApp AI pribadi dan grup teman, ditulis dengan Go dan [whatsmeow](https://github.com/tulir/whatsmeow).

## Fitur

- **AI**: chat pribadi/grup (tag, reply, atau sebut nama AI; default `NAMABOT`), riwayat pendek, `.reset`, `.tanya` gambar (maks. 1 gambar dan 10 MB per permintaan), `.ringkas`, `.tts` (teks jadi pesan suara via OpenRouter Fish Audio; butuh `OPENROUTER_API_KEY`), asisten dari `data.md` (opsional, tidak ikut di-commit). Teks dibatasi 4000 karakter dan caption 1024 karakter; yang lebih panjang ditolak dengan pesan jelas. Profil AI per pengguna (`.profilai nama|suka|catatan|hapus`) diingat sebagai konteks data saat AI menjawab. Jika `SEARXNG_URL` diisi, AI bisa memakai tool `cari_web` otomatis saat butuh info terkini dan tool `baca_url` untuk membaca isi satu halaman langsung dengan go-readability v2 + html-to-markdown (isi dibersihkan dan dipotong maksimal 3000 rune, maksimal 2 putaran tool per jawaban), serta pengguna bisa memakai `.cari <kata kunci>`. Balasan chat AI bisa dimatikan global dengan `.aichat off` (owner; otomatis mengumumkan status AI ke semua grup) atau per grup dengan `.groupsettings ai off` (admin grup); perintah lain tetap jalan. Balasan chat AI juga bisa dikirim sebagai pesan suara dengan `.aichat tts on` (owner; jawaban panjang >500 karakter tetap teks, gagal TTS otomatis fallback ke teks). AI chat teks dan `.tanya` gambar dibatasi 30 permintaan per 10 menit per pengguna dan 90 per 10 menit per chat grup (owner bebas). Tool baca data untuk AI: `data_ekonomi` (saldo/bank/peringkat/mutasi; mutasi hanya milik sendiri), `data_profil` (statistik/gelar/AFK; pengguna lain hanya data publik di grup), `data_pribadi` (pinjaman/misi/investasi/portofolio/item milik pengirim saja), dan `data_pasar` (harga aset publik, portofolio sendiri, rekomendasi khusus pelanggan keuangan).
- **Stiker & konversi**: `.sticker`/`.stiker`/`.s` (gambar & video maks. 10 detik; video bersuara ditanya mau jadi stiker biasa/GIF atau stiker bersuara dengan suara dari video, atau langsung `.sticker gif` / `.sticker suara`), `.setexif`, `.toonce`, `.toqr`.
- **Utilitas**: `.ping`, `.menu` (menampilkan versi build), `.help`, `.runtime`, `.changelog [jumlah]` (alias `.update`/`.riwayat`; ringkasan commit git terbaru, default 10, maks. 20), `.owner`, `.ingatkan`, `.afk`, `.saran` (chat pribadi; dirangkum ke owner mulai jam 21:00 WIB).
- **Grup**: `kick`, `add`, `promote`, `demote`, `tagall`, `setname`, `setdesc`, `setppgroup`, `editinfo`, `linkgroup`, `revoke`, `group`, `opentime`, `closetime`, `groupsettings`, `listonline`.
- **Game**: `tebak`, `kuismath`, `tictactoe`, `suit`, `tebakangka`, `katla`, `hangman`, `family100`, `kuis`, `caklontong`, `tebakemoji`, `tebakbendera`, `tebakgambar`, `tebakkata`, `tebakkalimat`, `tebaklagu`, `tebaktebakan`, `tekateki`, `asahotak`, `siapakahaku`, `susunkata`, `tebakkimia`, `tebakkabupaten`, `werewolf` (peran dikirim lewat chat pribadi; aksi malam lewat chat pribadi bot). `kuismath` mencakup aritmetika, aljabar sederhana, geometri, persen/diskon, kecepatan-jarak-waktu, rata-rata, dan pecahan dengan jawaban angka bulat atau desimal. Di grup, `kuis` menjadi kuis bersama (`.kuis [mudah|sedang|sulit]`, `.kuis join`, `.kuis start`, siapa cepat jawab, tanpa taruhan, hadiah per level) dan `tictactoe` bisa duel lawan member (`.tictactoe @lawan [taruhan]`, lawan `.ttt terima` / `.ttt tolak`, giliran `.ttt <1-9>`). Semua game teks mendukung level mudah/sedang/sulit; hadiah 5/10/25 koin untuk game gratis dengan batas total 50 koin/hari per pengguna, sedangkan game bertaruh dibayar dari kas bot. Bank soal tebak* disimpan lokal (`internal/commands/gamedata/`, dari database publik BochilTeam).
- **Judi**: `.bj` (blackjack; di grup jadi meja bersama: `.bj <taruhan>` buka, `.bj join`, `.bj start`), `.slot`, `.roulette`, `.dadu`, `.koin`: memakai taruhan koin (saldo tidak cukup atau kas bot tidak cukup untuk hadiah maksimum = ditolak). Taruhan masuk kas bot dan hadiah dibayar dari kas bot.
- **PvP**: `.tanding suit|koin|dadu @lawan <taruhan> [pilihan]` di grup, lawan `.tanding terima [pilihan]` / `.tanding tolak` (alias `.suitpvp` untuk suit).
- **Ekonomi**: `.saldo`, `.daily` (75 koin/hari WIB + bonus streak 5 koin per hari beruntun sampai +30, reset kalau bolos), `.misi` (misi harian 20/40/30 koin), `.transfer`, `.peringkat`, `.profile [@member]` (saldo, peringkat, menang/kalah game & judi, status AFK; profil AI hanya terlihat oleh pemiliknya), `.redeem <kode>` (tukar kode redeem jadi koin). Pasar aset memakai harga acak tersimpan per 30 menit dengan spread beli +5% / jual -5% (aset ASH, VEIL, GOLD, SILV, OIL, FOOD, GEM); pembelian toko dan pasar masuk kas bot, penjualan aset dibayar dari kas bot. Harga tiap bucket disimpan sebagai riwayat untuk tren, dan `.alert <aset> <atas|bawah> <harga>` mengirim pesan ke chat pribadi saat target terpicu (`.alerts`, `.hapusalert <id>`). Pengelola keuangan adalah langganan berbayar koin (Dasar 1.000.000, Ahli 2.500.000, Sultan 5.000.000 koin per 30 hari) lewat `.keuangan langganan <paket>`; `.keuangan rekomendasi [aset]` memberi bacaan tren dan, untuk Ahli ke atas, saran portofolio. Backup otomatis harian (setelah 03:00 WIB) men-zip `ashveil.db` + `media/` ke `backups/` dengan rotasi 7 salinan terakhir.
- **Media**: `.addmedia`, `.delmedia`, `.listmedia` (owner); mengetik nama media akan membalas dengan medianya.
- **Downloader**: `.download <link>` via `yt-dlp` (http(s) saja, tolak jaringan lokal, maks. 50 MB, jeda 20 detik/pengguna). Cooldown per pengguna juga berlaku untuk stiker video (15 detik), `.tts` (10 detik), dan `.cari` (10 detik); pesan balasan menyebut sisa waktu tunggu.
- **Owner**: `.mode public|self`, `.autoread on|off`, `.aichat on|off`, `.setnamaai <nama1>, <nama2>` (bisa lebih dari satu nama AI; `.setnamaai reset` kembali ke `NAMABOT`), `.setpersonality <nama> <kepribadian>` (kepribadian per nama AI; `<nama> hapus` atau `reset`; `reload` memuat folder `personalities/` berisi satu file per nama AI, mis. `personalities/ashveil.md`, dan file lama `personalities.md` tetap didukung sebagai cadangan; isi file menjadi prompt utama nama itu dan menimpa kepribadian dari perintah, contoh di `personalities.example.md`), `.restart`, `.shutdown`, `.backup`/`.exportdata` (chat pribadi owner; tanpa sesi WhatsApp/`.env`/`auth`), `.block`, `.unblock`, `.leave`, `.status` (tanpa teks di chat pribadi owner menampilkan uptime, versi, koneksi WhatsApp, ukuran database, dan status SearxNG; dengan teks/media mengirim status WhatsApp), `.setpp`, `.addkoin @member 100` (tambah koin), `.buatredeem <koin> [maks pakai]`, `.listredeem`, `.hapusredeem <kode>`, `.ekonomi` (uang beredar, koin dicetak/ditarik hari ini, sumber koin terbesar), `.announce <teks>` (kirim pengumuman ke semua grup yang diikuti bot).
- **Manajemen user (owner)**: `.ban @member [alasan]`, `.unban`, `.timeout @member <durasi> [alasan]` (satuan `s`/`m`/`h`/`d`, maks. 30 hari), `.untimeout`, `.warn @member [alasan]`, `.unwarn`, `.warns`, `.listsanction`, `.cekuser @member`. Target bisa tag, reply, atau nomor. User yang dibanned/di-timeout diabaikan bot sampai sanksi dicabut atau timeout habis. Saat game solo berjalan, AI untuk pengirim itu dikunci; saat ada game aktif di grup (solo maupun multiplayer), AI dan `.cari`/`.tanya`/`.ringkas` dikunci untuk seluruh chat grup sampai game selesai supaya jawaban tidak bocor lewat reply ke pesan game.

Ketik `.menu` di WhatsApp untuk daftar lengkap dan `.help <perintah>` untuk bantuan satu perintah.

## Pasang

```bash
go mod download
```

## Konfigurasi

Salin `.env.example` ke `.env`, lalu isi `GEMINI_API_KEY`, `GEMINI_MODEL`, `NAMABOT` (default `Ashveil`), dan `OWNER_NUMBER`. `FFMPEG_PATH` dan `YTDLP_PATH` tidak perlu diisi selama binary ada di `bin/` (keduanya hanya override opsional kalau mau pakai binary dari lokasi lain). `OPENROUTER_API_KEY` wajib untuk `.tts` (chat AI tetap pakai Gemini); `OPENROUTER_TTS_MODEL`, `OPENROUTER_TTS_VOICE`, dan `TTS_TEMPO` (tempo bicara 0.5-2.0, 1 = normal) opsional. `SEARXNG_URL` opsional untuk pencarian web: isi base URL instance SearxNG self-host (mis. `http://127.0.0.1:8080`) dan pastikan format JSON aktif di `settings.yml` SearxNG (`search.formats: [html, json]`). Saat pencarian web aktif, AI juga bisa memakai tool `baca_url` yang mengambil halaman langsung dari VPS lewat go-readability v2 + html-to-markdown, jadi situs tujuan harus bisa diakses dari VPS.

## Kebutuhan

- `ffmpeg` (dengan encoder `libwebp_anim` dan `libopus`) untuk stiker video & stiker bersuara. Taruh binary portabel di `bin/ffmpeg.exe` (di-gitignore), atau isi `FFMPEG_PATH`, lalu `PATH`.
- `yt-dlp` untuk downloader. Taruh binary portabel di `bin/yt-dlp.exe` (di-gitignore), atau isi `YTDLP_PATH`.

## Jalankan

```bash
go run .
```

Saat pertama kali (sesi belum ada di `whatsmeow.db`), scan QR di terminal dari WhatsApp > Perangkat Tertaut. Sesi tersimpan di `whatsmeow.db`, jadi berikutnya tidak perlu scan lagi. Data bot (pengingat, AFK, media, game settings, koin) tersimpan di `ashveil.db`; media tersimpan di folder `media/`.

Catatan: `.restart` menjalankan ulang proses dari executable yang sedang berjalan; paling andal jika bot dijalankan dari binary hasil `go build`, bukan `go run .`. Saat berhenti lewat SIGTERM/SIGINT, `.shutdown`, atau `.restart`, bot berhenti menerima pesan baru, menunggu pesan yang sedang diproses sebentar, membersihkan state memori (cooldown, rampok, stiker tertunda, game kedaluwarsa), lalu menutup sesi WhatsApp dan database dengan rapi sebelum proses restart dijalankan. Beberapa fitur WhatsApp (`.toonce`, `.setpp`, `.status`, `setppgroup`, `listonline`) perlu dicek langsung dengan akun asli karena bergantung pada perilaku server WhatsApp.

## Tes

```bash
go test ./...
```

# Codename Ashveil

Bot WhatsApp AI pribadi dan grup teman, ditulis dengan Go dan [whatsmeow](https://github.com/tulir/whatsmeow).

## Fitur

- **AI**: chat pribadi/grup (tag, reply, atau sebut nama AI; default `NAMABOT`), riwayat pendek, `.reset`, `.tanya` gambar, `.ringkas`, asisten dari `data.md` (opsional, tidak ikut di-commit). Profil AI per pengguna (`.profilai nama|suka|catatan|hapus`) diingat sebagai konteks data saat AI menjawab. Balasan chat AI bisa dimatikan global dengan `.aichat off` (owner; otomatis mengumumkan status AI ke semua grup) atau per grup dengan `.groupsettings ai off` (admin grup); perintah lain tetap jalan.
- **Stiker & konversi**: `.sticker`/`.stiker`/`.s` (gambar & video maks. 10 detik), `.setexif`, `.toonce`, `.toqr`.
- **Utilitas**: `.ping`, `.menu`, `.help`, `.runtime`, `.owner`, `.ingatkan`, `.afk`.
- **Grup**: `kick`, `add`, `promote`, `demote`, `tagall`, `setname`, `setdesc`, `setppgroup`, `editinfo`, `linkgroup`, `revoke`, `group`, `opentime`, `closetime`, `groupsettings`, `listonline`.
- **Game**: `tebak`, `kuismath`, `tictactoe`, `suit`, `tebakangka`, `katla`, `hangman`, `family100`, `kuis`, `caklontong`, `tebakemoji`, `tebakbendera`, `werewolf` (peran dikirim lewat chat pribadi; aksi malam lewat chat pribadi bot).
- **Judi**: `.bj` (blackjack; di grup jadi meja bersama: `.bj <taruhan>` buka, `.bj join`, `.bj start`), `.slot`, `.roulette`, `.dadu`, `.koin` — memakai taruhan koin (saldo tidak cukup = ditolak).
- **PvP**: `.tanding suit|koin|dadu @lawan <taruhan> [pilihan]` di grup, lawan `.tanding terima [pilihan]` / `.tanding tolak` (alias `.suitpvp` untuk suit).
- **Ekonomi**: `.saldo`, `.daily` (100 koin/hari WIB), `.transfer`, `.peringkat`, `.profile [@member]` (saldo, peringkat, menang/kalah game & judi, status AFK; profil AI hanya terlihat oleh pemiliknya), `.redeem <kode>` (tukar kode redeem jadi koin); menang game dapat 10 koin.
- **Media**: `.addmedia`, `.delmedia`, `.listmedia` (owner); mengetik nama media akan membalas dengan medianya.
- **Downloader**: `.download <link>` via `yt-dlp` (http(s) saja, tolak jaringan lokal, maks. 50 MB, jeda 20 detik/pengguna).
- **Owner**: `.mode public|self`, `.autoread on|off`, `.aichat on|off`, `.setnamaai <nama1>, <nama2>` (bisa lebih dari satu nama AI; `.setnamaai reset` kembali ke `NAMABOT`), `.setpersonality <nama> <kepribadian>` (kepribadian per nama AI; `<nama> hapus` atau `reset`; `reload` memuat `personalities.md` — bagian `## NamaAI` menimpa kepribadian dari perintah, contoh di `personalities.example.md`, file aslinya tidak ikut di-commit), `.restart`, `.shutdown`, `.backup`/`.exportdata` (chat pribadi owner; tanpa sesi WhatsApp/`.env`/`auth`), `.block`, `.unblock`, `.leave`, `.status`, `.setpp`, `.addkoin @member 100` (tambah koin), `.buatredeem <koin> [maks pakai]`, `.listredeem`, `.hapusredeem <kode>`, `.announce <teks>` (kirim pengumuman ke semua grup yang diikuti bot).

Ketik `.menu` di WhatsApp untuk daftar lengkap dan `.help <perintah>` untuk bantuan satu perintah.

## Pasang

```bash
go mod download
```

## Konfigurasi

Salin `.env.example` ke `.env`, lalu isi `GEMINI_API_KEY`, `GEMINI_MODEL`, `NAMABOT` (default `Ashveil`), dan `OWNER_NUMBER`. `FFMPEG_PATH` dan `YTDLP_PATH` tidak perlu diisi selama binary ada di `bin/` (keduanya hanya override opsional kalau mau pakai binary dari lokasi lain).

## Kebutuhan

- `ffmpeg` (dengan encoder `libwebp_anim`) untuk stiker video. Taruh binary portabel di `bin/ffmpeg.exe` (di-gitignore), atau isi `FFMPEG_PATH`, lalu `PATH`.
- `yt-dlp` untuk downloader. Taruh binary portabel di `bin/yt-dlp.exe` (di-gitignore), atau isi `YTDLP_PATH`.

## Jalankan

```bash
go run .
```

Saat pertama kali (sesi belum ada di `whatsmeow.db`), scan QR di terminal dari WhatsApp > Perangkat Tertaut. Sesi tersimpan di `whatsmeow.db`, jadi berikutnya tidak perlu scan lagi. Data bot (pengingat, AFK, media, game settings, koin) tersimpan di `ashveil.db`; media tersimpan di folder `media/`.

Catatan: `.restart` menjalankan ulang proses dari executable yang sedang berjalan; paling andal jika bot dijalankan dari binary hasil `go build`, bukan `go run .`. Beberapa fitur WhatsApp (`.toonce`, `.setpp`, `.status`, `setppgroup`, `listonline`) perlu dicek langsung dengan akun asli karena bergantung pada perilaku server WhatsApp.

## Tes

```bash
go test ./...
```

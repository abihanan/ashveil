# PRD: Codename Ashveil

## Arah
Bot WhatsApp AI dengan Go + whatsmeow di project **Codename Ashveil** (module `ashveil`, folder target `C:\Home\Projects\ashveil`). Fitur diambil bertahap dari Arashi (JS) sebagai acuan perilaku. Data mulai dari kosong (tidak mengimpor data Arashi).

## Pengguna
Pemilik dan teman, lewat chat pribadi atau grup. Bot terbuka untuk siapa saja yang mengetahui nomornya (tanpa allowlist).

## MVP (urut pengerjaan)
| No | Fitur | Kriteria selesai |
|---|---|---|
| 1 | Koneksi whatsmeow, `.ping` | Login sekali, sesi tersimpan di `whatsmeow.db` dan bertahan setelah restart, dibalas `pong` |
| 2 | Chat AI | Pribadi: teks biasa dijawab. Grup: nama bot (`NAMABOT`, default `Ashveil`; bisa diganti/ditambah lewat `.setnamaai`, maks. 5 nama) disebut, di-tag, atau di-reply. Tiap nama bisa punya kepribadian sendiri lewat `.setpersonality <nama> <kepribadian>` atau file `personalities.md` (bagian `## NamaAI`; `.setpersonality reload` memuat ulang, file menimpa perintah untuk nama yang sama) (dipakai saat nama itu dipanggil; tanpa nama = nama pertama). Tanpa jeda dan batas harian dulu. Riwayat pendek 6 giliran (kedaluwarsa 10 menit) per orang per chat |
| 3 | `.menu` / `.help` | Hanya menampilkan perintah yang benar-benar jalan; `.help` = `.menu`, `.help <command>` untuk bantuan perintah; AI memanggil tool `lihat_menu` untuk melihat daftar perintah |
| 4 | `.sticker` / `.stiker` / `.s` | Gambar atau video jadi stiker. Video maks. 10 detik, WebP animasi 512x512 fps 15, input maks. 16 MB; hasil > 1 MB diturunkan kualitasnya lalu ditolak kalau tetap besar. Video bersuara: bot menawarkan pilihan 1 = stiker biasa (GIF) atau 2 = stiker bersuara (audio Ogg Opus dari video, maks. 1 MB & 30 detik, dibungkus `AudioStickerMessage`), bisa juga langsung `.sticker gif` / `.sticker suara`; syarat akun pengirim sudah punya fitur stiker bersuara WhatsApp |
| 5 | `.tanya` + gambar | AI menjawab soal gambar |
| 6 | `.ingatkan <waktu> <pesan>` | WIB, `HH:MM` atau `10m` / `2j`; bertahan setelah restart; yang terlewat dikirim dengan tanda terlambat |

Catatan: `.reset` (hapus riwayat chat AI) sudah terpasang dan tetap ditampilkan di menu walau di daftar "Sesudah MVP". `.kick` dan `.add` juga sudah ada (Tahap Grup).

## Sesudah MVP (dikerjakan saat ada yang butuh)
| Kelompok | Fitur |
|---|---|
| Grup | `kick`, `add`, `promote`, `demote`, `tagall`, `setname`, `setdesc`, `setppgroup`, `editinfo`, `linkgroup`, `revoke`, `group`, `opentime`, `closetime`, `groupsettings` |
| Info | `runtime`, `owner` |
| Stiker dan konversi | `setexif`, `toonce`, `toqr` |
| AI | `.reset` (sudah ada), `.ringkas`, `.tts` (teks jadi pesan suara via OpenRouter Fish Audio S3 Pro), asisten dari `data.md`, profil AI per pengguna (`.profilai nama/suka/catatan/hapus`, dipakai sebagai konteks data), saklar balasan chat AI: `.aichat on/off` (owner, otomatis mengumumkan ke semua grup), `.aichat tts on/off` (owner; balasan chat AI sebagai pesan suara, jawaban >500 karakter tetap teks), dan `.groupsettings ai on/off` (grup) |
| Media | `addmedia`, `delmedia`, `listmedia` (khusus pemilik), balas otomatis saat nama media diketik |
| Sosial | `afk` |
| Game | `tebak`, `kuismath`, `tictactoe`, `suit`, `tebakangka`, `katla` (tebak kata 5 huruf), `hangman`, `family100`, `kuis`, `caklontong`, `tebakemoji`, `tebakbendera`, `werewolf` (paling rumit, terakhir) |
| Judi | `blackjack` (`.bj`, di grup jadi meja bersama `.bj join`/`.bj start`), `slot`, `roulette`, `dadu`, `koin` — taruhan koin, debit atomik |
| PvP | `tanding` (`.tanding suit/koin/dadu @lawan <taruhan>`, `.tanding terima`/`tolak`) — taruhan antar pemain di grup |
| Hadiah game | Menang dapat koin ekonomi; game judi memakai taruhan koin |
| Ekonomi (usulan isi) | `.saldo`, `.daily`, `.transfer`, `.peringkat`, `.profile [@member]` (saldo, peringkat, statistik menang/kalah game & judi, status AFK), `.redeem <kode>`; koin virtual tanpa uang asli |
| Downloader | `.download <link>` memakai `yt-dlp`, dengan batas ukuran dan jeda |
| Grup (presence) | `listonline` (hasil bisa tidak lengkap) |
| Pemilik | `mode`, `autoread`, `aichat`, `setnamaai`, `setpersonality`, `restart`, `shutdown`, `backup` / `exportdata`, `block`, `unblock`, `leave`, `status`, `setpp`, `addkoin`, `buatredeem`, `listredeem`, `hapusredeem`, `announce` |

## Tidak di-port (usulan, bisa dipindah)
| Fitur | Alasan |
|---|---|
| Eval lewat chat (`=>`, `>`) | Berbahaya |
| `autosimi` | Membalas semua pesan grup |
| `akinator`, `akinatorstart`, `akinatorstop` | Butuh API key yang belum ada |
| `addprem`, `delprem`, `listprem`, `buypremium` | Belum ada fitur berbayar |
| `bcgc` | Rawan dianggap spam |
| `cekapikey`, `speedtest`, `getcase`, `myip`, `delsesi` | Utilitas pengembang |
| `join`, `autobio`, `fliptext`, `about` | Manfaat kecil atau tidak andal |

## Kebutuhan teknis
- Go (module `ashveil`), `go.mau.fi/whatsmeow`; sesi WhatsApp di `whatsmeow.db`, data bot di `ashveil.db` (SQLite `modernc.org/sqlite`)
- Gemini lewat REST API (`GEMINI_API_KEY`, `GEMINI_MODEL`), dengan tool `lihat_menu`
- Stiker gambar: `github.com/gen2brain/webp` + `golang.org/x/image`; stiker video: `ffmpeg` (dicari lewat env `FFMPEG_PATH` lalu `PATH`, encoder `libwebp_anim`)
- Downloader (sesudah MVP): `yt-dlp` binary portabel di `bin/yt-dlp.exe` (di-gitignore), dicari lewat env `YTDLP_PATH` lalu `bin/` lalu `PATH`
- Konfigurasi: `GEMINI_API_KEY`, `GEMINI_MODEL`, `NAMABOT` (default `Ashveil`), `OWNER_NUMBER`, opsional `FFMPEG_PATH`, `YTDLP_PATH`, `OPENROUTER_TTS_MODEL`, `OPENROUTER_TTS_VOICE` (TTS butuh `OPENROUTER_API_KEY`)
- API whatsmeow untuk aksi grup: `GetGroupInfo`, `UpdateGroupParticipants` (`ParticipantChangeAdd`/`Remove`/`Promote`/`Demote`), `SetGroupName`, `SetGroupDescription`, `GetGroupInviteLink`, `RevokeGroupInviteLink`, `SetGroupAnnounce` (cek `go doc` versi terpasang sebelum dipakai)
- Berjalan sebagai proses yang hidup terus; folder di-rename ke `C:\Home\Projects\ashveil` setelah MVP selesai

## Risiko
| Risiko | Penanganan |
|---|---|
| Nomor diblokir | Nomor cadangan, tanpa spam |
| Orang asing menghabiskan kuota AI | Belum ada jeda/batas di MVP; tambahkan nanti bila perlu |
| Downloader rusak saat situs berubah | Perbarui `yt-dlp`; pesan error yang jelas |
| Konten berhak cipta lewat downloader | Hanya untuk konten yang boleh diunduh |
| Free tier Gemini memakai data chat | Beri tahu teman |
| Port melebar dan tidak selesai | Satu fitur sampai jalan, baru lanjut |
| Belajar Go sambil port memperlambat | Terima progres lebih pelan; jangan menambah fitur di JS sekaligus |
| Video stiker besar/gagal dikonversi | Batas input 16 MB, maks. 10 detik, turunkan kualitas bila > 1 MB, tolak dengan pesan jelas |

## Belum diputuskan
- Hosting 24 jam di mana? (ditunda sampai MVP stabil dan dites di WhatsApp asli)
- Gaya bahasa jawaban AI

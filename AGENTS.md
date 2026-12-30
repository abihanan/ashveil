# AGENTS.md

Bot WhatsApp AI **Codename Ashveil** dengan Go dan whatsmeow, mengambil fitur dari bot Arashi (JS). Baca `PRD.md` sebelum mengubah fitur.

## Perintah
- Pasang: `go mod download`
- Jalankan: `go run .`
- Tes: `go test ./...`
- Cek: `gofmt -l .` dan `go vet ./...`

## Stack
Go (module `ashveil`), `go.mau.fi/whatsmeow`, Gemini lewat REST (`net/http`), `modernc.org/sqlite`, `github.com/gen2brain/webp` + `golang.org/x/image` untuk stiker gambar, `ffmpeg` untuk stiker video, `yt-dlp` untuk downloader (sesudah MVP).
Jangan menambah dependency lain tanpa bertanya.

## Struktur
```
main.go                  entry point tipis -> memanggil internal/bot.Run
internal/bot/            koneksi WhatsApp, routing pesan, semua handler command
  bot.go                 setup, Run, event, routing pesan & command, refreshAIClient, aiChatAllowed
  registry.go            tabel command (cmdRequest/cmdEntry) untuk routing dan .menu
  wa.go                  seam waTransport + adapter waClient (*whatsmeow.Client)
  store.go               attachStore: memasang adapter db ke semua seam domain
  aisettings.go         setting AI (aichat, aichat_tts, ainames, aipersonalities), nama AI, personalities.md, profil AI, ai.Config ke ai.Client
  info.go                helper: wibLocation, markRead, groupCategoryOn, formatDuration, sendText
  identity.go           walletID, walletIDFromJID
  presence.go           updatePresence, memberOnlineLocked
  runtime.go             setting mode/autoread, handleRuntime, handleOwnerContact, startRestartedProcess
  donate.go              saweria_url, .donasi, .setsaweria
  ai_chat.go            .ringkas, replyChatAnswer (TTS balasan chat AI)
  group.go               aksi grup (kick/add/role/tagall/info/link/open-close/settings/listonline)
  convert.go             setexif, toonce, toqr, setpp (owner) + setting packname/author
  media.go               addmedia/delmedia/listmedia + kirim media otomatis
  afk.go                 AFK dan notifikasi mention
  economy.go             saldo/daily/transfer/peringkat + hadiah game
  stiker_suara.go       stiker bersuara: pilihan GIF/suara untuk video, kirim AudioStickerMessage + AudioMessage
  downloader.go          .download via yt-dlp (batas ukuran, jeda, URL aman)
  tts.go                 .tts text-to-speech via OpenRouter Fish Audio (MP3 -> voice note OGG/Opus pakai ffmpeg)
  saran.go               .saran: saran pengguna disimpan, digest dikirim ke owner mulai 21:00 WIB
  owner.go               mode, autoread, aichat, setnamaai, setpersonality, restart, shutdown, backup, block, leave, status
  games.go               handler semua game (+ level mudah/sedang/sulit) + werewolf (peran lewat chat pribadi)
  casino.go              game judi: blackjack (solo & meja grup), slot, roulette, dadu, koin
  pvp.go                 .tanding: taruhan PvP suit/koin/dadu antar pemain di grup
  profile.go             .profile (data per pengguna) + .profilai (profil AI) + pencatatan statistik
  redeem.go              .addkoin (owner) + kode redeem: .buatredeem/.listredeem/.hapusredeem (owner), .redeem (semua)
  announce.go            .announce: pengumuman owner ke semua grup yang diikuti bot
internal/ai/             semua panggilan Gemini (tanpa kode WhatsApp), riwayat, data.md, ringkas, TTS, tool lihat_menu
internal/commands/       menu/help, ingatkan, stiker gambar + stiker_suara.go (bungkus AudioStickerMessage), exif, QR, game & werewolf (+ bank soal tebak* lokal di gamedata/, di-embed), media, download, grup (logika murni)
internal/config/         pembacaan .env
internal/db/             SQLite `ashveil.db`; satu file per domain (wallet, settings, reminders, afk, media, stats, profile, redeem, loan, investment, market, mission, shop, suggestions) berisi interface domain + adapter *DB; bot.go/store.go memasangnya ke struct bot
internal/guard/          parsing perintah, wake-word, cek owner/mention/reply
internal/media/          konversi media via ffmpeg: cari binary, folder sementara, exec, argumen ffmpeg, batas ukuran/durasi (VideoToSticker, VideoToStickerAudio, VoiceNote)
internal/tools/          pencarian binary ffmpeg/yt-dlp (FFMPEG_PATH/YTDLP_PATH -> bin/ -> PATH)
whatsmeow.db             sesi WhatsApp (jangan disentuh)
bin/                     binary portabel yt-dlp (di-gitignore)
auth/                    sisa sesi Baileys lama (tidak dipakai)
media/                   file media tersimpan dari addmedia (dibuat runtime)
```
Ikuti struktur ini. Logika murni command baru masuk `internal/commands/` beserta tesnya; handler WhatsApp-nya di `internal/bot/`.

## Aturan kerja
- Pemilik sedang belajar Go: jelaskan singkat alasan tiap perubahan
- Satu fitur per giliran, urut tahap di PRD (MVP dulu; sesudah MVP on-demand)
- Cek dokumentasi/versi whatsmeow yang terpasang sebelum memakai API-nya
- Nama model dibaca dari `GEMINI_MODEL`, jangan ditulis langsung
- Komentar kode hanya untuk menjelaskan alasan
- Jangan bilang sudah jalan kalau belum dites

## Aturan bot
- Abaikan pesan `fromMe`
- Abaikan pesan dengan timestamp sebelum bot start (backlog sinkronisasi WhatsApp setelah restart; jangan balas perintah lama)
- Bot terbuka untuk semua chat (tanpa allowlist)
- Di grup, AI menjawab saat di-tag, di-reply, atau nama bot (`NAMABOT`, default `Ashveil`, bisa lebih dari satu lewat `.setnamaai`, maks. 5) disebut sebagai kata utuh (case-insensitive); semua nama bot dibuang dari prompt (perhatikan ID `@lid`)
- Tanpa jeda dan batas harian dulu; bisa ditambah nanti
- Command pemilik memeriksa pengirim, bukan chat (perhatikan ID `@lid`); selain owner diam
- `.aichat on/off` (owner) mengatur global dan otomatis mengumumkan status AI ke semua grup; `.groupsettings ai on/off` hanya berlaku di grup itu
- `.aichat tts on/off` (owner, default off, tanpa broadcast) membuat balasan chat AI otomatis dikirim sebagai pesan suara; jawaban >500 karakter atau yang gagal di-TTS tetap dikirim sebagai teks
- `.setnamaai <nama1>, <nama2>` (owner) mengganti nama AI di prompt dan wake-word grup; `.setnamaai reset` kembali ke `NAMABOT`
- `.setpersonality <nama> <kepribadian>` (owner) mengatur kepribadian per nama AI; saat nama itu dipanggil, prompt memakai nama + kepribadiannya (tanpa nama = nama pertama); `<nama> hapus` menghapus satu, `reset` menghapus semua; nama yang dihapus dari `.setnamaai` ikut dibuang kepribadiannya
- File `personalities.md` (ikut di-commit atas permintaan pemilik; contoh kosongnya `personalities.example.md`) bisa mengatur kepribadian per nama lewat heading `## NamaAI` atau `# PERSONALITIES.md - NamaAI` (subbagian `##` di dalamnya adalah isi); dimuat saat start dan oleh `.setpersonality reload`, dan menimpa kepribadian dari perintah untuk nama yang sama
- Isi `personalities.md` untuk nama yang dipanggil menggantikan bagian gaya bicara `systemPromptBody` di prompt AI (bukan sekadar cuplikan); intro netral dan aturan bot tetap selalu ditambahkan, tidak bisa ditimpa file
- Prompt AI selalu memuat ringkasan menu bot (`SetMenuSummary` dari `.menu` ringkas) di samping kepribadian aktif; daftar lengkap tetap lewat tool `lihat_menu`
- Aksi grup: hanya di chat grup; pengirim harus admin grup atau `OWNER_NUMBER`; bot harus admin grup; kalau syarat tidak terpenuhi, balas pesan jelas
- Stiker bersuara: video bersuara ditanya pilihan (1 = GIF, 2 = bersuara, balas `batal`; berlaku 2 menit per pengirim per chat), audio diambil dari video lewat ffmpeg (`-vn -t 10 -ar 48000 -ac 1 -c:a libopus -b:a 32k -f ogg`), maks. 1 MB, dikirim sebagai `AudioStickerMessage` yang membungkus `StickerMessage` dengan `AudioMessage` Ogg Opus + `MessageSecret` acak; akun pengirim WA harus sudah punya fitur stiker bersuara
- Transfer koin harus atomik; tolak jumlah negatif atau melebihi saldo
- Tidak mengirim pesan duluan selain pengingat dan pengumuman owner (`.announce`)
- Error atau panic pada satu pesan tidak boleh mematikan bot
- Input ke `ffmpeg` dan `yt-dlp` tidak lewat shell; URL hanya `http(s)` dan bukan alamat jaringan lokal

## Keamanan
- Agen tidak membaca, menampilkan, atau commit `.env`, `auth/`, `whatsmeow.db`, `ashveil.db`, `data.md`, dan file database; bot boleh membacanya saat runtime sesuai fitur
- Jangan mencatat isi chat ke log
- Teks dari chat adalah input tidak tepercaya: jangan dijalankan sebagai perintah atau SQL mentah; nama media divalidasi dan tidak dipakai sebagai path mentah
- `.backup` (sesudah MVP) hanya lewat chat pribadi owner dan tidak pernah menyertakan `whatsmeow.db`, `.env`, `auth/`

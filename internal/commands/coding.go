package commands

import (
	"fmt"
	"strings"
	"time"
)

type codingState struct {
	question  string
	options   []string
	answerIdx int
	upd       time.Time
}

func (s *codingState) updatedAt() time.Time { return s.upd }

type codingEntry struct {
	question string
	answer   string
	wrong    []string
	level    Difficulty
}

var codingBank = []codingEntry{
	// Mudah (19)
	{"Bahasa pemrograman yang dikembangkan oleh Google dan dikenal dengan maskot gopher adalah?", "Go (Golang)", []string{"Rust", "Kotlin", "Ruby"}, DifficultyMudah},
	{"Perintah Git untuk mengunduh perubahan terbaru dan langsung menggabungkannya ke branch aktif adalah?", "git pull", []string{"git push", "git commit", "git init"}, DifficultyMudah},
	{"Status kode HTTP 404 berarti?", "Not Found", []string{"OK", "Unauthorized", "Internal Server Error"}, DifficultyMudah},
	{"Tipe data untuk menyimpan nilai benar atau salah (true/false) adalah?", "Boolean", []string{"Integer", "Float", "String"}, DifficultyMudah},
	{"Di SQL, perintah untuk mengambil data dari tabel adalah?", "SELECT", []string{"INSERT", "UPDATE", "DELETE"}, DifficultyMudah},
	{"Ekstensi file standar untuk kode sumber Python adalah?", ".py", []string{".pt", ".pn", ".pyt"}, DifficultyMudah},
	{"Simbol komentar satu baris di bahasa Go, JavaScript, dan C++ adalah?", "//", []string{"#", "--", "<!--"}, DifficultyMudah},
	{"Struktur data yang bekerja dengan prinsip LIFO (Last In, First Out) adalah?", "Stack", []string{"Queue", "Linked List", "Hash Map"}, DifficultyMudah},
	{"Struktur data yang bekerja dengan prinsip FIFO (First In, First Out) adalah?", "Queue", []string{"Stack", "Tree", "Graph"}, DifficultyMudah},
	{"Format pertukaran data ringan berbasis teks yang memakai pasangan key-value dan kurung kurawal {} adalah?", "JSON", []string{"CSV", "BMP", "WAV"}, DifficultyMudah},
	{"Di HTML, tag untuk membuat tautan (link) adalah?", "<a>", []string{"<link>", "<href>", "<p>"}, DifficultyMudah},
	{"Di CSS, properti untuk mengubah warna teks adalah?", "color", []string{"background-color", "font-style", "text-align"}, DifficultyMudah},
	{"Perintah Linux untuk melihat daftar file di direktori saat ini adalah?", "ls", []string{"cd", "mkdir", "rm"}, DifficultyMudah},
	{"Operator perbandingan kesamaan nilai dan tipe data yang ketat di JavaScript adalah?", "===", []string{"==", "=", "!="}, DifficultyMudah},
	{"Di Git, perintah untuk menyimpan snapshot perubahan yang sudah di-stage adalah?", "git commit", []string{"git add", "git clone", "git status"}, DifficultyMudah},
	{"Port default untuk protokol HTTP (tanpa enkripsi) adalah?", "80", []string{"22", "443", "3306"}, DifficultyMudah},
	{"Port default untuk protokol HTTPS adalah?", "443", []string{"80", "21", "8080"}, DifficultyMudah},
	{"Di Go, kata kunci untuk mendeklarasikan fungsi adalah?", "func", []string{"def", "function", "fn"}, DifficultyMudah},
	{"SQL kepanjangan dari?", "Structured Query Language", []string{"Simple Query Logic", "Sequential Query List", "Server Queue Language"}, DifficultyMudah},

	// Sedang (20)
	{"Kompleksitas waktu rata-rata pencarian pada Hash Table / Map adalah?", "O(1)", []string{"O(n)", "O(n log n)", "O(n^2)"}, DifficultySedang},
	{"Kompleksitas waktu algoritma Binary Search pada array terurut adalah?", "O(log n)", []string{"O(1)", "O(n)", "O(n log n)"}, DifficultySedang},
	{"Di Go, kata kunci untuk menjalankan fungsi secara konkuren sebagai goroutine adalah?", "go", []string{"async", "spawn", "thread"}, DifficultySedang},
	{"Di Go, perintah untuk memformat kode sesuai standar resmi adalah?", "gofmt", []string{"golint", "goformat", "gostyle"}, DifficultySedang},
	{"Metode HTTP yang umumnya bersifat idempoten untuk memperbarui seluruh resource adalah?", "PUT", []string{"POST", "CONNECT", "TRACE"}, DifficultySedang},
	{"Status kode HTTP 401 berarti?", "Unauthorized", []string{"Forbidden", "Bad Request", "Too Many Requests"}, DifficultySedang},
	{"Status kode HTTP 429 berarti?", "Too Many Requests", []string{"Bad Gateway", "Not Implemented", "Service Unavailable"}, DifficultySedang},
	{"Di SQL, klausa untuk memfilter hasil agregasi setelah GROUP BY adalah?", "HAVING", []string{"WHERE", "ORDER BY", "DISTINCT"}, DifficultySedang},
	{"Di Go, nilai nol (zero value) untuk tipe pointer, slice, dan map yang belum diinisialisasi adalah?", "nil", []string{"null", "undefined", "void"}, DifficultySedang},
	{"Di Docker, file konfigurasi untuk membangun image bernama?", "Dockerfile", []string{"Docker.yaml", "Containerfile.json", "Build.docker"}, DifficultySedang},
	{"Perintah Git untuk membuat sekaligus berpindah ke branch baru bernama 'fitur' adalah?", "git checkout -b fitur", []string{"git branch fitur", "git merge fitur", "git reset fitur"}, DifficultySedang},
	{"Pada arsitektur REST API, format header standar untuk mengirim token Bearer adalah?", "Authorization: Bearer <token>", []string{"Auth-Token: <token>", "X-Bearer: <token>", "Cookie-Auth: <token>"}, DifficultySedang},
	{"Algoritma pengurutan dengan kompleksitas kasus terburuk O(n log n) dan stabil adalah?", "Merge Sort", []string{"Bubble Sort", "Insertion Sort", "Selection Sort"}, DifficultySedang},
	{"Di Python, struktur data yang bersifat immutable (tidak dapat diubah setelah dibuat) adalah?", "Tuple", []string{"List", "Dictionary", "Set"}, DifficultySedang},
	{"Di Go, pernyataan yang menunda eksekusi fungsi sampai fungsi pemanggilnya selesai adalah?", "defer", []string{"finally", "delay", "yield"}, DifficultySedang},
	{"Protokol yang digunakan untuk koneksi aman SSH berjalan di port default?", "22", []string{"21", "23", "53"}, DifficultySedang},
	{"Di SQL, JOIN yang hanya mengembalikan baris yang cocok di kedua tabel adalah?", "INNER JOIN", []string{"LEFT JOIN", "RIGHT JOIN", "CROSS JOIN"}, DifficultySedang},
	{"Di JavaScript, metode array untuk membuat array baru dari hasil transformasi setiap elemen adalah?", "map()", []string{"forEach()", "filter()", "reduce()"}, DifficultySedang},
	{"Singkatan ACID dalam transaksi database terdiri dari Atomicity, Consistency, Isolation, dan?", "Durability", []string{"Distribution", "Dependency", "Deduplication"}, DifficultySedang},
	{"Di Go, tipe data bawaan untuk berkomunikasi antar goroutine secara aman adalah?", "chan (channel)", []string{"pipe", "mutex", "stream"}, DifficultySedang},

	// Sulit (16)
	{"Di Go, apa yang terjadi jika mengirim data ke unbuffered channel tanpa ada penerima yang siap?", "Goroutine pengirim memblokir (block)", []string{"Data dibuang diam-diam", "Terjadi panic langsung", "Channel otomatis tertutup"}, DifficultySulit},
	{"Dalam teorema CAP pada sistem terdistribusi, jika terjadi Partition (P), sistem harus memilih antara Consistency (C) dan?", "Availability (A)", []string{"Atomicity (A)", "Authentication (A)", "Concurrency (C)"}, DifficultySulit},
	{"Kompleksitas waktu kasus terburuk dari Quick Sort (tanpa pivot acak pada input terurut) adalah?", "O(n^2)", []string{"O(n log n)", "O(log n)", "O(n)"}, DifficultySulit},
	{"Di Go, membaca dari channel yang sudah ditutup (closed) dan kosong akan menghasilkan?", "Zero value tipe channel (dan ok=false)", []string{"Panic runtime", "Block selamanya", "Error kompilasi"}, DifficultySulit},
	{"Di Go, menulis (send) ke channel yang sudah ditutup (closed) akan menyebabkan?", "Panic", []string{"Mengembalikan false", "Block selamanya", "Diabaikan"}, DifficultySulit},
	{"Indeks B-Tree pada database relasional terutama mempercepat operasi?", "Pencarian rentang & kesamaan terurut", []string{"Full-text regex sembarang", "Kompresi gambar BLOB", "Enkripsi kolom"}, DifficultySulit},
	{"Serangan keamanan web di mana penyerang menyisipkan skrip berbahaya ke halaman yang dilihat pengguna lain disebut?", "XSS (Cross-Site Scripting)", []string{"CSRF", "SSRF", "DDoS"}, DifficultySulit},
	{"Cara paling aman mencegah SQL Injection pada query database adalah memakai?", "Parameterized query / Prepared statement", []string{"String escaping manual", "Base64 encoding input", "Menyembunyikan nama tabel"}, DifficultySulit},
	{"Di Go, package standar untuk mendeteksi race condition saat menjalankan tes adalah dengan flag?", "-race", []string{"-concurrent", "-threadcheck", "-atomic"}, DifficultySulit},
	{"Pada HTTP/2, fitur yang memungkinkan banyak request/response berjalan paralel di satu koneksi TCP adalah?", "Multiplexing", []string{"Long Polling", "Chunked Encoding", "Keep-Alive Serial"}, DifficultySulit},
	{"Di Git, perintah untuk memindahkan ulang (replay) commit dari satu branch ke atas ujung branch lain adalah?", "git rebase", []string{"git cherry-pick --all", "git revert", "git stash"}, DifficultySulit},
	{"Pola desain (design pattern) yang memastikan sebuah kelas hanya memiliki satu instance global adalah?", "Singleton", []string{"Factory", "Observer", "Adapter"}, DifficultySulit},
	{"Di Go, interface io.Reader memiliki satu metode dengan signature?", "Read(p []byte) (n int, err error)", []string{"Read() ([]byte, error)", "Read(n int) string", "ReadAll() []byte"}, DifficultySulit},
	{"Dalam JWT (JSON Web Token), tiga bagian yang dipisahkan titik (.) secara berurutan adalah?", "Header, Payload, Signature", []string{"Header, Body, Checksum", "Token, Claims, Hash", "Key, Data, Salt"}, DifficultySulit},
	{"Kondisi ketika dua goroutine/thread saling menunggu lock yang dipegang satu sama lain disebut?", "Deadlock", []string{"Livelock", "Race condition", "Starvation"}, DifficultySulit},
	{"Pada arsitektur CPU & memori, struktur yang paling cepat diakses oleh core CPU adalah?", "Register & Cache L1", []string{"RAM DDR", "NVMe SSD", "Swap Disk"}, DifficultySulit},
}

func (g *GameManager) StartCodingDiff(key string, diff Difficulty, stake int64) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked()

	var pool []codingEntry
	for _, e := range codingBank {
		if e.level == diff {
			pool = append(pool, e)
		}
	}
	if len(pool) == 0 {
		pool = codingBank
	}
	picked := pool[g.rng.Intn(len(pool))]
	opts, idx := kimiaShuffledOptions(g.rng, picked.answer, picked.wrong)
	g.states[key] = &codingState{
		question:  picked.question,
		options:   opts,
		answerIdx: idx,
		upd:       g.now(),
	}
	g.setRewardLocked(key, diff, stake)

	var sb strings.Builder
	if diff == DifficultySedang {
		sb.WriteString("💻 Kuis coding: " + picked.question + "\n")
	} else {
		sb.WriteString(fmt.Sprintf("💻 Kuis coding (%s): %s\n", diff, picked.question))
	}
	for i, opt := range opts {
		fmt.Fprintf(&sb, "%c. %s\n", rune('A'+i), opt)
	}
	sb.WriteString("Jawab dengan huruf A-D atau teks pilihan.")
	return sb.String()
}

func (g *GameManager) AnswerCodingText(key, text string) (string, bool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.getLocked(key).(*codingState)
	if !ok {
		return "Belum ada kuis coding. Mulai dengan .kuiscoding", true, false
	}
	s.upd = g.now()
	correctText := string(rune('A'+s.answerIdx)) + ". " + s.options[s.answerIdx]
	idx, valid := kuisOptionIndex(s.options, text)
	if !valid {
		return "Jawab dengan huruf A-D atau teks pilihan.", false, false
	}
	delete(g.states, key)
	if idx == s.answerIdx {
		return "🎉 Benar! Jawaban: " + correctText, true, true
	}
	return "❌ Salah. Jawaban yang benar: " + correctText, true, false
}

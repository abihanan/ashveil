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
	// Mudah (55)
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
	{"Fungsi Python untuk menampilkan teks ke layar adalah?", "print()", []string{"echo()", "printf()", "write()"}, DifficultyMudah},
	{"Di JavaScript, kata kunci untuk variabel yang tidak bisa di-assign ulang adalah?", "const", []string{"let", "var", "static"}, DifficultyMudah},
	{"Di Java, method yang menjadi titik awal eksekusi program adalah?", "main", []string{"start", "init", "run"}, DifficultyMudah},
	{"Di bahasa C, fungsi standar untuk mencetak output berformat adalah?", "printf", []string{"print", "cout", "echo"}, DifficultyMudah},
	{"Di PHP, setiap nama variabel diawali dengan simbol?", "$", []string{"@", "#", "&"}, DifficultyMudah},
	{"Bahasa yang terutama dipakai untuk mengatur tampilan halaman web adalah?", "CSS", []string{"HTML", "SQL", "XML"}, DifficultyMudah},
	{"Di Python, simbol untuk komentar satu baris adalah?", "#", []string{"//", "--", ";"}, DifficultyMudah},
	{"Indeks elemen pertama pada array di C, Java, dan JavaScript adalah?", "0", []string{"1", "-1", "2"}, DifficultyMudah},
	{"Di C++, objek standar untuk mencetak output ke layar adalah?", "std::cout", []string{"std::cin", "std::cerr", "std::endl"}, DifficultyMudah},
	{"Di Python, kata kunci untuk mendefinisikan fungsi adalah?", "def", []string{"func", "fun", "lambda"}, DifficultyMudah},
	{"Bahasa resmi yang direkomendasikan Google untuk pengembangan Android modern adalah?", "Kotlin", []string{"Swift", "Dart", "Ruby"}, DifficultyMudah},
	{"Bahasa yang dikembangkan Apple untuk membuat aplikasi iOS adalah?", "Swift", []string{"Kotlin", "C#", "Scala"}, DifficultyMudah},
	{"Superset JavaScript yang menambahkan static typing adalah?", "TypeScript", []string{"CoffeeScript", "ActionScript", "JScript"}, DifficultyMudah},
	{"Di HTML, tag untuk menampilkan gambar adalah?", "<img>", []string{"<image>", "<pic>", "<src>"}, DifficultyMudah},
	{"Hasil dari 10 % 3 pada sebagian besar bahasa pemrograman adalah?", "1", []string{"3", "0", "3.33"}, DifficultyMudah},
	{"Perintah Git untuk menyalin repository dari remote ke komputer lokal adalah?", "git clone", []string{"git fork", "git copy", "git fetch"}, DifficultyMudah},
	{"Perintah Linux untuk membuat direktori baru adalah?", "mkdir", []string{"touch", "rmdir", "newdir"}, DifficultyMudah},
	{"Struktur perulangan yang memeriksa kondisi setelah badan loop dijalankan adalah?", "do-while", []string{"while", "for", "foreach"}, DifficultyMudah},
	{"Di SQL, perintah untuk menambahkan baris baru ke tabel adalah?", "INSERT", []string{"ADD", "CREATE", "APPEND"}, DifficultyMudah},
	{"Kesalahan logika atau kode yang membuat program berperilaku tidak sesuai harapan disebut?", "Bug", []string{"Patch", "Build", "Commit"}, DifficultyMudah},
	{"Framework PHP yang memakai perintah artisan adalah?", "Laravel", []string{"Django", "Rails", "Spring"}, DifficultyMudah},
	{"Di Python, fungsi untuk menghitung jumlah elemen sebuah list adalah?", "len()", []string{"count()", "size()", "length()"}, DifficultyMudah},
	{"Di Python, fungsi untuk membaca input dari pengguna adalah?", "input()", []string{"scan()", "read()", "gets()"}, DifficultyMudah},
	{"Di Python, method untuk menambahkan satu elemen ke akhir list adalah?", "append()", []string{"push()", "add()", "insert_end()"}, DifficultyMudah},
	{"Di PHP, perintah yang umum dipakai untuk menampilkan teks adalah?", "echo", []string{"console.log", "cout", "puts"}, DifficultyMudah},
	{"Di PHP, operator untuk menggabungkan dua string adalah?", ".", []string{"+", "&", ","}, DifficultyMudah},
	{"Blok kode PHP diawali dengan tag?", "<?php", []string{"<php>", "<script php>", "<%php"}, DifficultyMudah},
	{"Di JavaScript, perintah untuk mencetak pesan ke console browser adalah?", "console.log()", []string{"System.out.println()", "print_r()", "echo()"}, DifficultyMudah},
	{"Di JavaScript, method untuk menambahkan elemen ke akhir array adalah?", "push()", []string{"pop()", "shift()", "append()"}, DifficultyMudah},
	{"Di JavaScript, properti untuk mengetahui jumlah elemen array adalah?", "length", []string{"size", "count", "len"}, DifficultyMudah},
	{"Di C++, header standar untuk input dan output adalah?", "<iostream>", []string{"<stdio>", "<string>", "<vector>"}, DifficultyMudah},
	{"Di C++, objek standar untuk membaca input dari keyboard adalah?", "std::cin", []string{"std::cout", "std::get", "std::read"}, DifficultyMudah},
	{"Di C++, tipe data untuk menyimpan satu karakter adalah?", "char", []string{"string", "bool", "float"}, DifficultyMudah},
	{"Di Java, perintah untuk mencetak satu baris teks adalah?", "System.out.println()", []string{"console.writeline()", "std::println()", "printf.out()"}, DifficultyMudah},
	{"Di Java, kata kunci untuk membuat objek baru dari sebuah class adalah?", "new", []string{"create", "make", "alloc"}, DifficultyMudah},
	{"Di Java, tipe data untuk bilangan bulat 32-bit adalah?", "int", []string{"long", "short", "byte"}, DifficultyMudah},

	// Sedang (55)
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
	{"Port default protokol SSH adalah?", "22", []string{"21", "23", "53"}, DifficultySedang},
	{"Di SQL, JOIN yang hanya mengembalikan baris yang cocok di kedua tabel adalah?", "INNER JOIN", []string{"LEFT JOIN", "RIGHT JOIN", "CROSS JOIN"}, DifficultySedang},
	{"Di JavaScript, metode array untuk membuat array baru dari hasil transformasi setiap elemen adalah?", "map()", []string{"forEach()", "filter()", "reduce()"}, DifficultySedang},
	{"Singkatan ACID dalam transaksi database terdiri dari Atomicity, Consistency, Isolation, dan?", "Durability", []string{"Distribution", "Dependency", "Deduplication"}, DifficultySedang},
	{"Di Go, tipe data bawaan untuk berkomunikasi antar goroutine secara aman adalah?", "chan (channel)", []string{"pipe", "mutex", "stream"}, DifficultySedang},
	{"Di Python, hasil dari ekspresi [1, 2, 3][-1] adalah?", "3", []string{"1", "2", "IndexError"}, DifficultySedang},
	{"Di JavaScript, hasil dari typeof null adalah?", "\"object\"", []string{"\"null\"", "\"undefined\"", "\"boolean\""}, DifficultySedang},
	{"Di Java, kata kunci agar sebuah class mewarisi class lain adalah?", "extends", []string{"implements", "inherits", "super"}, DifficultySedang},
	{"Di C, operator untuk mendapatkan alamat memori suatu variabel adalah?", "&", []string{"*", "->", "%"}, DifficultySedang},
	{"Di JavaScript, objek yang mewakili hasil operasi asynchronous di masa depan adalah?", "Promise", []string{"Callback", "Closure", "Prototype"}, DifficultySedang},
	{"Di Python, sintaks [x*2 for x in data] disebut?", "List comprehension", []string{"Generator function", "Lambda expression", "Dictionary unpacking"}, DifficultySedang},
	{"Prinsip OOP yang menyembunyikan data internal di balik method adalah?", "Enkapsulasi", []string{"Pewarisan", "Polimorfisme", "Komposisi"}, DifficultySedang},
	{"Di C++, operator untuk membebaskan satu objek yang dialokasikan dengan new adalah?", "delete", []string{"free", "remove", "dispose"}, DifficultySedang},
	{"Di Rust, kata kunci agar sebuah variabel dapat diubah nilainya adalah?", "mut", []string{"var", "ref", "dyn"}, DifficultySedang},
	{"Di C#, kata kunci untuk menunggu hasil sebuah Task secara asynchronous adalah?", "await", []string{"yield", "lock", "defer"}, DifficultySedang},
	{"Di Kotlin, kata kunci untuk variabel read-only adalah?", "val", []string{"var", "let", "def"}, DifficultySedang},
	{"Di PHP, operator untuk mengakses method dari sebuah objek adalah?", "->", []string{".", "::", "=>"}, DifficultySedang},
	{"Di Java, struktur koleksi yang tidak mengizinkan elemen duplikat adalah?", "Set", []string{"List", "Queue", "ArrayDeque"}, DifficultySedang},
	{"Status kode HTTP yang menandakan resource baru berhasil dibuat adalah?", "201", []string{"200", "204", "301"}, DifficultySedang},
	{"Di SQL, constraint yang mengidentifikasi setiap baris secara unik dan tidak boleh NULL adalah?", "PRIMARY KEY", []string{"FOREIGN KEY", "CHECK", "DEFAULT"}, DifficultySedang},
	{"Proses memecah tabel untuk mengurangi redundansi data disebut?", "Normalisasi", []string{"Indexing", "Replikasi", "Sharding"}, DifficultySedang},
	{"Di Ruby, nilai yang mewakili ketiadaan objek adalah?", "nil", []string{"null", "None", "undefined"}, DifficultySedang},
	{"Di Python, blok untuk menangkap exception ditulis dengan pasangan?", "try-except", []string{"try-catch", "do-rescue", "begin-error"}, DifficultySedang},
	{"Di CSS, layout satu dimensi (baris atau kolom) paling cocok memakai?", "Flexbox", []string{"Grid", "Float", "Table"}, DifficultySedang},
	{"Perintah Git untuk menyimpan sementara perubahan yang belum di-commit adalah?", "git stash", []string{"git reset", "git tag", "git revert"}, DifficultySedang},
	{"Di Python, hasil dari 7 // 2 adalah?", "3", []string{"3.5", "4", "1"}, DifficultySedang},
	{"Di Python, parameter pertama pada instance method secara konvensi bernama?", "self", []string{"this", "cls", "me"}, DifficultySedang},
	{"Di Python, struktur data yang menyimpan pasangan key dan value adalah?", "dict", []string{"list", "set", "tuple"}, DifficultySedang},
	{"Di PHP, array superglobal yang berisi data form dengan method POST adalah?", "$_POST", []string{"$_GET", "$_FORM", "$_BODY"}, DifficultySedang},
	{"Di PHP, fungsi untuk menghitung jumlah elemen array adalah?", "count()", []string{"len()", "length()", "sizeof_array()"}, DifficultySedang},
	{"Di PHP, struktur perulangan yang dirancang khusus untuk menelusuri array adalah?", "foreach", []string{"for-in", "for-of", "each-loop"}, DifficultySedang},
	{"Di JavaScript, method untuk mengubah string JSON menjadi objek adalah?", "JSON.parse()", []string{"JSON.stringify()", "JSON.decode()", "JSON.object()"}, DifficultySedang},
	{"Di JavaScript, method array yang mengembalikan elemen pertama yang memenuhi kondisi adalah?", "find()", []string{"filter()", "some()", "indexOf()"}, DifficultySedang},
	{"Di JavaScript, sintaks ...arr di dalam array literal disebut?", "Spread", []string{"Destructuring", "Chaining", "Hoisting"}, DifficultySedang},
	{"Di C++, container standar yang berupa array dinamis adalah?", "std::vector", []string{"std::array", "std::map", "std::pair"}, DifficultySedang},
	{"Di C++, method khusus yang otomatis dipanggil saat objek dibuat disebut?", "Constructor", []string{"Destructor", "Accessor", "Iterator"}, DifficultySedang},
	{"Di C++, simbol untuk mendeklarasikan parameter pass by reference adalah?", "&", []string{"*", "->", "#"}, DifficultySedang},
	{"Di Java, kata kunci agar sebuah class menerapkan interface adalah?", "implements", []string{"extends", "imports", "inherits"}, DifficultySedang},
	{"Di Java, kata kunci agar sebuah variabel tidak bisa di-assign ulang adalah?", "final", []string{"const", "static", "sealed"}, DifficultySedang},
	{"Di Java, exception yang muncul saat memanggil method pada referensi null adalah?", "NullPointerException", []string{"ClassCastException", "IllegalStateException", "ArithmeticException"}, DifficultySedang},

	// Sulit (55)
	{"Di Go, apa yang terjadi jika mengirim data ke unbuffered channel tanpa ada penerima yang siap?", "Goroutine pengirim memblokir (block)", []string{"Data dibuang diam-diam", "Terjadi panic langsung", "Channel otomatis tertutup"}, DifficultySulit},
	{"Dalam teorema CAP pada sistem terdistribusi, jika terjadi Partition (P), sistem harus memilih antara Consistency (C) dan?", "Availability (A)", []string{"Atomicity (A)", "Authentication (A)", "Concurrency (C)"}, DifficultySulit},
	{"Kompleksitas waktu kasus terburuk dari Quick Sort (pivot elemen pertama pada input yang sudah terurut) adalah?", "O(n^2)", []string{"O(n log n)", "O(log n)", "O(n)"}, DifficultySulit},
	{"Di Go, membaca dari channel yang sudah ditutup (closed) dan kosong akan menghasilkan?", "Zero value tipe channel (dan ok=false)", []string{"Panic runtime", "Block selamanya", "Error kompilasi"}, DifficultySulit},
	{"Di Go, menulis (send) ke channel yang sudah ditutup (closed) akan menyebabkan?", "Panic", []string{"Mengembalikan false", "Block selamanya", "Diabaikan"}, DifficultySulit},
	{"Indeks B-Tree pada database relasional terutama mempercepat operasi?", "Pencarian rentang & kesamaan terurut", []string{"Full-text regex sembarang", "Kompresi gambar BLOB", "Enkripsi kolom"}, DifficultySulit},
	{"Serangan keamanan web di mana penyerang menyisipkan skrip berbahaya ke halaman yang dilihat pengguna lain disebut?", "XSS (Cross-Site Scripting)", []string{"CSRF", "SSRF", "DDoS"}, DifficultySulit},
	{"Cara paling aman mencegah SQL Injection pada query database adalah memakai?", "Parameterized query / Prepared statement", []string{"String escaping manual", "Base64 encoding input", "Menyembunyikan nama tabel"}, DifficultySulit},
	{"Di Go, flag pada go test untuk mendeteksi race condition adalah?", "-race", []string{"-concurrent", "-threadcheck", "-atomic"}, DifficultySulit},
	{"Pada HTTP/2, fitur yang memungkinkan banyak request/response berjalan paralel di satu koneksi TCP adalah?", "Multiplexing", []string{"Long Polling", "Chunked Encoding", "Keep-Alive Serial"}, DifficultySulit},
	{"Di Git, perintah untuk memindahkan ulang (replay) commit dari satu branch ke atas ujung branch lain adalah?", "git rebase", []string{"git merge", "git revert", "git stash"}, DifficultySulit},
	{"Pola desain (design pattern) yang memastikan sebuah kelas hanya memiliki satu instance global adalah?", "Singleton", []string{"Factory", "Observer", "Adapter"}, DifficultySulit},
	{"Di Go, interface io.Reader memiliki satu metode dengan signature?", "Read(p []byte) (n int, err error)", []string{"Read() ([]byte, error)", "Read(n int) string", "ReadAll() []byte"}, DifficultySulit},
	{"Dalam JWT (JSON Web Token), tiga bagian yang dipisahkan titik (.) secara berurutan adalah?", "Header, Payload, Signature", []string{"Header, Body, Checksum", "Token, Claims, Hash", "Key, Data, Salt"}, DifficultySulit},
	{"Kondisi ketika dua goroutine/thread saling menunggu lock yang dipegang satu sama lain disebut?", "Deadlock", []string{"Livelock", "Race condition", "Starvation"}, DifficultySulit},
	{"Pada arsitektur CPU & memori, struktur yang paling cepat diakses oleh core CPU adalah?", "Register", []string{"RAM DDR", "NVMe SSD", "Swap Disk"}, DifficultySulit},
	{"Di JavaScript, urutan output dari setTimeout(A, 0) lalu Promise.resolve().then(B) adalah?", "B lalu A", []string{"A lalu B", "Keduanya bersamaan", "Acak setiap dijalankan"}, DifficultySulit},
	{"Di Python, mengapa def f(x, data=[]) sering menimbulkan bug?", "List default dibuat sekali dan dipakai ulang", []string{"List default selalu disalin setiap pemanggilan", "List tidak boleh menjadi nilai default", "Parameter data otomatis menjadi global"}, DifficultySulit},
	{"Di CPython, mekanisme yang membatasi eksekusi bytecode ke satu thread pada satu waktu adalah?", "GIL", []string{"JIT", "GC", "MRO"}, DifficultySulit},
	{"Di Java, membandingkan isi dua objek String yang benar memakai?", "equals()", []string{"operator ==", "compareTo() == 1", "hashCode() saja"}, DifficultySulit},
	{"Di JavaScript, fungsi yang tetap mengakses variabel scope luar setelah fungsi luarnya selesai disebut?", "Closure", []string{"Hoisting", "Currying", "Memoization"}, DifficultySulit},
	{"Di C, mengakses memori setelah di-free() menghasilkan?", "Undefined behavior", []string{"Nilai selalu nol", "Error kompilasi", "Exception otomatis"}, DifficultySulit},
	{"Di C++, idiom yang mengikat umur resource dengan umur objek disebut?", "RAII", []string{"SFINAE", "CRTP", "PIMPL"}, DifficultySulit},
	{"Di C++, smart pointer dengan kepemilikan tunggal adalah?", "std::unique_ptr", []string{"std::shared_ptr", "std::weak_ptr", "std::auto_ref"}, DifficultySulit},
	{"Di Rust, aturan yang mengatur referensi agar aman saat kompilasi ditegakkan oleh?", "Borrow checker", []string{"Garbage collector", "Reference counter", "Runtime scheduler"}, DifficultySulit},
	{"Di Java, area memori tempat objek umumnya dialokasikan adalah?", "Heap", []string{"Stack", "Register", "Metaspace"}, DifficultySulit},
	{"Hasil 0.1 + 0.2 === 0.3 di JavaScript adalah false karena?", "Presisi floating point biner", []string{"Operator === salah tipe", "Angka disimpan sebagai string", "Pembulatan integer otomatis"}, DifficultySulit},
	{"Di SQL, anomali membaca data transaksi lain yang belum di-commit disebut?", "Dirty read", []string{"Phantom read", "Lost update", "Non-repeatable read"}, DifficultySulit},
	{"Masalah menjalankan 1 query daftar lalu 1 query tambahan per barisnya disebut?", "N+1 query", []string{"Cartesian join", "Full table scan", "Deadlock query"}, DifficultySulit},
	{"Algoritma pencarian jalur terpendek pada graf berbobot non-negatif adalah?", "Dijkstra", []string{"Kruskal", "Prim", "Depth-First Search"}, DifficultySulit},
	{"Teknik menyimpan hasil submasalah agar tidak dihitung berulang disebut?", "Dynamic programming", []string{"Backtracking", "Greedy", "Brute force"}, DifficultySulit},
	{"Struktur data yang umum dipakai untuk mengimplementasikan priority queue adalah?", "Heap", []string{"Stack", "Linked List", "Trie"}, DifficultySulit},
	{"Traversal Binary Search Tree yang menghasilkan data terurut naik adalah?", "In-order", []string{"Pre-order", "Post-order", "Level-order"}, DifficultySulit},
	{"Serangan yang membuat browser korban mengirim request tak diinginkan memakai sesinya adalah?", "CSRF", []string{"XSS", "SSRF", "SQL Injection"}, DifficultySulit},
	{"Cara yang tepat menyimpan password di database adalah?", "Hash bcrypt atau Argon2 dengan salt", []string{"Enkripsi Base64 dengan salt", "Hash MD5 satu kali tanpa salt", "Teks asli di kolom tersembunyi"}, DifficultySulit},
	{"Mekanisme browser yang mengatur izin request lintas origin lewat header server adalah?", "CORS", []string{"CSP", "HSTS", "CSRF token"}, DifficultySulit},
	{"Prinsip SOLID yang menyatakan satu class hanya punya satu alasan untuk berubah adalah?", "Single Responsibility", []string{"Open/Closed", "Liskov Substitution", "Dependency Inversion"}, DifficultySulit},
	{"Di database, sifat operasi yang tidak bisa dibagi (berhasil semua atau batal semua) disebut?", "Atomicity", []string{"Isolation", "Durability", "Consistency"}, DifficultySulit},
	{"Di JavaScript, proses memindahkan deklarasi var ke awal scope secara konseptual disebut?", "Hoisting", []string{"Closure", "Bubbling", "Shadowing"}, DifficultySulit},
	{"Algoritma pengurutan yang rata-rata O(n log n), in-place, tetapi tidak stabil dan terburuknya tetap O(n log n) adalah?", "Heap Sort", []string{"Merge Sort", "Quick Sort", "Bubble Sort"}, DifficultySulit},
	{"Di Python, perbedaan operator is dengan == adalah?", "is membandingkan identitas objek", []string{"is membandingkan nilai objek", "is hanya berlaku untuk string", "is mengubah tipe sebelum membandingkan"}, DifficultySulit},
	{"Di Python, fungsi yang memakai yield akan menghasilkan?", "Generator", []string{"Iterator list", "Coroutine thread", "Tuple"}, DifficultySulit},
	{"Di Python, sintaks @nama di atas definisi fungsi disebut?", "Decorator", []string{"Annotation tipe", "Macro", "Pointer fungsi"}, DifficultySulit},
	{"Di PHP, perbedaan require dan include saat file tidak ditemukan adalah?", "require menghentikan skrip dengan fatal error", []string{"include menghentikan skrip dengan fatal error", "Keduanya diam tanpa pesan apa pun", "require hanya memberi warning lalu lanjut"}, DifficultySulit},
	{"Di PHP, cara aman menjalankan query berisi input pengguna dengan PDO adalah?", "Prepared statement dengan parameter", []string{"Menyambung input langsung ke query", "Memakai addslashes pada seluruh query", "Mengubah input menjadi huruf kecil"}, DifficultySulit},
	{"Di PHP, fungsi yang disarankan untuk membuat hash password adalah?", "password_hash()", []string{"md5()", "sha1()", "base64_encode()"}, DifficultySulit},
	{"Di JavaScript, nilai this pada arrow function ditentukan oleh?", "Scope tempat fungsi itu ditulis", []string{"Objek yang memanggil fungsi itu", "Argumen pertama yang dikirim", "Selalu objek global window"}, DifficultySulit},
	{"Di JavaScript, hasil dari [10, 1, 5].sort() adalah?", "[1, 10, 5]", []string{"[1, 5, 10]", "[10, 5, 1]", "[10, 1, 5]"}, DifficultySulit},
	{"Di JavaScript, Promise.all akan reject ketika?", "Salah satu promise reject", []string{"Semua promise reject", "Promise terakhir saja reject", "Promise pertama selesai"}, DifficultySulit},
	{"Di C++, agar method class turunan terpanggil lewat pointer class induk, method induk harus?", "virtual", []string{"static", "inline", "const"}, DifficultySulit},
	{"Di C++, std::move pada dasarnya melakukan?", "Cast menjadi rvalue reference", []string{"Pemindahan byte di memori", "Penyalinan mendalam objek", "Penghapusan objek asal"}, DifficultySulit},
	{"Di C++, menghapus array yang dibuat dengan new[] harus memakai?", "delete[]", []string{"delete", "free()", "remove[]"}, DifficultySulit},
	{"Di Java, komponen JVM yang membebaskan memori objek tak terpakai adalah?", "Garbage Collector", []string{"Class Loader", "JIT Compiler", "Bytecode Verifier"}, DifficultySulit},
	{"Di Java, jika equals() di-override, method yang juga harus di-override adalah?", "hashCode()", []string{"toString()", "compareTo()", "clone()"}, DifficultySulit},
	{"Di Java, kata kunci untuk membatasi sebuah blok agar dijalankan satu thread pada satu waktu adalah?", "synchronized", []string{"volatile", "transient", "atomic"}, DifficultySulit},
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

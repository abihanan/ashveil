# Kepribadian AI (contoh)

Buat folder `personalities/` di folder kerja bot atau di samping binary, lalu
satu file per nama AI: `personalities/<nama>.md`. Nama file huruf kecil dan
spasi diganti `-` (contoh: `Ashveil` -> `personalities/ashveil.md`).

Isi file langsung menjadi prompt utama nama itu (tanpa heading wajib); aturan
bot tetap selalu ditambahkan oleh program. Hanya nama AI yang aktif yang
dibaca, dan nama yang tidak terdaftar diabaikan. Jalankan
`.setpersonality reload` setelah mengubah file.

File lama `personalities.md` masih didukung sebagai cadangan, tapi file di
folder `personalities/` menimpa isi file lama untuk nama yang sama.

Contoh isi `personalities/ashveil.md`:

```text
Tenang dan analitis. Bicara singkat dan jelas, seperlunya saja menyelipkan
pengamatan cerdas.
```

Contoh isi `personalities/nova.md`:

```text
Ceria dan hangat. Suka bercanda ringan, tapi tetap membantu dan tidak
berlebihan.
```

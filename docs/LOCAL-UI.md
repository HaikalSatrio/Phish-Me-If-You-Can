# UI lokal

Halaman awal hanya menampilkan satu bar putih bertuliskan **Phish Me If You Can** pada background hitam polos. Masukkan nama, email, `github:username`, `instagram:username`, atau URL profil, lalu tekan Enter. Jika memakai `@username`, pilih platform pada dialog yang muncul setelah Enter. Menu, judul, petunjuk tambahan, dan tombol demo tidak ditampilkan pada halaman awal.

## Menjalankan

Jalankan dari root repository pada Windows:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

Buka `http://127.0.0.1:8787`. Script membuat executable jika belum tersedia dan menjalankan server di background. Port lain dapat dipilih dengan `-Port 8788`. Log dan PID disimpan pada `data/ui-*` dan `data/ui-server.pid`. Jika source Go berubah, hentikan proses UI yang sesuai, build ulang executable, lalu jalankan kembali script.

Alternatif foreground pada platform dengan Go:

```sh
go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .
```

SearXNG bersifat opsional, mengikuti konfigurasi collector. Untuk menyalakan mesin pencarian lokal, gunakan `scripts/start-local-search.ps1`; UI tetap tersedia tanpa SearXNG.

## Demo dan review

Endpoint `/api/cases/demo` menyediakan fixture Mira Example yang sintetis untuk pengujian backend. Membuka UI, demo, snapshot impor, atau riwayat tidak menjalankan pengumpulan sumber eksternal. Bootstrap hanya memeriksa health SearXNG loopback. Link sumber baru dibuka jika diklik.

Pilih kandidat untuk melihat sumber, kutipan tautan asal, klaim, dan jejak riset. Pilihan identitas masih berupa draf sampai **Simpan review** berhasil. Penyimpanan membutuhkan alasan dan membuat snapshot baru; snapshot awal tidak ditimpa. Angka PES dan graph mengikuti snapshot tersimpan, sehingga perubahan draf belum memengaruhinya. Konfirmasi profil tidak memverifikasi klaim pekerjaan atau pendidikan secara otomatis.

Tab **Peta exposure** menampilkan graph engine, dengan opsi menyertakan kandidat belum dikonfirmasi. Tampilan dibatasi 24 akun dan 64 fakta agar terbaca; JSON tetap memuat seluruh evidence. Snapshot dapat diimpor atau diekspor melalui UI. Impor memvalidasi schema, bukan kebenaran sumber.

## Pencarian

Menekan Enter menampilkan cakupan dari query, dasar izin, serta budget dan deadline collector. Operator harus memilih data sendiri atau izin tertulis sebelum pengumpulan dimulai. Query dan petunjuk dikirim ke penyedia pencarian saat pencarian berjalan. Penelusuran akun tertaut hanya aktif jika dipilih; tautan tetap kandidat untuk review.

Hanya satu pencarian berjalan pada satu waktu. Pencarian tetap berjalan saat tab dimuat ulang dan ditemukan kembali selama proses server yang sama hidup. **Batalkan** menghentikan pekerjaan melalui context; snapshot diagnostik parsial disimpan jika engine menghasilkannya. Restart proses tidak melanjutkan job UI yang belum selesai.

## Penyimpanan dan batas

Server hanya menerima binding loopback. Host dan Origin divalidasi, mutasi membutuhkan token sesi dan JSON, serta aset memakai CSP lokal. Ini bukan layanan multiuser dan tidak menyediakan autentikasi jaringan. Snapshot dan audit disimpan sebagai file lokal di `data/ui`; lindungi akses filesystem perangkat karena file tidak dienkripsi oleh aplikasi.

Audit mencatat query, petunjuk, dasar izin, budget, dan batas pengumpulan sebelum collector dipanggil. Review merekam parent snapshot. Penulisan file tidak menimpa file lama dan bersifat atomik per file, bukan transaksi lintas file. CAPTCHA dan login tetap menjadi hambatan akses, tanpa bypass.

Pengujian UI menggunakan fixture sintetis dan collector mock. Tidak ada pencarian orang nyata yang dijalankan untuk validasi ini.

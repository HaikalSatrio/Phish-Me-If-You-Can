# UI lokal

Halaman awal menampilkan judul **Phish Me If You Can**, subjudul singkat berbahasa Inggris, dan satu input putih pada background hitam polos. Langkah pertama menerima nama, email, `github:username`, `instagram:username`, atau URL profil. Tekan Enter untuk menjawab kantor, kemudian kota atau wilayah. Kedua petunjuk tambahan bersifat opsional dan dapat dilewati dengan Enter pada input kosong. Escape kembali ke langkah sebelumnya dengan jawaban tetap tersimpan. Halaman awal tetap hanya berisi judul, subjudul, dan satu input. Tekan Enter untuk melanjutkan. Tanda X bergaris tipis dalam lingkaran kecil hanya muncul saat input terisi dan menghapus isinya; tidak ada tombol centang, paragraf petunjuk, atau penghitung langkah. Setelah tiga langkah, dialog menampilkan ringkasan petunjuk dan dasar izin sebelum pengumpulan berjalan. Untuk `@username`, platform dipilih di dialog tersebut. Pergantian subjudul memakai animasi singkat yang mengikuti preferensi reduced motion.

## Menjalankan

Jalankan dari root repository pada Windows:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

Buka `http://127.0.0.1:8787`. Script membangun executable jika belum ada atau jika source Go (`cmd/`, `internal/`, `go.mod`, `go.sum`) lebih baru, lalu menjalankan server di background. Jika server UI dari executable lama masih berjalan di port tersebut, script menghentikannya dan menjalankan build terbaru; `-Restart` memaksa restart. Port lain dapat dipilih dengan `-Port 8788`. Log dan PID disimpan pada `data/ui-*` dan `data/ui-server.pid`. File `web/` dibaca langsung dari disk, jadi perubahan UI cukup dengan reload halaman.

Alternatif foreground pada platform dengan Go:

```sh
go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .
```

SearXNG bersifat opsional, mengikuti konfigurasi collector. Untuk menyalakan mesin pencarian lokal, gunakan `scripts/start-local-search.ps1`; UI tetap tersedia tanpa SearXNG.

## Demo dan review

Endpoint `/api/cases/demo` menyediakan fixture Mira Example yang sintetis untuk pengujian backend. Membuka UI, demo, snapshot impor, atau riwayat tidak menjalankan pengumpulan sumber eksternal. Bootstrap hanya memeriksa health SearXNG loopback. Link sumber baru dibuka jika diklik.

Pilih kandidat untuk melihat sumber, kutipan tautan asal, klaim, dan jejak riset. Pilihan identitas masih berupa draf sampai **Simpan review** berhasil. Penyimpanan membutuhkan alasan dan membuat snapshot baru; snapshot awal tidak ditimpa. Angka PES dan graph mengikuti snapshot tersimpan, sehingga perubahan draf belum memengaruhinya. Konfirmasi profil tidak memverifikasi klaim pekerjaan atau pendidikan secara otomatis.

Ringkasan di atas daftar kandidat ditulis untuk pembaca awam dalam bahasa Inggris dan dibangun oleh `report.Brief`, sama dengan bagian atas laporan HTML. Isinya: tingkat paparan (**Low** < 25, **Moderate** < 50, **High** < 75, selebihnya **Very high**) beserta skor dari 100; **What gives you away**, yaitu jenis data yang paling berpengaruh dengan label efek Major (≥ 20% skor), Moderate (≥ 7%), atau Minor, serta tempat data itu ditemukan; **Scam messages someone could write about you**, yaitu skenario yang sudah bisa ditulis (support ≥ threshold) atau belum, beserta data yang dimiliki atau masih kurang; dan **What to do first**, yaitu langkah yang dimulai dengan menghapus kontak publik, lalu langkah remediation, beserta tautan halaman dan perkiraan skor setelahnya. Nomor telepon, email, dan nilai lain ditampilkan utuh agar pemilik dapat memastikan halaman itu memang miliknya; nomor yang sama dengan penulisan berbeda (misalnya `+62 822…` dan `0822…`) hanya ditampilkan sekali. Shapley, prasyarat skenario, dan cut remediation ada di lipatan **Technical details for researchers**. Ringkasan disembunyikan selama ada draf review yang belum disimpan.

Bagian **Check these details** di ringkasan mendaftar setiap detail yang dipakai skor dan yang ditahan, satu baris per nilai, beserta halaman tempatnya. Nomor atau email yang ditemukan di samping nama pada halaman yang bukan profil subjek ditanyakan lebih dulu (**Yes, it's mine** / **Not mine**) dan tidak dihitung sebelum dijawab. **Not mine** mengeluarkan nilai itu dari skor, tema, dan langkah di semua halaman; **Undo my answer** mengembalikannya. Jawaban tetap berupa draf sampai disimpan; penyimpanan memanggil `POST /api/cases/{id}/facts`, membuat snapshot baru dengan audit `review-facts`, dan tidak mengubah snapshot induk atau sumbernya. Acara yang lebih dari 2 tahun sebelum pengumpulan ditandai terlalu lama dan tidak dihitung. Detail yang sudah dimuat ensiklopedia atau tiga situs berita ditandai sudah diketahui umum, beserta nama situsnya, dan tidak dihitung. Laporan HTML mencantumkan detail yang ditahan di bagian "Details we didn't count". Bagian ini berada tepat di bawah **What gives you away**; daftarnya langsung terbuka bila tidak ada yang perlu dijawab.

Subjek yang mengonfirmasi halaman ensiklopedia atau berita tentang dirinya mendapat catatan **In the public eye** di bagian atas ringkasan dan laporan: detail yang sudah publik tidak dihitung dan tidak perlu disembunyikan; risikonya ada pada detail yang tidak banyak diketahui dan pada orang yang menyamar sebagai subjek, sehingga subjek disarankan mengumumkan akun dan nomor resminya dan bahwa ia tidak pernah meminta uang, kode, atau perubahan pembayaran lewat pesan.

Tab **Claims** menampilkan setiap klaim pekerjaan, pendidikan, atau jabatan beserta kutipan, periode, dan sumbernya. Tiga tombol per klaim mencatat keputusan: **Quote supports it** (ACCEPT), **Not supported** (REJECT), atau **Not reviewed** (PENDING). Keputusan tetap berupa draf sampai **Save claim review** disimpan dengan alasan. Penyimpanan memanggil `POST /api/cases/{id}/relations` dan membuat snapshot baru beserta audit `review-relations`; snapshot induk tidak berubah dan keputusan yang sama dengan sebelumnya tidak dicatat ulang. Klaim yang diterima mengisi ringkasan company, role, dan pendidikan pada profil. Klaim tetap berstatus `UNVERIFIED`, tidak mengubah keputusan identitas, dan tidak masuk PES. Klaim yang ditolak dipindahkan ke daftar **Rejected claims** dan dapat dibuka kembali dengan **Not reviewed** atau diterima. Perilaku ini sama dengan perintah CLI `review-relation`, yang kini memakai fungsi yang sama (`enrich.ReviewRelations`).

Tab **Exposure map** menampilkan graph engine, dengan opsi menyertakan kandidat belum dikonfirmasi dan opsi menampilkan clue yang dibaca dari judul dan cuplikan (status `DERIVED`, garis putus-putus). Fakta dikelompokkan per kategori (identity, contact, work & study, places & events, social) dan dapat disaring dengan chip kategori. Fakta yang dimiliki beberapa akun bergaris tebal dengan penanda `×N`. Klik node untuk melihat status, kutipan sumber, aturan pembaca, scope atribusi (profil subjek, di samping nama, atau konteks halaman), akun pemilik, dan tautan sumber; edge yang terhubung disorot. Akun web diberi label host dan judul halaman agar posting pada situs yang sama dapat dibedakan. Tampilan dibatasi 24 akun, 18 fakta per kategori, dan 90 fakta total; JSON tetap memuat seluruh evidence. Snapshot dapat diimpor atau diekspor melalui UI. Impor memvalidasi schema, bukan kebenaran sumber.

## Pencarian

Menekan Enter menampilkan cakupan dari query, dasar izin, serta budget dan deadline collector. Konfigurasi default mengumpulkan hingga 20 kandidat dengan budget 40 request dan deadline sesi 150 detik. Operator harus memilih data sendiri atau izin tertulis sebelum pengumpulan dimulai. Query dan petunjuk dikirim ke penyedia pencarian saat pencarian berjalan. Penelusuran akun tertaut hanya aktif jika dipilih; tautan tetap kandidat untuk review.

Hanya satu pencarian berjalan pada satu waktu. Pencarian tetap berjalan saat tab dimuat ulang dan ditemukan kembali selama proses server yang sama hidup. **Batalkan** menghentikan pekerjaan melalui context; snapshot diagnostik parsial disimpan jika engine menghasilkannya. Restart proses tidak melanjutkan job UI yang belum selesai.

## Penyimpanan dan batas

Server hanya menerima binding loopback. Host dan Origin divalidasi, mutasi membutuhkan token sesi dan JSON, serta aset memakai CSP lokal. Ini bukan layanan multiuser dan tidak menyediakan autentikasi jaringan. Snapshot dan audit disimpan sebagai file lokal di `data/ui`; lindungi akses filesystem perangkat karena file tidak dienkripsi oleh aplikasi.

Audit mencatat query, petunjuk, dasar izin, budget, dan batas pengumpulan sebelum collector dipanggil. Review merekam parent snapshot. Penulisan file tidak menimpa file lama dan bersifat atomik per file, bukan transaksi lintas file. CAPTCHA dan login tetap menjadi hambatan akses, tanpa bypass.

Pengujian UI menggunakan fixture sintetis dan collector mock. Tidak ada pencarian orang nyata yang dijalankan untuk validasi ini.

Uji alur input tanpa jaringan dapat dijalankan dengan `node --test tests/ui-story.test.cjs`. Pengujian mencakup petunjuk wajib, pemetaan jawaban, melewati petunjuk opsional, pemilihan platform username, dan koreksi lewat langkah sebelumnya.

## Spatial background

The landing page includes a local Three.js scene: a starfield with real depth and an input-driven camera journey. The planet and orbital ring have been removed. Each Enter advances the camera to a new spatial stop as the next input enters with a depth transition. Escape reverses the route and restores the previous answer. Typing adds a brief response to the stars; focusing the input adds a subtle highlight. The gray search input stays above the decorative canvas, without a border or focus glow. The canvas does not capture pointer or keyboard input and is hidden on the results view.

Animation is capped at 30 fps and pixel ratio 1.5. Rendering pauses in hidden tabs and on the results view. Reduced motion renders a static scene. Without WebGL2, or if initialization fails, the regular search interface remains available. No CDN requests, downloaded textures, or third-party runtime scripts are required.

Source lives in `ui/`; the prebuilt `web/ambient.js` is committed so the Go server can run without Node. Rebuild after changing the scene:

```sh
npm ci
npm run build:visual
npm run test:ui
```

Three.js and esbuild versions are pinned in `package-lock.json`. The Three.js MIT license is retained at `web/vendor/THREE-LICENSE.txt`. CI rebuilds the visual and runs the UI, geometry, and fallback checks. GPU rendering and the final visual composition still need direct browser review because the preview host was unavailable during implementation.

The scene receives step numbers and focus/typing activity only, without input values. These events stay inside the local page. Reduced motion jumps directly to the current spatial stop and removes the input transition.

Initial UI look: typography, spacing, restrained glass styling, dark review dialogs, and labeled clue summaries are consolidated in `web/experience.css`; `web/app.css` retains the case and evidence workspace styles. The input action is disabled until the local session is ready and a required clue is present. Optional clues remain skippable. The review shows only the fields that were provided.

The glass input uses a lighter translucent surface and dark text. The custom circular clear control replaces the native search cancel icon; it clears only the current answer and does not advance the flow.

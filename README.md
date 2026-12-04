# Phish Me If You Can

UI lokal memakai alur bertahap dengan judul **Phish Me If You Can**, background hitam polos, dan satu input putih. Mulai dari nama, email, username, atau URL; kantor dan lokasi ditanyakan satu per satu dan dapat dilewati. Jalankan `powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1`, lalu buka `http://127.0.0.1:8787`. Lihat [panduan UI lokal](docs/LOCAL-UI.md).

Pencarian sekarang menerima `-email`, beberapa `-organization`, dan `-discover-accounts` untuk menelusuri akun publik tertaut. Hasil tetap kandidat terpisah dengan asal tautan dan bukti untuk review; tidak otomatis menjadi identitas terkonfirmasi atau fakta exposure. CAPTCHA/login dilaporkan sebagai hambatan akses, tanpa bypass. Lihat [panduan, batas, resume, dan demo offline](docs/PUBLIC-ACCOUNT-DISCOVERY.md).

Mesin Go untuk analisis exposure dari evidence publik dalam penelitian defensif. Prototipe ini mengikuti Build Guidelines dan menyediakan evidence ingestion, review identitas, penyimpanan lokal, serta lima dimensi Personal Exposure Score (PES).

Collector Instagram Go terintegrasi melalui `search -source instagram -username HANDLE`, URL profil, dan profil Instagram yang ditemukan dalam pencarian web. Jika pencarian nama tidak menemukan profil Instagram, collector memeriksa langsung paling banyak tiga handle yang dibentuk dari kata-kata nama subjek (misalnya slug LinkedIn `nama-depan-belakang-1a2b` lalu `depan_belakang`, `depanbelakang`, `depan.belakang`). Profil hanya disimpan jika nama, bio, atau caption sampelnya menyebut nama subjek; kepemilikan tetap belum terverifikasi. Pemeriksaan berhenti saat Instagram membatasi akses atau tidak dapat dihubungi. Hasil SearXNG dengan URL pengalihan tanpa host (misalnya `/go/v1/...` dari Brave) dipulihkan dari pola `(@handle) • Instagram`, TikTok, Threads, atau X pada judul. Mention template caption seperti `@teman`, `@kamu`, atau `@3` tidak dijadikan clue. Caption, waktu unggahan, akun penerbit, dan provenance disimpan; petunjuk caption tetap belum terverifikasi. Tidak memerlukan Python. Lihat [pemakaian, batas akses, dan pengujian Instagram](docs/INSTAGRAM-COLLECTOR.md).

Evaluasi yang dapat dijalankan ulang tersedia melalui `pmiyc benchmark -out data/benchmark.json`. Tambahkan `-model qwen2.5:7b` untuk membandingkan rules dan Ollama pada input identik. Corpus awal berisi 24 kasus sintetis, bukan ukuran akurasi web. Lihat [panduan benchmark](docs/BENCHMARK.md).

Matriks internasional berisi 200 nama publik dengan empat mode pencarian dan ekstraksi. Runner menyimpan checkpoint dan membandingkan rules dengan Qwen pada observasi yang sama. Lihat [metode pengujian, batas cakupan, dan cara menjalankan ulang](docs/MATRIX-EVALUATION.md).

Setelah konfirmasi identitas, `pmiyc profile -input data/hasil-reviewed.json -out data/profile-report.json` menggabungkan klaim dari profil terkonfirmasi dengan kutipan, periode, sumber, dan penanda employer yang perlu diperiksa. Lihat [ringkasan profil](docs/PROFILE-SUMMARY.md).

Hubungan nama panggung dan nama publik sekarang diekstrak dari kutipan eksplisit tanpa Ollama. Nama yang ambigu tetap dipisahkan untuk review, dan pencarian nama saja dapat menambahkan query biografi dalam budget yang sama. Lihat [cara kerja dan hasil uji 17 query](docs/PUBLIC-NAMES.md).

`pmiyc graph -input data/hasil-reviewed.json -out data/graph.json -dot data/graph.dot` menyusun exposure graph: subjek, akun dengan identitas yang diterima, dan fakta publik yang diekspos akun tersebut. Fakta dikelompokkan sebagai identity, contact, affiliation, routine, atau social. Fakta yang sama pada beberapa akun menjadi satu node, sehingga kombinasi exposure terlihat. Caption Instagram menyumbang node post beserta hashtag, mention, dan label lokasi atau acara. Metadata penemuan (judul, cuplikan, teks halaman) dikecualikan seperti pada PES. Tambahkan `-include-unconfirmed` untuk memeriksa kandidat yang belum dikonfirmasi; kandidat yang ditolak selalu dikecualikan. File DOT dapat dirender dengan Graphviz (`dot -Tpng data/graph.dot -o graph.png`). Graph hanya menata ulang evidence yang ada; atribusi Shapley dan remediasi dihitung di laporan PES.

Sejak `exposure-graph-v2`, lapisan perantara `internal/clues` (`clues-v2`) membaca judul, cuplikan, deskripsi, teks halaman, dan caption Instagram dengan aturan deterministik yang tidak bergantung pada nama tertentu, lalu menambahkan node berstatus `DERIVED`: jabatan dan organisasi, sekolah (SD/SMP/SMA/SMK, High School) dan universitas, field berlabel ("Lokasi:", "Pendidikan:", "Hobi:"), lokasi (termasuk singkatan seperti "jakbar"), hobi, komunitas atau grup tempat subjek memposting atau bereaksi, tim, acara, nomor induk di samping nama, @mention, hashtag, serta email dan nomor telepon pribadi. Setiap clue menyimpan kutipan, aturan, ID evidence, dan scope: `profile` (profil milik subjek atau kandidat terkonfirmasi), `near-name` (teks tepat di sekitar nama subjek), atau `page` (bagian lain halaman yang menyebut subjek). Clue personal (lokasi, hobi, kontak, jabatan, komunitas, nomor induk) hanya diambil dari scope `profile` atau `near-name`, sehingga data orang lain pada halaman yang sama tidak dikaitkan ke subjek; scope `page` hanya menyumbang konteks seperti sekolah, organisasi, dan acara. Daftar nama berhuruf kapital diperlakukan sebagai roster. Institusi yang muncul tepat setelah nama acara dan kata seperti "di", "at", atau "diselenggarakan oleh" dalam klausa yang sama ("iFest 2025 di Universitas X") dicatat sebagai tempat acara (`location_label`, aturan `event-venue`), bukan pendidikan subjek; frasa seperti "mahasiswa di" tetap dibaca sebagai afiliasi. Pencocokan nama mengabaikan huruf besar, urutan, dan aksen. Clue tetap dapat keliru dan hanya masuk PES lewat `derived_clues` pada policy (lihat bawah). Gunakan `-observed-only` untuk graph tanpa clue.

PES adalah indeks eksperimental exposure, bukan probabilitas seseorang akan terkena phishing. Bobot, threshold, dan rubric contoh belum divalidasi secara empiris.

Perbaikan algoritma terbaru mencakup pemetaan field GitHub HTML, preservasi konflik/provenance ketika hasil digabung, filter benturan nama pada judul profil, dan pendidikan eksplisit dalam prosa. Lihat [hasil sebelum/sesudah dan pekerjaan berikutnya](docs/ALGORITHM-PROGRESS-2026-11-28.md). Evaluasi terbaru bersifat offline dan sintetis; bukan ukuran akurasi web atau identitas nyata.

Koreksi lanjutan untuk implementasi yang sudah ada tersedia pada `relations-v13`: penanganan pertanyaan, atribusi tautan profil, konten tersembunyi, provenance nama, dan pengikatan alias. Lihat [bukti regresi perbaikan](docs/EXISTING-REPAIRS-2026-11-28.md).

## Menjalankan

Memerlukan Go 1.26 atau lebih baru untuk build. Executable yang sudah dibuat dapat langsung dijalankan. Jalankan dari root repository:

```sh
go build -o bin/pmiyc ./cmd/pmiyc
go run ./cmd/pmiyc import -input fixtures/kevin.json -out data/kevin.json
go run ./cmd/pmiyc analyze -input data/kevin.json -out data/kevin-report.json
go run ./cmd/pmiyc analyze -input fixtures/laura.json
go run ./cmd/pmiyc review -input data/kevin.json -candidate kevin-profile-other -decision REJECT -out data/kevin-reviewed.json
go test ./...
```

Pada Windows, executable build dapat diberi nama `bin/pmiyc.exe`. Semua output file harus memakai nama yang belum ada. Review menyimpan snapshot baru sehingga input asli tetap tersedia.

Pencarian baru memakai `configs/collector-default-v3.json`: jeda minimum 1 detik per host (6 detik untuk pencarian), cooldown persisten sesuai `Retry-After`, maksimal satu retry, dan maksimal 5 detik menunggu cooldown. Konfigurasi default mengumpulkan hingga 20 kandidat dengan budget 40 request dan deadline sesi 150 detik. Semua percobaan tetap memakai budget dan deadline sesi. Profil ini memakai resolver sistem, kecuali `html.duckduckgo.com` yang di-resolve lewat DNS-over-HTTPS Cloudflare karena sebagian resolver ISP memblokir DuckDuckGo; kegagalan DNS itu sebelumnya menurunkan coverage setiap pencarian. TLS tetap standar. Penyesuaian TLS Bing pada `collector-reliable-v4.json` tetap opsional. Sesi lama yang dibuat dengan `collector-default-v2.json` di-resume dengan `-config configs/collector-default-v2.json`. Proses yang dijalankan dari direktori kerja yang sama berbagi state di `data/access-state`.

Untuk melanjutkan sesi lama, berikan konfigurasi asli secara eksplisit, misalnya `search -input data/sesi-lama.json -config configs/collector-v1.json`. Konfigurasi dan observasi lama tidak dimigrasikan otomatis. Jika proses berhenti paksa dan meninggalkan lock, ikuti [panduan pemulihan state](docs/ACCESS-RELIABILITY.md); jangan menghapus state untuk mengabaikan cooldown.

Perintah `graph` memvalidasi policy sebelum menulis output. JSON dan DOT harus memakai path berbeda; keduanya dipublikasikan melalui temporary file tanpa menimpa file yang sudah ada. Publikasi aman berlaku per file, bukan transaksi gabungan: jika output kedua gagal, output pertama dapat tetap tersimpan.

## Isi versi awal

- Dataset sintetis Kevin dan Laura, termasuk kandidat lain dengan nama sama.
- Validasi schema, provenance, timestamp, confidence, dan referensi evidence.
- Deduplikasi fakta observed per kandidat, dengan sumber dan ID asal tetap tersedia.
- Keputusan identitas ACCEPTED, REVIEW, ABSTAIN, atau REJECTED.
- Lima dimensi PES dan dukungan prasyarat skenario yang bisa diperiksa.
- Kebijakan scoring berversi. `configs/experimental-v2.json` adalah default UI dan CLI; `configs/experimental-v1.json` tetap tersedia untuk mereproduksi laporan lama (`analyze -policy configs/experimental-v1.json`).
- Coverage = sumber yang selesai (SUCCESS atau EMPTY) dibagi semua sumber yang dicoba dalam satu pencarian; ini kelengkapan pengumpulan, bukan kelengkapan data di internet. PES hanya dihitung bila coverage >= `minimum_coverage` (0,75). Query lanjutan (biografi, riset handle) dicatat sebagai langkah `research` dengan event berawalan `research:` dan tidak dihitung dalam coverage sumber utamanya. Pada `experimental_v2`, `coverage_excludes` (`web:page:`, `web:remaining-results`) mengeluarkan pembacaan halaman hasil dari gate coverage: halaman itu berasal dari hasil pencarian yang sudah berhasil, kandidatnya tetap direview lewat judul dan cuplikan, dan penolakan situs (misalnya LinkedIn 999 atau 403) bersifat permanen sehingga mencari ulang tidak membantu. Jumlahnya dilaporkan di `excluded_coverage` (selesai/total), dan halaman yang tidak terbaca dicatat di `limitations` serta di UI karena fakta di halaman itu hilang dan PES bisa terlalu rendah. `experimental_v1` tetap menghitung semuanya.
- PES hanya memakai identitas ACCEPTED. Pada `experimental_v2`, clue `clues-v2` dengan scope `profile` atau `near-name` dari identitas ACCEPTED mengisi kategori konteks dan kontak sesuai pemetaan `derived_clues.kinds` (role, education, hobby, event_label→public_event, email, phone), termasuk kategori `education` dan skenario `campus_request`. Clue hanya memengaruhi contactability, context_richness, dan scenario_support; discoverability dan linkability tetap dari fakta OBSERVED. Setiap clue yang dipakai tercantum di `derived_facts` laporan beserta kutipan, aturan, scope, dan ID evidence sumbernya. Nilai tanpa huruf atau angka (misalnya nama tampilan "-") tidak dicatat sebagai fakta.
- Linkability identitas yang dikonfirmasi reviewer: kandidat web sering ber-confidence 0 karena collector tidak punya kecocokan untuk dihitung, sehingga linkability akun yang sudah di-CONFIRM menjadi 0. Pada `experimental_v2`, `confirmed_link_confidence` (0.9, sama dengan `accept_threshold`) menjadi confidence minimum untuk linkability identitas yang di-CONFIRM: konfirmasi manusia dianggap setidaknya seyakin batas penerimaan otomatis. Confidence yang lebih tinggi tetap dipakai, dan laporan mencatat berapa identitas yang dinaikkan di `limitations`. `experimental_v1` tidak berubah.
- Atribusi Shapley (RQ1): setiap laporan dengan PES memuat `attributions`. Pemainnya adalah setiap fakta OBSERVED yang dihitung dan setiap clue di `derived_facts`; nilai sebuah himpunan fakta adalah PES yang akan diterima himpunan itu saja dengan policy yang sama (himpunan kosong bernilai 0), sehingga nilai Shapley per fakta (`facts`) maupun per akun (`accounts`, akun sebagai pemain) berjumlah PES (`total`, sebelum pembulatan). Fakta yang sama dari dua akun berbagi nilainya; akun yang hanya mengulang fakta akun lain bernilai kecil. Discoverability dan linkability adalah rata-rata, jadi fakta lemah dapat bernilai negatif. Hingga 16 pemain dihitung eksak (`method: exact`); di atasnya memakai 5.000 urutan acak dengan seed dari hash input dan policy (`permutation_sampling`), sehingga hasil tetap dapat direproduksi dan jumlahnya tetap sama dengan PES. UI menampilkan kontributor terbesar di bawah skor.
- Remediasi min-cut (RQ2): pada `experimental_v2`, setiap laporan dengan PES memuat `remediation`. Sebuah skenario terbuka (`open_scenarios`) selama support-nya minimal `remediation.scenario_threshold` (0.5). Prasyarat skenario tetap terpenuhi selama ada satu fakta publik di kategorinya, jadi memutusnya berarti menyembunyikan semua fakta kategori itu di semua akun. Mesin mencari himpunan kategori dengan biaya terkecil yang membuat semua skenario turun di bawah ambang. Karena skenario membutuhkan prasyaratnya bersama-sama, ini adalah minimum-cost hitting set pada exposure graph, bukan max-flow min-cut biasa; jumlah kategori yang kecil memungkinkan enumerasi eksak (`method: exact`, hingga 20 kategori). Biaya per fakta mengikuti kategorinya (`costs`, default `default_cost` 1; username 3, email/phone/messaging_account 2). Biaya ini asumsi policy, bukan upaya yang diukur. Laporan memuat hingga tiga cut minimal termurah (`options`), masing-masing dengan fakta yang perlu disembunyikan (`actions`), biaya, support skenario sesudahnya, dan `pes_after`: PES kontrafaktual dengan coverage dan keputusan identitas tetap. UI menampilkannya di bawah atribusi PES; nilai yang sama di beberapa halaman ditampilkan sekali beserta daftar tempatnya, karena setiap tempat perlu disembunyikan dan dihitung biayanya sendiri.
- Pemetaan skenario: setiap skenario di laporan memuat `met` (kategori prasyarat yang sudah publik di akun terkonfirmasi) dan `missing`. UI menampilkannya di panel "What kinds of phishing messages your public facts support" di antara atribusi PES dan remediasi, beserta "Public hooks" berisi nilai konkret (misalnya minat atau event) yang membuat pretext itu spesifik; skenario dengan support di atas ambang ditandai terbuka.
- Laporan akhir: tombol **Open report** di UI (`GET /api/cases/{id}/report`, tambahkan `?download=1` untuk mengunduh) dan `pmiyc report -input data/hasil-reviewed.json -out data/laporan.html` menghasilkan satu file HTML mandiri tanpa script atau sumber eksternal, siap dicetak ke PDF. Isinya ringkasan bahasa sederhana ("In plain words"), PES, otorisasi yang tercatat (ditelusuri dari audit pencarian induk snapshot), akun terkonfirmasi beserta kontribusi skornya, fakta yang terekspos beserta sumbernya, lima dimensi PES, skenario, opsi remediasi, dan keterbatasan. Laporan membaca snapshot yang tersimpan, jadi simpan review terlebih dahulu.
- Narasi skenario (opsional, LLM lokal): dengan `-model` pada `report`/`serve` (mis. `qwen2.5:7b` via Ollama loopback), laporan menambah penilaian dalam bahasa Inggris hanya untuk skenario terbuka — ringkasan, "A believable version (illustration, not a message)", "Why it could work", contoh langkah penyerang, dan mitigasi. Tema tertutup tetap tampil beserta fakta yang belum ada, tanpa cerita serangan, sehingga laporan menjelaskan sendiri mengapa hanya tema terbuka yang punya pretext (mis. 2 dari 3 tema). Model menerima fakta per skenario, bukan daftar fakta global, beserta dua nilai yang wajib disebut: hook utama (hobi untuk komunitas, universitas untuk kampus, tempat kerja untuk pekerjaan) dan satu jangkar kedua yang dipilih deterministik (dua hobi yang sumbernya sama untuk komunitas; universitas + acara kampus untuk kampus). Cerita harus menyebut nama subjek dan nilai-nilai itu secara eksak; contoh yang mengutip fakta dari skenario lain dibuang, dan teks utama yang terkontaminasi fakta skenario lain ditolak. Nilai akun/sumber tidak dikirim ke model agar judul unggahan tidak dianggap fakta pribadi; platform, email, telepon, nama, atau acara yang tidak ada di fakta tidak boleh dikarang. Outputnya terikat JSON Schema, temperature 0, dan dilabeli sebagai review material. Pagar keamanan membuang baris yang menyerupai pesan siap kirim (subjek/salam/tautan+email); model tidak menulis isi email, subjek, atau instruksi pengiriman. Kalau Ollama mati atau validasi gagal, laporan tetap keluar tanpa bagian ini. Model dimuat saat panggilan pertama (cold start bisa ~90 detik di CPU); setelah hangat ~20–45 detik. Hangatkan model sebelum demo, atau naikkan `-narrate-timeout`.
- Penyimpanan snapshot JSON lokal dan output terstruktur untuk integrasi GUI mendatang.

Pencarian web tanpa API key, ekstraksi halaman publik, serta collector profil GitHub, DEV Community, dan Bluesky tersedia. Pencarian sosial menggunakan filter domain pada indeks pencarian. Confidence pencocokan dan discoverability memakai heuristic eksperimental yang dapat dikonfigurasi. Kandidat wajib direview sebelum scoring. Ekstraksi hubungan, LLM lokal opsional, dan UI lokal tersedia. Atribusi Shapley PES dan remediasi min-cut tersedia; persona builder, SSR, dan attack graph belum diimplementasikan.

## Koleksi gratis tanpa API key

Pencarian username baru menggunakan mode `auto`: API publik GitHub, DEV Community, dan Bluesky. Tidak memerlukan langganan atau API key. Untuk Bluesky, username pendek hanya dicoba sebagai `USERNAME.bsky.social`; masukkan handle lengkap untuk domain khusus. Hasil dari situs berbeda tetap menjadi kandidat terpisah.

```powershell
.\bin\pmiyc.exe search -username "YOUR_USERNAME"
.\bin\pmiyc.exe search -source auto -username "YOUR_USERNAME" -platform devto
.\bin\pmiyc.exe search -source devto -username "ben"
.\bin\pmiyc.exe search -source bluesky -username "bsky.app"
```

Untuk username, tersedia collector HTML langsung tanpa API serta perbandingan snapshot:

```powershell
.\bin\pmiyc.exe adapters
.\bin\pmiyc.exe search -source direct -username "HaikalSatrio" -platform github
.\bin\pmiyc.exe compare -before data/before.json -after data/after.json -out data/changes.json
```

Adapter langsung saat ini mencakup GitHub dan DEV Community. Setiap hasil menyimpan alasan deteksi, versi aturan, dan hash respons. Perbandingan tidak menganggap halaman yang gagal diakses sebagai penurunan exposure. Implementasi masih eksperimental; lihat [panduan collector langsung](docs/DIRECT_COLLECTION.md) untuk batas dukungan dan langkah penggunaan.

```powershell
.\bin\pmiyc.exe search -source web -name "Anton" -out data/anton-search.json
.\bin\pmiyc.exe candidates -input data/anton-search.json
.\bin\pmiyc.exe search -source web -name "Anton" -platform instagram
.\bin\pmiyc.exe search -source web -name "Haikal" -account "instagram:@haikal_satrio" -account "github:HaikalSatrio"
.\bin\pmiyc.exe next -input data/anton-search.json
.\bin\pmiyc.exe platforms
.\bin\pmiyc.exe search -source url -url "https://example.org"
```

Sumber `web` mencoba URL atau halaman akun yang diberikan lebih dulu, lalu SearXNG lokal di `http://127.0.0.1:8888`, HTML publik DuckDuckGo, Bing RSS, dan fallback judul Wikipedia berbahasa Inggris selama budget dan batas kandidat masih tersedia. Fallback Wikipedia hanya menerima judul atau redirect sumber dan melewati artikel disambiguasi; artikel tidak membuktikan identitas orang yang dimaksud. Ulangi `-account platform:username` untuk maksimal delapan petunjuk akun; setiap akun dicari pada platformnya sendiri dan tetap menjadi kandidat terpisah. Petunjuk tersimpan saat sesi dilanjutkan. Jangan gabungkan `-account` dengan `-username` atau `-platform`; gunakan pasangan platform dan username pada setiap flag. Untuk satu akun, `-username` dengan `-platform` tetap tersedia. URL eksplisit dapat dipakai melalui `-source web -url` atau `-source url -url`. Halaman hasil tebakan URL akun harus menyebut handle pada metadata dan tidak boleh berpindah ke akun lain. Kecocokan ini belum memverifikasi kepemilikan.

Pada indeks, username menjadi batas pencarian jika diberikan; kecocokan nama saja tidak cukup. Awalan `@` boleh digunakan. Tanpa petunjuk akun atau username, pencarian memakai nama. SearXNG mengirim kueri utama lebih dulu, lalu variasi dengan nama, perusahaan, atau lokasi, maksimal empat kueri per akun; jumlah halaman, bahasa, engine, dan rentang waktu dapat diatur dengan `search_pages`, `search_language`, `searxng_engines`, dan `search_time_range`. Perusahaan dan lokasi mengurutkan hasil tanpa membuang cuplikan yang tidak menyebutkannya. Semua tahap berbagi budget request dan batas kandidat. Teks halaman dibatasi 8.000 karakter dan tautan publik maksimal 50 per halaman. Mesin pencarian dapat memblokir akses atau memberikan hasil tidak relevan; hasil kosong belum membuktikan akun tidak ada.

Setelah pencarian, CLI menampilkan pertanyaan tindak lanjut sesuai bukti yang belum jelas. `pmiyc next -input data/hasil.json` menampilkan ulang pertanyaan tanpa request jaringan; tambahkan `-out data/pertanyaan.json` untuk JSON beserta kartu kandidat dan klaim sumber. Jalankan `pmiyc challenge -input data/hasil.json -out data/hasil-reviewed.json` untuk memilih profil secara interaktif, atau tambahkan `-interactive` pada pencarian baru. Pengguna dapat mengaitkan beberapa profil, menolak semuanya, atau menyatakan belum yakin. Keputusan dan alasannya disimpan tanpa mengubah snapshot asli. Identitas, employer, dan periode direview secara terpisah. Lihat [alur konfirmasi identitas](docs/IDENTITY-REVIEW.md) dan [validasi akun dan kualitas ekstraksi](docs/COMPARISON-ACCOUNT-QUALITY.md).

Ekstraksi menyimpan hubungan beserta subjek, kutipan, sumber, dan periode. Jabatan publik historis dipisahkan dari pekerjaan saat ini; pendidikan, keanggotaan, dan tempat lahir tidak menjadi company. Company/role diringkas dari hubungan deterministik atau usulan yang diterima operator. Beberapa role dan riwayat tampil sebagai klaim terpisah dengan referensi sumber; perusahaan yang berbeda tetap ambigu. Semua klaim tetap unverified dan tidak memengaruhi confidence identitas atau PES.

Company tidak dinonaktifkan dan tidak memerlukan input `-company` agar dapat terisi. Output menjelaskan field kosong, sedangkan JSON menyimpan `company_status`: misalnya `no_employment_claim`, `historical_only`, `ambiguous`, `period_conflict`, atau `pending_review`. Status ini menjelaskan hasil ekstraksi, bukan keadaan pekerjaan orang tersebut.

Gunakan `pmiyc enrich -input data/hasil-lama.json -out data/hasil-relasi.json` untuk memproses ulang snapshot. Tambahkan `-model qwen2.5:7b` untuk model lokal yang sudah dipasang, dan `-debug-extraction` jika memerlukan respons mentah. Alasan penolakan model dicatat per usulan. Perintah `review-relation` menyediakan keputusan ACCEPT/REJECT/PENDING tanpa mengubah input asli. Model tidak diunduh otomatis dan tidak memerlukan API berbayar. Lihat [panduan ekstraksi dan LLM lokal](docs/EXTRACTION.md) untuk konfigurasi, review, periode, serta batas validasi.

Mode tanpa Ollama mendukung pola pekerjaan dan headline yang umum, termasuk bentuk posesif dan nama organisasi setelah `of` atau `for`. Mode Ollama memilih potongan sumber dengan ID pendek agar aplikasi dapat memasang kutipan asli. Keduanya dapat dibandingkan pada snapshot yang sama; lihat [perbandingan tiga nama baru](docs/COMPARISON-NEW-NAMES.md) untuk hasil nyata dan keterbatasannya.

Sumber `google` tetap tersedia dan menggunakan Chrome atau Edge lokal dengan profil sementara. Tantangan Google masih dapat menghasilkan BLOCKED. Collector URL mengikuti redirect publik dengan batas request. Koleksi yang gagal tanpa kandidat menyimpan diagnostik dan mengembalikan exit code nonzero. Tanpa `-out`, nama file baru dibuat otomatis.

Jalankan `powershell -File scripts/start-local-search.ps1` untuk menyalakan Docker Desktop bila diperlukan, menjalankan SearXNG, dan menunggu layanan siap. Setelah itu, `search -source web` langsung memakai layanan tersebut tanpa tambahan `-config`. Untuk alamat layanan lain, atur `searxng_url` pada konfigurasi collector. Lihat [langkah menjalankan SearXNG](docs/WEB_AND_SOCIAL.md#optional-local-searxng). Akses mesin pencarian di belakangnya tetap bergantung pada jaringan dan pembatasan layanan.

`-username ben` berarti mengambil satu akun dengan username persis `ben`, bukan semua orang bernama Ben. Untuk penemuan berdasarkan nama gunakan `search -source web -platform devto -name "Ben"`. Hasil pencarian web dapat mencakup profil dan artikel, bukan daftar lengkap orang. Nama dengan spasi harus diberi tanda kutip, misalnya `-name "Haikal Satrio Dewandaru"`.

`-platform all` pada mode `auto` mencoba tiga collector API publik; pada mode `direct` mencoba dua adapter HTML; pada mode `web` mencoba 13 entri registry pencarian. Batas waktu dan budget tetap berlaku. Daftar pencarian tidak berarti setiap platform memiliki adapter profil. Teks, tautan, metadata halaman, dan cuplikan pencarian tidak digunakan untuk menghitung PES. Kandidat yang hanya berisi observasi halaman menghasilkan INSUFFICIENT_EVIDENCE walaupun dikonfirmasi.

Untuk GitHub gunakan `search -source github -username octocat`. Untuk Bluesky gunakan `search -source bluesky -username HANDLE`. Lihat [panduan web dan sosial](docs/WEB_AND_SOCIAL.md) serta [panduan GitHub](docs/COLLECTORS.md).

## Dokumen

- [Positioning, use cases, dan framing Arsenal](docs/POSITIONING.md) — premis consent-based phishing pre-mortem, kategori Human Attack Surface Management, dan batas klaim.
- [Keandalan akses, cooldown, DNS, dan TLS Bing di WSL](docs/ACCESS-RELIABILITY.md) — aktifkan dengan `-config configs/collector-reliable-v4.json`.
- [Penelusuran bertahap, bukti identitas, dan pendidikan](docs/ITERATIVE-RESEARCH.md)
- [Arsitektur](docs/ARCHITECTURE.md)
- [Spesifikasi PES](docs/PES_SPEC.md)
- [Panduan PES 1.0 bergaya CVSS (draft, belum diimplementasikan)](docs/PES-1.0-DRAFT.md)
- [Batas riset dan roadmap](docs/RESEARCH_SCOPE.md)

Data proyek dan laporan dapat memuat informasi pribadi. Direktori `data/` tidak disertakan dalam Git. Penyimpanan versi awal tidak terenkripsi.

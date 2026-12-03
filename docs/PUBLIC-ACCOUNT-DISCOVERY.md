# Pencarian berbasis petunjuk dan akun publik tertaut

CLI mendukung email publik, organisasi, kantor, lokasi, akun yang diketahui, dan penelusuran tautan akun. Tujuannya mengumpulkan kandidat yang dapat diperiksa, bukan menyatakan bahwa sebuah profil adalah akun kedua milik seseorang.

## Memulai

Gunakan akun/data milik sendiri atau yang berizin untuk dinilai. Contoh di bawah memakai identitas sintetis; ganti hanya dengan petunjuk yang sesuai scope pengujian.

```powershell
.\bin\pmiyc.exe search -source web -name "Mira Example" -email "mira@example.org" -organization "Orbit Labs" -organization "Cedar Community"
.\bin\pmiyc.exe search -source web -name "Mira Example" -company "Orbit Labs" -location "Bandung"
.\bin\pmiyc.exe search -source web -account "instagram:YOUR_HANDLE" -account "github:YOUR_HANDLE" -discover-accounts
.\bin\pmiyc.exe search -source web -url "https://your-authorized-public-profile.example/" -discover-accounts
```

`-email` diteruskan ke penyedia pencarian sebagai petunjuk eksplisit dan disimpan dalam snapshot lokal. Alamat harus berupa email biasa, tanpa display name atau operator pencarian. Domain dinormalisasi, mailbox tidak diubah atau dipecah menjadi tebakan username. Dukungan format dibatasi pada alamat ASCII sederhana yang divalidasi CLI; dukungan tersebut tidak membuktikan keberadaan atau kepemilikan mailbox.

Jika email diberikan, hasil indeks harus menyebut mailbox yang sama pada judul/cuplikannya. Email yang hanya muncul sebagai parameter URL tidak cukup. `mira+other@example.org`, `other.mira@example.org`, dan `mira@example.org.evil.test` berbeda dari `mira@example.org`. Dengan nama atau username tambahan, petunjuk identitas tersebut tetap diperiksa. Pembatasan ini dapat melewatkan akun yang tidak memublikasikan email; hasil kosong tidak membuktikan akun tidak ada. Akun eksplisit yang diberikan operator dan tautan sumber tetap merupakan kandidat sumber tersendiri, bukan bukti email atau kepemilikan bersama.

`-organization` dapat diulang untuk maksimal empat organisasi berbeda. Organisasi dipakai dalam variasi query dan pengurutan hasil, tidak menjadi fakta pekerjaan atau menaikkan confidence identitas. Organisasi saja tidak cukup untuk memulai pencarian orang; tambahkan nama, email, akun atau URL. `-company` tetap tersedia untuk petunjuk kantor dan perbandingan terhadap field sumber yang benar-benar terbaca. Variasi query SearXNG tetap dibatasi empat; budget/deadline dapat menghentikan varian sebelum semua petunjuk dicoba.

Email/organisasi didukung oleh mode pencarian web, SearXNG, DuckDuckGo, Bing, Google HTML, Brave, dan Google API. Adapter username/API langsung menolaknya agar petunjuk tidak diabaikan diam-diam. Google HTML saat ini membaca judul/link, sehingga email yang hanya ada di cuplikan dapat terlewat. Fallback judul Wikipedia dilewati pada query email, karena tidak dapat mempertahankan batas mailbox tersebut.

## Cara akun tertaut ditemukan

`-discover-accounts` mengizinkan penelusuran akun publik tambahan. Akun yang diberikan langsung melalui `-account` tetap diambil sebagai seed tanpa flag ini; penelusuran akun tambahan melalui tautan sumber, termasuk `rel="me"`, memerlukan flag tersebut. Penelusuran biografi publik biasa tetap tersedia.

Petunjuk tautan yang diterima meliputi `rel="me"`, label eksplisit seperti `My Instagram`, `Second account`, atau `Akun kedua`, dan tautan platform di area detail profil yang didukung. Tautan perusahaan, navigasi/footer, elemen tersembunyi, mention biasa, URL posting, jalur login, query redirect yang tidak dikenal, dan host tiruan tidak dipromosikan menjadi akun pribadi melalui aturan baru ini.

Route profil yang didukung: Instagram, GitHub, DEV, LinkedIn, Facebook, X/Twitter, TikTok, YouTube handle, Threads, Reddit user, Pinterest, dan Bluesky handle. Registry pencarian yang lebih luas tidak berarti setiap route mempunyai adapter profil khusus. Halaman yang tidak bisa dibaca dapat tetap berstatus `BLOCKED`.

Sebuah redirect dari akun yang dipublikasikan ke handle/platform lain tidak diterima sebagai kandidat akun tersebut. Alias route yang dikenal, seperti Twitter ke X, dapat dibandingkan tanpa menghapus URL/kutipan sumber aslinya. Nama/handle yang mirip tidak memverifikasi bahwa pemiliknya sama.

Tautan mengikuti budget request, batas kandidat, deadline, pembatalan, deduplikasi dan batas langkah riset yang sudah ada. Maksimal empat langkah `follow_link` digunakan dalam satu percobaan pengumpulan; batas tersebut bukan jaminan empat akun akan ditemukan. Percobaan saat resume tetap memakai sisa budget sesi. Hasil dapat mencakup biografi dan sumber pendukung, bukan hanya akun sosial. Tidak ada enumerasi akun private, pengecekan password, pengecekan keberadaan mailbox melalui login/reset, atau pengiriman pesan.

## Review dan melanjutkan sesi

```powershell
.\bin\pmiyc.exe next -input data/hasil.json -out data/kartu-review-baru.json
.\bin\pmiyc.exe challenge -input data/hasil.json -out data/hasil-reviewed.json
.\bin\pmiyc.exe search -input data/hasil.json -config configs/collector-default-v3.json -organization "Organisasi tambahan"
.\bin\pmiyc.exe search -input data/hasil.json -config configs/collector-default-v3.json -discover-accounts=false
```

Kartu review memuat `linked_from`, alasan penemuan, serta evidence tautan dengan kutipan dan provenance jika tersedia. Bukti tersebut adalah pernyataan dari sumber; sumber dapat keliru, usang, atau merujuk akun yang bukan milik subjek. Kandidat tetap `PENDING` dan memerlukan review. Konfirmasi identitas tidak memverifikasi semua klaim, dan input email/organisasi tidak otomatis menjadi evidence atau PES.

Email/organisasi/pilihan penelusuran disimpan saat resume. Konfigurasi harus sama dengan sesi asal. Email yang sudah ditetapkan tidak bisa diganti ke mailbox lain dalam sesi yang sama. `-discover-accounts=false` secara eksplisit mematikan penelusuran akun tambahan pada percobaan berikutnya, tanpa menghapus evidence yang sudah tersimpan. Snapshot lama tanpa field baru tetap dapat dibaca oleh versi ini; binary lama dengan decoder ketat dapat menolak snapshot baru.

## CAPTCHA, login dan pembatasan

Collector mengenali marker challenge, password form yang terlihat, kebutuhan JavaScript, consent dan pembatasan sumber. Hambatan dilaporkan sebagai `BLOCKED` dengan tindak lanjut sumber publik lain atau API berizin; bukan `EMPTY` atau evidence profil. Widget CAPTCHA biasa pada form kontak dan artikel yang membahas CAPTCHA diuji agar tidak selalu dianggap halaman pemblokiran.

Tidak ada bypass CAPTCHA/login, impor cookie browser, atau penyimpanan password pada perubahan ini. Gunakan antarmuka verifikasi normal layanan atau API resmi yang sesuai izin. Collector GitHub yang sudah ada mendukung token melalui `GITHUB_TOKEN`; token tidak ditulis ke snapshot konfigurasi. Tidak ada pengujian login/CAPTCHA pada layanan nyata dalam implementasi ini.

## Demo offline

```powershell
.\bin\pmiyc.exe candidates -input fixtures/linked-accounts-demo.json
.\bin\pmiyc.exe next -input fixtures/linked-accounts-demo.json -out data/demo-link-review-baru.json
.\bin\pmiyc.exe analyze -input fixtures/linked-accounts-demo.json -out data/demo-link-score-baru.json
```

Fixture tersebut dibuat secara sintetis untuk memperlihatkan tiga kandidat dan bukti tautan. Tidak ada URL yang diakses ketika fixture ditulis atau ketika perintah review/analisis di atas dijalankan. URL akun di dalamnya tidak menyatakan akun tersebut benar-benar ada. Semua kandidat tetap memerlukan review, sehingga PES tidak diberikan.

## Validasi

Test mencakup query email-only melalui SearXNG test loopback; mailbox yang mirip dan suffix penyerang; varian query dan fallback yang mempertahankan email; resume tanpa mutasi snapshot asal; input tidak menjadi evidence/PES; parsing route profil; opt-in termasuk `rel="me"`; tautan perusahaan/tersembunyi/post/login; redirect berganti pemilik; chain/cycle/budget/cancel; provenance pada kartu review; serta hambatan akses dan kontrol halaman publik.

Pengujian memakai fixture, mock HTTP dan test loopback. Belum ada ukuran keberhasilan penemuan akun sekunder, precision identitas, atau keandalan provider di jaringan nyata. Uji live memerlukan scope akun/domain, dasar izin, teknik yang diizinkan, dan batas request terlebih dahulu.

Pada validasi 29 November 2026, seluruh test Go dan vet lulus, termasuk 23 fungsi test baru. Race checks collector/search/domain/identity lulus; 19 test fitur baru dijalankan langsung di Windows dan enam test reporter Python lulus. Replay corpus ekstraksi lama tetap menghasilkan TP 16/FP 0/FN 0 pada 24 kasus; corpus koreksi lama tetap TP 2/FP 0/FN 0 pada enam kasus. Angka tersebut berasal dari regression set development dan tidak mengukur akurasi identitas nyata.

[Ringkasan validasi dan hash artefak](../benchmarks/results/2026-11-29-public-discovery.json) menyimpan hasil pemeriksaan, daftar test baru, hash kode dengan line ending LF, serta referensi log lokal. Demo offline menghasilkan tiga kandidat `PENDING`, dua kartu dengan bukti tautan sumber, dan PES `null` sebelum identitas direview.

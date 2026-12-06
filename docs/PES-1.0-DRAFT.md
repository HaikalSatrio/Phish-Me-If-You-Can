# PES 1.0 (draft): Personal Exposure Score bergaya CVSS

Status: **draft, belum diimplementasikan, konstanta belum dikalibrasi.** Dokumen ini adalah panduan penilaian. Skor `experimental_v2` (0–100) yang berjalan sekarang tidak berubah dan tetap dipakai sampai PES 1.0 diimplementasikan.

## 1. Tujuan

PES mengukur **seberapa banyak bahan publik yang tersedia untuk menyusun serangan social engineering yang dipersonalisasi terhadap satu orang**. Seperti CVSS untuk kerentanan, PES 1.0 harus:

1. **Konsisten antar penilai.** Dua orang yang menilai profil yang sama mendapat vector dan skor yang sama.
2. **Bisa diaudit.** Skor selalu ditulis bersama vector string, dan setiap nilai metrik menunjuk ke evidence pendukung.
3. **Bisa dibandingkan.** Konstanta dikunci per versi spesifikasi, bukan per konfigurasi.
4. **Mudah dibaca.** Skor 0.0–10.0 dengan kategori keparahan yang sama dengan CVSS.

PES bukan peluang seseorang tertipu. PES mengukur ketersediaan bahan, bukan perilaku korban.

## 2. Kelompok metrik

| Kelompok | Siapa yang mengisi | Fungsi |
|---|---|---|
| **Base** | Mesin dari evidence, dapat dikoreksi reviewer | Paparan orang itu sendiri. Tidak berubah antar organisasi. |
| **Threat** | Mesin dari tanggal evidence | Apakah bahannya masih segar. |
| **Environmental** | Organisasi pengguna | Seberapa berharga orang itu sebagai target di lingkungan tertentu. |

Skor Base adalah skor utama yang dibandingkan antar orang. Threat dan Environmental hanya menyesuaikan, seperti di CVSS.

## 3. Metrik Base

Hanya evidence dari identitas **ACCEPTED** (dikonfirmasi reviewer) yang dipakai, mengikuti aturan eligibility PES yang ada (fakta OBSERVED dan clue `derived_clues` dengan scope `profile` atau `near-name`).

### 3.1 Contact Channel (CC): bisakah pesan sampai ke orang ini?

| Nilai | Kode | Pilih bila | Konstanta |
|---|---|---|---|
| None | N | Tidak ada jalur kontak publik dari identitas terkonfirmasi. Penyerang harus mencari jalur di tempat lain. | 0.20 |
| Platform | P | Hanya bisa dihubungi lewat fitur pesan atau komentar akun sosial terkonfirmasi (DM Instagram, LinkedIn, X, Facebook, Telegram, dan sejenisnya). | 0.62 |
| Direct | D | Email atau nomor telepon pribadi tersedia untuk publik. Email generik organisasi (`info@`, `humas@`) tidak dihitung. | 0.85 |

### 3.2 Identity Linkage (IL): bisakah sumber-sumbernya digabungkan?

| Nilai | Kode | Pilih bila | Konstanta |
|---|---|---|---|
| Single | S | Semua identitas terkonfirmasi berasal dari satu situs. | 0.77 |
| Multiple | M | Identitas terkonfirmasi berasal dari dua situs atau lebih (dihitung per domain terdaftar, misalnya `instagram.com` dan `linkedin.com`). | 1.00 |

### 3.3 Pretext Context (PC): seberapa kaya bahan untuk cerita palsu?

Hitung kategori konteks yang ada:

1. **Afiliasi:** tempat kerja atau pendidikan
2. **Peran:** jabatan atau posisi
3. **Minat:** hobi atau komunitas
4. **Aktivitas:** acara, lomba, atau kegiatan yang diikuti
5. **Relasi:** orang lain yang disebut punya hubungan dengan subjek

| Nilai | Kode | Pilih bila | Konstanta |
|---|---|---|---|
| None | N | 0 kategori | 0.00 |
| Low | L | 1 kategori | 0.22 |
| High | H | 2 kategori atau lebih | 0.56 |

### 3.4 Authority Leverage (AL): bisakah penyerang menyamar sebagai pihak yang dipercaya?

| Nilai | Kode | Pilih bila | Konstanta |
|---|---|---|---|
| None | N | Tidak ada institusi atau orang yang bisa ditiru. | 0.00 |
| Organization | O | Institusi tempat subjek bekerja atau belajar diketahui, sehingga penyerang bisa menyamar sebagai institusi itu. | 0.22 |
| Named | R | Nama orang dengan relasi tertentu diketahui (atasan, rekan kerja, dosen, rekan satu tim), sehingga penyerang bisa menyamar sebagai orang itu. | 0.56 |

### 3.5 Scenario Readiness (SR): seberapa siap skenario serangan tertentu?

Skenario dan prasyaratnya mengikuti katalog skenario di spesifikasi (lihat §9). Support adalah fraksi prasyarat yang terpenuhi.

| Nilai | Kode | Pilih bila | Konstanta |
|---|---|---|---|
| None | N | Tidak ada skenario dengan support ≥ 50%. | 0.00 |
| Partial | P | Ada skenario dengan support ≥ 50%, tetapi tidak ada yang 100%. | 0.22 |
| Complete | C | Ada skenario dengan semua prasyarat terpenuhi. | 0.56 |

## 4. Metrik Threat dan Environmental (opsional)

| Metrik | Nilai | Pilih bila | Konstanta |
|---|---|---|---|
| **Freshness (F)** | Not defined (X) | Tidak ada evidence bertanggal. | 1.00 |
| | Current (C) | Ada evidence bertanggal dalam 12 bulan sebelum tanggal penilaian. | 1.00 |
| | Stale (S) | Semua evidence bertanggal lebih tua dari 12 bulan. | 0.90 |
| **Target Value (TV)** | Not defined (X) | Organisasi tidak menilai. | 1.00 |
| | Low (L) | Tidak punya akses istimewa. | 0.75 |
| | Medium (M) | Akses ke data atau sistem internal biasa. | 1.00 |
| | High (H) | Akses istimewa: keuangan, admin IT, eksekutif, atau data sensitif. | 1.25 |

## 5. Rumus

Strukturnya mengikuti CVSS v3.1: satu subskor untuk **bahan cerita** (seperti Impact) dan satu untuk **jangkauan** (seperti Exploitability).

```
Pretext Sub Score  PSS     = 1 − (1 − PC) × (1 − AL) × (1 − SR)
Pretext            Pretext = 6.42 × PSS
Reach              Reach   = 4.60 × CC × IL

Base Score:
  bila PSS = 0  → 0.0
  selain itu    → Roundup( min( Pretext + Reach, 10 ) )

Skor dengan Threat dan Environmental:
  bila PSS = 0  → 0.0
  selain itu    → Roundup( min( Pretext × TV + Reach, 10 ) × F )
```

- **Roundup** sama dengan CVSS v3.1: bilangan terkecil dengan satu desimal yang ≥ nilai input (4.02 → 4.1, 4.00 → 4.0).
- **Tanpa bahan cerita, skor 0.** Email yang terbuka tanpa konteks apa pun memungkinkan phishing massal, tetapi tidak menambah paparan *personal*. Pilihan ini dicatat di §11 sebagai keputusan terbuka.
- **Batas skor.** Base terendah yang bukan nol adalah 2.2 (`CC:N/IL:S/PC:L/AL:N/SR:N`). Tertinggi 9.8 (`CC:D/IL:M/PC:H/AL:R/SR:C`). Skor 10.0 hanya bisa dicapai lewat Target Value High.

## 6. Kategori keparahan

| Kategori | Skor | Arti praktis |
|---|---|---|
| None | 0.0 | Tidak ada bahan personal yang terkonfirmasi. |
| Low | 0.1–3.9 | Bahan tipis; serangan personal butuh banyak riset tambahan. |
| Medium | 4.0–6.9 | Cukup bahan untuk pesan yang terasa personal. |
| High | 7.0–8.9 | Bahan kaya dan jalur kontak tersedia; pesan tertarget mudah disusun. |
| Critical | 9.0–10.0 | Skenario lengkap, bisa menyamar sebagai orang yang dikenal, dan kontak langsung. |

## 7. Vector string

```
PES:1.0/CC:<N|P|D>/IL:<S|M>/PC:<N|L|H>/AL:<N|O|R>/SR:<N|P|C>[/F:<X|C|S>][/TV:<X|L|M|H>]
```

Kelima metrik Base wajib ada dan urutannya tetap. Metrik opsional boleh dihilangkan, dan nilai yang hilang sama dengan X. Skor selalu dilaporkan bersama vectornya, misalnya `6.9 Medium (PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:P)`.

## 8. Contoh perhitungan

### 8.1 Satu akun Instagram dengan bio kaya

Fakta: satu akun Instagram terkonfirmasi; bio menyebut kampus (Binus), hobi (CTF), dan dua lomba; tidak ada email atau telepon.

| Metrik | Nilai | Alasan |
|---|---|---|
| CC | P (0.62) | Hanya bisa dihubungi lewat DM Instagram |
| IL | S (0.77) | Satu situs |
| PC | H (0.56) | Afiliasi, minat, dan aktivitas: 3 kategori |
| AL | O (0.22) | Kampus diketahui, tidak ada nama relasi |
| SR | P (0.22) | Skenario kampus dan event 67%, kurang email |

```
PSS     = 1 − (0.44 × 0.78 × 0.78) = 0.7323
Pretext = 6.42 × 0.7323            = 4.701
Reach   = 4.60 × 0.62 × 0.77       = 2.196
Base    = Roundup(6.897)           = 6.9  → Medium
Vector  = PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:P
```

### 8.2 Mahasiswa dengan LinkedIn, halaman klub, dan postingan lomba

Fakta: LinkedIn, halaman profil klub kampus, dan postingan lomba yang menyebut nama rekan satu timnya; tidak ada email.

| Metrik | Nilai | Alasan |
|---|---|---|
| CC | P (0.62) | Pesan LinkedIn |
| IL | M (1.00) | Beberapa situs berbeda |
| PC | H (0.56) | Afiliasi, peran, minat, aktivitas |
| AL | R (0.56) | Nama rekan satu tim disebut |
| SR | P (0.22) | Skenario kampus dan event 67% |

```
PSS     = 1 − (0.44 × 0.44 × 0.78) = 0.8490
Pretext = 6.42 × 0.8490            = 5.451
Reach   = 4.60 × 0.62 × 1.00       = 2.852
Base    = Roundup(8.303)           = 8.4  → High
```

Bila organisasinya menilai orang ini sebagai target bernilai tinggi (`TV:H`, `F:C`): `min(5.451 × 1.25 + 2.852, 10) × 1.00 = 9.666 → 9.7 Critical`.

### 8.3 Tabel acuan cepat

| Vector | Base | Kategori |
|---|---|---|
| `CC:N/IL:S/PC:L/AL:N/SR:N` | 2.2 | Low |
| `CC:P/IL:M/PC:L/AL:O/SR:N` | 5.4 | Medium |
| `CC:P/IL:S/PC:H/AL:O/SR:P` | 6.9 | Medium |
| `CC:P/IL:M/PC:H/AL:R/SR:P` | 8.4 | High |
| `CC:D/IL:M/PC:H/AL:O/SR:P` | 8.7 | High |
| `CC:D/IL:M/PC:H/AL:R/SR:C` | 9.8 | Critical |
| `CC:D/IL:S/PC:N/AL:N/SR:N` | 0.0 | None |

## 9. Pengisian otomatis oleh mesin

Mesin mengisi setiap metrik dari evidence identitas ACCEPTED dan menyimpan ID evidence pendukungnya:

| Metrik | Aturan otomatis |
|---|---|
| CC | D bila ada `email` atau `phone` yang eligible (bukan mailbox generik). P bila ada identitas terkonfirmasi pada platform dengan fitur pesan. Selain itu N. |
| IL | M bila identitas terkonfirmasi berasal dari ≥ 2 domain terdaftar. Selain itu S. |
| PC | Petakan kategori evidence: `workplace`/`education` → Afiliasi, `role` → Peran, `hobby` → Minat, `public_event` → Aktivitas, `professional_relationship` → Relasi. |
| AL | R bila ada `professional_relationship` atau nama orang dengan relasi tersebut. O bila ada `workplace` atau `education`. Selain itu N. |
| SR | Dari support skenario maksimum, memakai katalog skenario policy (`work_related_request`, `community_event`, `campus_request`). |
| F | Dari tanggal postingan dan tahun acara pada evidence. |
| TV | Tidak diisi mesin. |

**Koreksi reviewer.** Reviewer boleh mengubah nilai metrik mana pun dengan alasan tertulis, seperti analis CVSS. Laporan menampilkan nilai otomatis, nilai akhir, dan alasannya.

**Hubungan dengan fitur lain:**
- **Shapley** tetap menjelaskan kontribusi tiap fakta, ditambah keterangan metrik mana yang ditentukan oleh fakta itu.
- **Remediasi** dinyatakan dalam perubahan metrik, misalnya "sembunyikan fakta event → PC tetap H (afiliasi dan minat masih ada), SR turun dari P ke N → 6.9 Medium menjadi 6.5 Medium" pada contoh §8.1.
- **Gate coverage** tetap berlaku. Bila coverage di bawah minimum, skor tidak dilaporkan.

## 10. Kalibrasi konstanta

Konstanta di atas meniru skala CVSS v3.1 (0.22/0.56 untuk tingkat Low/High, 0.85 untuk jalur langsung) dan **belum diuji**. Konstanta CVSS sendiri dipilih panel ahli agar rumus cocok dengan penilaian mereka. PES 1.0 perlu proses yang sama sebelum versi final. Sebelum kalibrasi selesai, laporan harus menulis versi sebagai `PES:1.0-draft`.

### 10.1 Penilai

- **Minimal 3 orang, idealnya 3–5**, yang memahami social engineering: dosen keamanan siber, praktisi SOC atau red team, atau pemain CTF berpengalaman.
- **Perancang PES boleh menjadi salah satu penilai**, tetapi bukan satu-satunya, dan harus menilai sebelum melihat skor mesin. Perancang cenderung menilai dengan logika PES sendiri, sehingga kecocokan bisa tampak tinggi padahal belum tentu benar. Peran utama perancang adalah penyelenggara.
- **Model AI tidak dipakai sebagai penilai.** Kalibrasi mencari penilaian manusia sebagai acuan.
- **Penilai bekerja sendiri-sendiri** dan tidak berdiskusi selama penilaian.

### 10.2 Set acuan dan kartu profil

- **15–20 profil** yang mencakup rentang dari None sampai Critical.
- **Sumber profil:** profil sintetis yang meniru pola profil nyata, profil milik peneliti sendiri, atau profil dengan izin tertulis. Penilai melihat data pribadi, jadi profil nyata tanpa izin tidak boleh dipakai. Untuk penelitian akademik, tanyakan ke pembimbing apakah diperlukan persetujuan komisi etik.
- **Kartu profil** satu halaman per profil, **tanpa skor dan tanpa nilai metrik**, berisi:
  - akun dan halaman yang terkonfirmasi (misalnya "Instagram, LinkedIn, halaman klub kampus");
  - fakta yang terbuka (misalnya "kampus: Universitas Contoh · hobi: CTF · ikut lomba X 2025 · rekan satu tim: …");
  - jalur kontak (misalnya "DM Instagram, tidak ada email publik").
- **2 profil latihan** di luar set acuan untuk menyamakan pemahaman sebelum penilaian dimulai.

### 10.3 Putaran A: penilaian menyeluruh

Ini acuan utama kalibrasi. Untuk setiap profil, penilai menjawab satu pertanyaan:

> "Dengan bahan ini saja, seberapa mudah menyusun pesan phishing personal yang meyakinkan untuk orang ini?"
> None / Low / Medium / High / Critical

Setiap kategori memakai patokan tertulis dari tabel §6, sehingga semua penilai memakai ukuran yang sama. Putaran A dilakukan sebelum Putaran B, supaya penilaian menyeluruh tidak dipengaruhi metrik.

### 10.4 Putaran B: penilaian per metrik

Penilai mengisi CC, IL, PC, AL, dan SR untuk setiap profil memakai panduan §3. Putaran ini memeriksa dua hal:

- **Kejelasan definisi.** Bila penilai sering berbeda pada satu metrik, definisi metrik itu diperbaiki.
- **Ketepatan pengisian otomatis.** Isian mesin (§9) dibandingkan dengan isian mayoritas penilai.

### 10.5 Aturan pelaksanaan

1. Urutan profil diacak untuk setiap penilai.
2. Satu formulir per penilai (spreadsheet atau Google Form), dengan identitas penilai yang disamarkan dalam laporan.
3. Catat waktu penilaian per profil; waktu yang sangat singkat menandakan penilaian asal.
4. Skor mesin baru dibuka setelah semua penilai selesai.

### 10.6 Pengolahan hasil

1. **Kesepakatan antar penilai** dihitung dengan Krippendorff's alpha untuk data ordinal, terpisah untuk Putaran A dan untuk setiap metrik di Putaran B. Alpha ≥ 0.667 masih dapat diterima, ≥ 0.8 baik. Di bawah 0.667, definisi diperbaiki dan penilaian diulang sebelum konstanta disentuh.
2. **Jawaban acuan** setiap profil adalah kategori mayoritas Putaran A. Bila tidak ada mayoritas, pakai median kategori.
3. **Konstanta disesuaikan** sampai kategori dari rumus cocok dengan jawaban acuan sebanyak mungkin. Batasan: urutan nilai di setiap metrik dipertahankan (misalnya konstanta Direct > Platform > None), dan nilai metrik yang lebih tinggi tidak boleh menurunkan skor.
4. **Laporan kalibrasi** mencantumkan jumlah profil, jumlah penilai, alpha Putaran A dan per metrik, persentase kecocokan kategori sebelum dan sesudah penyesuaian, serta konstanta akhir.
5. **Bekukan** konstanta sebagai PES 1.0. Set acuan dan formulir yang telah dianonimkan disimpan bersama laporan kalibrasi untuk reproduksi.

### 10.7 Bahan yang disiapkan pengembang

Kartu profil sintetis berdasarkan pola case yang ada, formulir penilaian, dan skrip untuk menghitung alpha serta menyesuaikan konstanta.

## 11. Keputusan terbuka

1. **Email saja tanpa konteks:** tetap 0.0, atau diberi skor Low?
2. **Halaman tentang subjek vs akun milik subjek:** apakah halaman pihak ketiga (postingan penyelenggara, PDF hasil lomba) dihitung untuk IL, atau hanya akun milik subjek?
3. **DM sebagai kontak:** apakah semua platform sosial dihitung sebagai CC:P, termasuk yang membatasi pesan dari orang tak dikenal?
4. **Ambang SR:** apakah Partial dimulai dari 50%?
5. **Skala tampilan:** hanya 0.0–10.0, atau juga menampilkan skor `experimental_v2` (0–100) selama masa transisi?
6. **Katalog skenario:** apakah tiga skenario sekarang cukup, atau perlu skenario lain (misalnya permintaan dari atasan, penawaran kerja, atau dukungan IT)?

## 12. Hubungan dengan versi sebelumnya

`experimental_v1` dan `experimental_v2` tetap ada untuk reproduksi hasil lama. Skor 0–100 dari kedua policy itu tidak bisa dikonversi ke skor PES 1.0, dan keduanya tidak boleh dibandingkan sebagai perubahan paparan.

## 13. Rencana implementasi dan perkiraan waktu

Perkiraan per Desember 2026. Satuan "sesi" adalah satu sesi kerja pengembangan, sekitar beberapa jam. Bagian kode membutuhkan sekitar 3–4 sesi. Kalibrasi membutuhkan sekitar 2–4 minggu kalender, karena bergantung pada ketersediaan penilai.

### 13.1 Pengerjaan kode

| Tahap | Isi | Perkiraan |
|---|---|---|
| 0. Keputusan terbuka | Menjawab keputusan di §11 | ±1 jam diskusi |
| 1. Mesin skor | Pengisian vector otomatis dari evidence, rumus, Roundup, kategori keparahan, parse dan format vector string, test dengan contoh §8 | 1 sesi |
| 2. Koreksi reviewer dan UI | Penyimpanan koreksi metrik beserta alasan; tampilan skor, kategori, vector, dan tabel metrik dengan evidence pendukung | 1 sesi |
| 3. Integrasi | Shapley per metrik, remediasi dalam bentuk perubahan metrik, dokumentasi | ½–1 sesi |
| 4. Freshness | Membaca tanggal postingan dan tahun acara. Paling tidak pasti karena banyak evidence tidak bertanggal. | ½ sesi |

Setelah tahap 3, PES 1.0 dapat dipakai dengan label `PES:1.0-draft`.

### 13.2 Kalibrasi

| Tahap | Pelaksana | Perkiraan |
|---|---|---|
| Menyiapkan 15–20 profil acuan (profil sendiri, dengan izin tertulis, atau sintetis) | Peneliti | 2–5 hari |
| Penilaian independen oleh minimal 3 penilai, Putaran A dan B (§10) | Penilai | ±2–3 jam per penilai untuk kedua putaran; menunggu jadwal dapat memakan 1–2 minggu |
| Menghitung kesepakatan antar penilai, menyesuaikan konstanta, membekukan versi 1.0 | Pengembang | 1 sesi |

### 13.3 Risiko jadwal

- **Kesepakatan antar penilai rendah:** definisi metrik perlu diperjelas lalu penilaian diulang, menambah sekitar 1–2 minggu.
- **Keputusan terbuka belum dijawab:** tahap 1 dapat dimulai dengan pilihan bawaan draft ini, tetapi perubahan keputusan setelahnya menuntut penyesuaian aturan otomatis dan test.

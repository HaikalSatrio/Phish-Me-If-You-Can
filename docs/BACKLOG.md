# Backlog perbaikan

> Catatan kerja, 4 Desember 2026. Daftar ini menggabungkan masukan pemilik proyek dan temuan audit alur tool. Prioritas: **P0** merusak kebenaran hasil atau kepercayaan; **P1** dibutuhkan sebelum Black Hat Arsenal USA 2027; **P2** peningkatan. Sumber: **M** = masukan pemilik, **A** = temuan audit.

## P0 — Kebenaran fakta

> Status 4 Desember 2026: P0-1, P0-2, P0-3, P0-5, dan bagian aturan dari P0-4 (acara lama) sudah dikerjakan; lihat "Sudah selesai". Kurasi dengan LLM tetap di P1-7.

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P0-1 | `ownProfile` (`internal/clues/clues.go`) menganggap setiap kandidat yang dikonfirmasi sebagai profil subjek, termasuk post grup, foto, dan dokumen. Seluruh teks halaman dibaca sebagai tulisan subjek. | Pada kasus nyata, 34 dari 39 fakta turunan berasal dari post atau dokumen: 2 nomor telepon milik orang lain, 31 hobi yang bisa jadi hanya topik grup, 1 sekolah dari dokumen berisi banyak nama. Headline "they know how to reach you directly" dan langkah "Remove your phone numbers" salah; skor terlalu tinggi. | Hanya URL profil yang mendapat scope `profile`. Dari post, foto, dan dokumen, fakta pribadi hanya diambil dari teks di sekitar nama subjek (`near-name`). Pakai pembeda profil/post yang sama dengan laporan (`sourceKind`). | M, A |
| P0-2 | Tidak ada penolakan per fakta. Review klaim hanya mencakup pekerjaan dan pendidikan; fakta turunan (nomor, hobi, sekolah) hanya bisa ditolak dengan menolak seluruh halaman. | Satu nomor yang salah ikut skor dan remediasi. | Tombol **Yes / Not mine** per fakta, tersimpan sebagai review dengan audit, seperti review klaim. | M |
| P0-3 | Kontak (nomor, email) langsung masuk skor tanpa konfirmasi subjek. | Nomor orang lain dianggap saluran untuk menghubungi subjek. | Jembatan "apakah ini milik saya?": kontak berstatus *needs confirmation* sampai subjek menjawab Yes. Tampilkan tanda pendukung: ada di bio/wa.me profil sendiri, tepat setelah nama subjek, atau di post yang ditulis akun lain. **Jangan** membangun reverse lookup pemilik nomor (orang ketiga tanpa izin, UU PDP, ToS, bertentangan dengan positioning). | M |
| P0-4 | Semua fakta dianggap sama kuat tanpa melihat umur dan jenis hubungan. Lomba 2015 dihitung sama dengan acara 2026. | Tema dan remediasi menyuruh menghapus hal yang tidak lagi bisa dipakai penipu, dan bisa melewatkan yang masih relevan. | **Kurasi fakta**: setiap fakta diberi status *Fresh*, *Still usable*, *Stale*, *Not about you*, atau *Too generic*, beserta alasan dan pengirim yang masuk akal. Tabel daya tahan per jenis hubungan (acara pendek; sekolah panjang karena teman, guru, reuni, alumni; kantor sekarang vs lama). Hanya *Fresh* dan *Still usable* yang membuka tema dan masuk remediasi; fakta basi tetap tercatat karena masih bisa jadi jawaban pertanyaan keamanan dan penghubung akun. | M |
| P0-5 | Test regresi untuk kasus di atas belum ada. | Bug bisa kembali. | Fixture teranonim: nomor dari post grup bukan nomor subjek; acara lama berstatus basi; sekolah lama tetap *Still usable*. | A |

## P1 — Model ancaman dan remediasi

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P1-1 | Hanya 3 tema (kampus, komunitas, kantor). | Modus yang umum belum tercakup. | Tambah tema: marketplace (pembeli/penjual palsu, bukti transfer palsu), kurir/paket, lowongan kerja/rekruter, keamanan akun/OTP, keluarga darurat, IT helpdesk, reuni/alumni sekolah. | A, M |
| P1-2 | Prasyarat tema hanya "DAN"; ketiga tema wajib email. | Orang yang dihubungi lewat WhatsApp/DM dianggap sulit dijangkau. | Prasyarat "ATAU": saluran = email, telepon, WhatsApp, atau DM. | A |
| P1-3 | Remediasi hanya kontrafaktual; tidak ada pengecekan setelah fakta benar-benar dihapus. | Klaim "proves the reduction" belum terbukti di dunia nyata. | Tombol **Re-check**: kumpulkan ulang halaman di langkah remediasi, bandingkan, tunjukkan tema tertutup sungguhan. | A |
| P1-4 | Langkah remediasi generik ("Hide or remove") dan bisa menyuruh menghapus sesuatu di post orang lain. | Saran tidak bisa dijalankan. | Panduan per platform dan per kepemilikan: hapus/privat untuk konten sendiri; minta penghapusan, laporkan, atau keluar grup untuk konten orang lain. | A |
| P1-5 | Biaya remediasi adalah asumsi policy. | Urutan prioritas bisa tidak sesuai upaya nyata. | Biaya berdasarkan kepemilikan dan platform (konten sendiri murah, konten orang lain mahal); catat sebagai asumsi sampai ada data. | A |
| P1-6 | Belum ada tampilan *pretext anatomy*. | Laporan belum menjelaskan struktur pesan secara defensif. | Per tema: identitas yang diaku, alasan menghubungi, tekanan waktu, permintaan, fakta pendukung beserta sumber, tanda bahaya. Tanpa teks siap kirim. | A |

## P1 — LLM

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P1-7 | LLM hanya dipakai untuk usulan klaim pekerjaan/pendidikan dan cerita laporan. | Nilai LLM terhadap template belum terlihat. | LLM untuk kurasi fakta (P0-4): bedakan peran (panitia/peserta, alumni/siswa), hubungan berjalan atau selesai, fakta tentang subjek atau orang lain, terlalu umum, dan penyatuan penulisan. Hanya usulan dengan kutipan dan alasan; divalidasi; bisa diubah reviewer; aturan tetap jalan tanpa Ollama. | M |
| P1-8 | Laporan dengan LLM butuh 36–50 detik tanpa indikator dan cerita dibuat ulang setiap kali dibuka. | "Open report" terlihat seperti tab kosong atau tidak jalan. | Cache cerita per snapshot dan model; indikator "writing stories…"; tombol regenerate. | M, A |
| P1-9 | LLM menebak kata ganti ("him/He"). | Bisa salah gender. | Prompt: pakai nama atau "they". | A |
| P1-10 | Cerita AI hanya ada di laporan HTML. | UI lokal tidak menunjukkan hasil LLM. | Tampilkan cerita di kartu pesan penipuan UI, dengan status LLM (jalan, gagal, mati). | A |
| P1-27 | Detail dari postingan Instagram (`caption_facts`) sudah tersimpan, tetapi tempat, orang dekat, organisasi, dan rencana belum punya kategori skor dan belum dipilih narator untuk cerita skenario. | Cerita belum memakai "kemarin kamu di …" atau "teman kamu @…", padahal itu yang membuat pesan terasa dari orang dalam. | Beri narator `caption_facts` yang berguna beserta kutipan dan postingannya; tambahkan kategori tempat dan orang dekat ke policy dengan bobot yang diuji. | M |
| P1-28 | Aturan `common_knowledge` menahan semua detail non-kontak yang dimuat ensiklopedia atau 3 situs berita, termasuk keluarga, pasangan, dan sponsor. | Relasi yang bisa ditiru (mengaku keluarga, manajer, sponsor) ikut hilang dari skor. | Jangan tahan jenis relasi; tahan hanya fakta yang tidak bisa ditiru (genre, judul karya, kota lahir). | M |
| P1-29 | Pembaca caption memakai model yang sama dengan narator (`-model`); qwen3:8b sudah terukur untuk narator (lihat NARRATOR-QUALITY), tetapi belum untuk pemilahan caption. | Kualitas pemilahan belum terukur. | Ukur qwen2.5:7b dan qwen3:8b pada akun uji yang sama: ketepatan kutipan, detail berguna, waktu per 8 caption. | M |

## P1 — Pengumpulan data

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P1-11 | Cakupan pencarian sering rendah (snapshot terbaru 45%, batas 75%). | Skor tidak muncul. | Diagnosa per sumber di UI (sumber mana gagal dan kenapa), retry terarah, saran tindakan. | M, A |
| P1-12 | Bergantung pada scraping SearXNG, DuckDuckGo, dan Bing; LinkedIn dan Instagram sering memblokir. | Hasil tidak stabil untuk demo live. | Demo dari fixture offline; catat sumber yang terblokir sebagai keterbatasan. | A |
| P1-13 | Beban review berat: 20+ halaman, kebanyakan post grup. | Review lambat dan rawan asal konfirmasi. | Kelompokkan per situs/grup, aksi massal, dan bedakan jelas "ini akun saya" vs "halaman yang menyebut saya". | A |

## P1 — Kesiapan Arsenal

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P1-14 | Belum ada file LICENSE. | Secara formal belum open source; syarat Arsenal. | Apache-2.0 atau MIT. | A |
| P1-15 | README dan sebagian besar dokumen berbahasa Indonesia. | Arsenal butuh minimal 3 halaman dokumentasi Inggris (fitur, lisensi, instalasi, pemakaian). | README Inggris dan dokumen Quickstart, How it works, Scoring, Ethics & limits. | A |
| P1-16 | Instalasi butuh Go, Docker (SearXNG), dan Ollama; belum ada binary rilis. | Sulit dicoba reviewer. | Binary rilis Windows/macOS/Linux; docker compose opsional. | A |
| P1-17 | Belum ada demo offline satu perintah. | Demo bergantung pada internet. | `pmiyc demo` dengan persona sintetis, termasuk alur remediasi dan re-check. | A |
| P1-18 | Evaluasi hanya sintetis; PES belum tervalidasi. | Klaim belum didukung data nyata. | Pilot 15–30 relawan berizin (misalnya kampus, dengan komite etik): ketepatan fakta, ketepatan identitas, kesepakatan tema dan kurasi LLM dengan penilai manusia, kesetiaan cerita, waktu sampai laporan, perubahan setelah remediasi. | A |
| P1-19 | Otorisasi hanya pernyataan operator. | Klaim "consent-based" lemah. | Mode bukti diri: subjek membuktikan menguasai satu akun (misalnya kode di bio). Dokumen etika dan aturan pemakaian. | A |

## P1 — Tokoh publik (artis, influencer, eksekutif)

Untuk orang dengan jejak digital sangat besar, masalahnya bergeser dari *mengumpulkan* data ke *memilih* data yang memberi penipu keunggulan. Fakta yang diketahui jutaan orang tidak membuat pesan terasa dari "orang dalam" dan tidak bisa dihapus; yang berisiko adalah detail langka, spesifik, segar, dan tidak sengaja terbuka.

**Status:** tahap pertama selesai (lihat "Sudah selesai"). Halaman ensiklopedia dan berita dikenali dan tidak pernah dianggap profil subjek (P1-22 sebagian). Detail yang dimuat ensiklopedia atau minimal 3 situs berita yang menyebut subjek ditahan sebagai `common_knowledge` dan tidak dihitung (P1-21 sebagian: kelangkaan sudah, kespesifikan dan kesegaran belum). Subjek yang mengonfirmasi halaman ensiklopedia atau berita tentang dirinya mendapat catatan "In the public eye": jangan sembunyikan yang sudah publik, umumkan kanal resmi, dan waspadai peniru (P1-24 sebagian). Yang belum: pengumpulan berbasis ancaman (P1-20), akun fan/parodi/peniru (P1-22), lingkaran dan audiens sebagai sasaran (P1-23), consent ketat (P1-25), dan triase LLM (P1-26). Pada kasus nyata Windah Basudara, 20 slot kandidat habis untuk Wikipedia, wiki fandom, IMDb, YouTube, dan berita, sehingga hanya "Video games" yang terdeteksi sebagai pengetahuan umum; P1-20 adalah langkah berikutnya yang paling berpengaruh.

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P1-20 | Pengumpulan mengambil "semua tentang orang ini" dengan batas 20 kandidat dan 40 request (`collector-default-v3.json`). | Untuk tokoh publik, slot habis oleh Wikipedia, berita, dan fan page; detail yang berisiko tidak pernah tercapai. | **Pengumpulan berbasis ancaman**: query diarahkan ke prasyarat tiap tema (siapa pengelola kontaknya, jadwal, rekan bisnis, keluarga), bukan nama saja. Berhenti saat prasyarat tema sudah ditemukan dengan cukup bukti. Buang duplikat berita sindikasi. | M |
| P1-21 | Fakta dinilai dari ada/tidaknya, bukan dari keunggulan yang diberikan ke penyerang. | PES jenuh mendekati 100 untuk tokoh publik dan tidak membedakan apa pun. | **Skor keunggulan informasi** = kelangkaan × kespesifikan × kesegaran. Fakta yang muncul di ratusan sumber atau di ringkasan Wikipedia bernilai rendah sebagai umpan; fakta yang hanya ada di satu halaman obscure bernilai tinggi. Metrik utama: jumlah jalur pretext dengan detail "orang dalam", bukan PES mentah. | M |
| P1-22 | Semua sumber diperlakukan sama. | Fan page, parodi, dan akun peniru tercampur dengan akun resmi; identitas makin kacau. | **Klasifikasi sumber**: resmi (verified, ditautkan dari situs resmi) sebagai jangkar; pers; fan/parodi; peniru; bocoran oleh pihak lain. Akun peniru dicatat sebagai risiko tersendiri, bukan sebagai subjek. | M |
| P1-23 | Model hanya membayangkan subjek sebagai penerima pesan. | Untuk tokoh publik, sasaran nyata sering lingkarannya atau audiensnya. | **Sasaran diperluas**: (1) lingkaran — manajer, asisten, keluarga, rekan bisnis (tawaran endorse/booking palsu, perubahan rekening); (2) peniruan — penipu mengaku sebagai tokoh untuk menipu fans atau karyawan (giveaway palsu, CEO fraud/BEC, kloning suara dari video publik). | M |
| P1-24 | Remediasi hanya "sembunyikan/hapus". | Data resmi tokoh publik tidak bisa dan tidak perlu dihapus. | **Pisahkan paparan resmi vs tidak disengaja.** Yang tidak disengaja (nomor pribadi di post lama, akun keluarga, lokasi rumah dari foto, rutinitas) dihapus. Yang resmi diperkuat: halaman verifikasi resmi ("kami tidak pernah meminta…"), kebijakan callback untuk perubahan pembayaran, pemantauan akun peniru. | M |
| P1-25 | Fitur ini paling menarik bagi stalker dan penipu itu sendiri. | Risiko penyalahgunaan dan penolakan reviewer. | **Mode tokoh publik dengan consent ketat**: hanya untuk subjek dengan bukti diri atau tim keamanannya dengan surat kuasa. Kategori sensitif (alamat rumah, rutinitas, keluarga, anak) hanya ditampilkan ke subjek terverifikasi dan tidak pernah dirangkum untuk operator yang tidak terverifikasi. | A |
| P1-26 | LLM belum dipakai untuk triase skala besar. | Ribuan halaman tidak mungkin direview manual. | LLM memilah halaman (resmi, pers, fan, peniru, bocoran), menandai fakta yang sudah menjadi pengetahuan umum, dan merangkum klaster berita. Hitungan kelangkaan tetap deterministik; LLM hanya memberi usulan berkutipan, seperti P1-7. | M |

## P2 — UX dan teknis

| ID | Masalah | Dampak | Usulan perbaikan | Sumber |
|---|---|---|---|---|
| P2-1 | Tombol "Search deeper" sulit ditemukan: di dalam kandidat yang dibuka, sekitar 1.355 px dari atas, hanya untuk kandidat "Belongs to subject", tidak ada di demo. | Terasa hilang. | Jalan pintas di ringkasan atas, atau ringkasan bisa dilipat. Konfirmasi dulu letak yang diharapkan pemilik. | M |
| P2-2 | Saat skor tertahan, "What gives you away" dan "What to do first" tidak muncul. | Pengguna tidak melihat temuan yang sudah ada. | Tampilkan temuan tanpa label efek dan langkah tanpa perkiraan skor. | A |
| P2-3 | File UI dibaca dari disk, sedangkan template laporan tertanam di binary. Binary lama dengan file UI baru menghasilkan tampilan rusak. | Terjadi pada 4 Desember: UI terlihat "semakin buruk" karena server lama. | Tanamkan file UI di binary, atau tampilkan peringatan bila versi server dan UI berbeda. | M |
| P2-4 | Test collector kadang gagal sendiri (`TestAccessQueuedSessionGetsTurnBeforeFastSessionRepeats`). | CI tidak bisa dipercaya. | Perbaiki timing test. | A |
| P2-5 | Banyak file lama ber-CRLF sehingga `gofmt -l` ramai. | Mengaburkan masalah format yang nyata. | Normalisasi line ending dalam satu commit terpisah. | A |

## Sudah selesai (4 Desember 2026)

| Commit | Isi | Sumber |
|---|---|---|
| `56007ef` | Ringkasan bahasa Inggris untuk awam di UI dan laporan; detail teknis dilipat. | M |
| `f2393ac` | Nomor dan email ditampilkan utuh agar pemilik bisa memastikan miliknya; nomor yang sama dengan penulisan berbeda ditampilkan sekali. | M |
| `708eb9b` | Tema dan cerita LLM tetap muncul saat pencarian belum selesai semua; status LLM tercatat di terminal server. | M |
| `cbc4e05`, `1c5d945` | P0-1: post, foto, video, dan dokumen yang dikonfirmasi tidak lagi dibaca sebagai profil; nomor dalam daftar harus mengikuti nama subjek. P0-2/P0-3: jawaban Yes / Not mine per detail dan kontak di luar profil ditahan sampai dikonfirmasi. P0-4 (aturan): acara lebih dari 2 tahun ditahan sebagai basi. P0-5: test regresi. Pada kasus nyata, nilai yang dihitung turun dari 10 ke 6: dua nomor milik orang lain, "Music", dan "SMP Nasional Satu" (dari dokumen daftar siswa) keluar; Pokémon dan Trading card games tetap karena muncul tepat di samping nama ("… posted in JUAL BELI POKEMON TCG …"). Skor turun dari 71 ke 51. Daftar "Check these details" dipindah ke bawah "What gives you away" dan terbuka bila tidak ada pertanyaan. | M |
| `c8eeb49` | P1-21/22/24 tahap pertama: ensiklopedia (Wikipedia, wiki fandom, IMDb) dan situs berita dikenali; halamannya tidak pernah dianggap profil subjek walau judulnya diawali nama. Detail yang dimuat ensiklopedia atau 3 situs berita yang menyebut subjek ditahan sebagai `common_knowledge` (policy `derived_clues.common_knowledge`); kontak tidak pernah ditahan dengan cara ini. Catatan "In the public eye" bila subjek mengonfirmasi halaman ensiklopedia atau berita tentang dirinya. Dari 178 kasus tersimpan hanya satu yang berubah (Windah Basudara: "Video games" ditahan karena ada di Wikipedia); kasus orang biasa tidak berubah. | M |

| (commit pembacaan Instagram) | Deep Search dari akun Instagram yang dikonfirmasi membaca hingga 240 postingan per jalan dan melanjutkan dari cursor terakhir pada jalan berikutnya; lokasi dan akun yang ditandai disimpan. Caption dipilah model lokal dengan kutipan wajib; semua detail disimpan di `caption_facts`. Acara, sekolah, hobi, dan tempat kerja yang berguna ikut dihitung. Pencarian web lanjutan memakai nama bersama tempat, acara, dan organisasi dari postingan. Bagian "What your Instagram posts reveal" di UI dan laporan. | M |

| (commit kurasi + kolektor sosial) | P1-27: tahap kurasi LLM berjalan otomatis di akhir Deep Search dan sebelum pencarian lanjutan. Kurasi membaca **semua** sumber teks kandidat terkonfirmasi — caption/postingan setiap platform dan teks halaman, snippet, deskripsi — bukan hanya caption Instagram; setiap usulan wajib menyalin nilai dan kutipan dari sumbernya. Detail orang dekat (dengan hubungan eksplisit), rencana, dan rutinitas kini menjadi bahan pencarian lanjutan, clue turunan, dan narator. Kategori `personal_relationship` dan skenario `personal_trust_request` ditambahkan ke policy, briefing, laporan, dan narator. P1-29: model kurasi terpisah (`-curate-model`), default ke model narator bila tidak diatur. Kolektor postingan sosial untuk semua platform: Bluesky (`getAuthorFeed`), Reddit (`submitted.json`), DEV (`/api/articles`) lewat API publik, masing-masing menulis `{platform}_post`/`{platform}_collection` dengan bentuk yang sama seperti `instagram_post`; Threads, X, dan Facebook dilaporkan `BLOCKED` secara jujur tanpa login/CAPTCHA. `captions.Posts`, kurasi, dedupe, graph, clue, dan PES digeneralisasi ke semua jenis post. | M |

## Urutan kerja yang disarankan

1. P0-1 sampai P0-5 bersama, sebagai satu fitur **kurasi fakta** (apakah tentang subjek, apakah masih bisa dipakai, siapa yang bisa diaku penipu).
2. P1-14 sampai P1-17 (fondasi open source dan demo offline).
3. P1-1, P1-2, P1-6 (model ancaman), lalu P1-3 dan P1-4 (re-check dan remediasi yang bisa dijalankan).
4. P1-8 sampai P1-13 (LLM dan pengumpulan data).
5. P1-18 dan P1-19 (evaluasi dan consent), lalu paket pendaftaran Arsenal.
6. P1-20 sampai P1-26 (tokoh publik) setelah kurasi fakta stabil, karena memakai mesin yang sama dengan tambahan kelangkaan dan klasifikasi sumber. Untuk Arsenal cukup sebagai satu persona sintetis eksekutif, bukan fitur penuh.
7. P2 di sela-sela.

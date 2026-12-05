# Brainstorming: premis dan branding Phish Me If You Can

> Catatan pribadi, 4 Desember 2026. Ini bukan dokumen submission dan bukan klaim kesiapan Arsenal. Tujuannya menguji ide, membandingkan sudut pandang, dan memutuskan arah. Jangan dibaca sebagai keputusan final.

## 1. Apa yang sebenarnya saya punya?

Kalau jujur, tool ini bukan:

- **bukan people-search engine** — bagian itu sudah commodity dan penuh masalah etis;
- **bukan phishing generator** — itu justru frame yang salah dan berbahaya;
- **bukan dashboard OSINT biasa** — karena dashboard hanya menampilkan data.

Yang saya punya adalah **mesin keputusan**:

> fakta publik → tema pretext → fakta mana yang membuatnya believable → set fakta termurah untuk dihapus → re-score.

Aset yang sulit ditiru:

- identity review sebelum scoring;
- provenance per fakta;
- PES yang bisa dijelaskan;
- Shapley attribution;
- remediasi min-cut;
- laporan before/after;
- LLM lokal yang dibatasi fakta.

Batasan yang harus diakui:

- satu subjek per audit;
- baru tiga tema skenario;
- PES masih eksperimental;
- belum ada batch/agregasi;
- data yang dikumpulkan tetap sensitif.

**Pertanyaan kunci:** kalau semua fitur ini dihapus kecuali satu, mana yang paling bernilai? Jawaban saya: **remediasi min-cut + re-score**. Itu yang belum banyak orang punya.

## 2. Pertanyaan branding yang harus dijawab dulu

Sebelum memilih nama atau tagline, jawab ini:

1. **Untuk siapa?** Individu berisiko tinggi, tim security awareness, konsultan, atau pendidik?
2. **Momen “oh”-nya apa?** Saat tema phishing tertutup setelah dua fakta dihapus.
3. **Ketakutan utama pengguna?** Doxxing, surveillance, victim blaming, atau data bocor ke cloud?
4. **Kenapa mereka percaya?** Provenance, consent, lokal, dan tidak ada konten siap kirim.
5. **Kenapa mereka mau bayar?** Prioritas remediasi, laporan yang bisa ditunjukkan, dan waktu yang dihemat.
6. **Apa yang tidak boleh diklaim?** Prediksi siapa yang akan kena phish, akurasi internet-scale, atau kesiapan enterprise.

Kalau pertanyaan ini belum dijawab, branding hanya jadi daftar kata bagus.

## 3. Lima premis alternatif

Ini bukan pilihan benar/salah. Ini sudut pandang yang menghasilkan brand berbeda.

### Premis A — “The attacker’s view”

> “Lihat dirimu seperti penyerang melihatmu.”

- **Yang ditonjolkan:** empati dan kejutan.
- **Audiens:** individu, awareness, demo publik.
- **Kekuatan:** mudah dipahami, cocok untuk pembuka demo.
- **Risiko:** terdengar seperti alat ofensif; bisa memicu kekhawatiran doxxing.
- **Tagline:** “See yourself the way an attacker does.”

### Premis B — “Phishing pre-mortem”

> “Cari tahu kenapa email phishing akan berhasil — sebelum benar-benar dikirim.”

- **Yang ditonjolkan:** pencegahan, bukan serangan.
- **Audiens:** security team, konsultan, individu proaktif.
- **Kekuatan:** jelas defensif, cocok untuk Arsenal, tidak perlu email siap kirim.
- **Risiko:** “pre-mortem” masih jargon untuk sebagian orang.
- **Tagline:** “A phishing pre-mortem for your public footprint.”

### Premis C — “Human Attack Surface Management”

> “Attack surface management, tapi untuk manusia.”

- **Yang ditonjolkan:** kategori dan skala.
- **Audiens:** enterprise, konsultan, investor.
- **Kekuatan:** terdengar seperti kategori baru yang serius; mudah diposisikan di samping ASM.
- **Risiko:** bisa terdengar seperti surveillance karyawan; enterprise belum siap secara fitur dan legal.
- **Tagline:** “Know your human attack surface.”

### Premis D — “Evidence-first exposure”

> “Setiap klaim bisa ditelusuri. Tidak ada tebakan.”

- **Yang ditonjolkan:** kepercayaan dan auditability.
- **Audiens:** peneliti, compliance, security team yang skeptis.
- **Kekuatan:** membedakan dari tool yang suka mengarang; cocok dengan provenance yang sudah ada.
- **Risiko:** kurang emosional; sulit jadi hook demo.
- **Tagline:** “Exposure you can trace. Remediation you can prove.”

### Premis E — “Believability remediation”

> “Bukan sekadar menghapus data. Menghapus alasan pesan itu dipercaya.”

- **Yang ditonjolkan:** mekanisme unik tool.
- **Audiens:** security awareness, high-risk individual, pendidik.
- **Kekuatan:** paling dekat dengan nilai teknis sebenarnya; sulit ditiru dashboard biasa.
- **Risiko:** perlu dijelaskan sedikit lebih lama.
- **Tagline:** “See what makes the message believable. Then remove it.”

**Kombinasi yang saya condongkan:**

- **Hook:** B (phishing pre-mortem) — mudah dipahami dan defensif.
- **Kategori:** C (Human Attack Surface Management) — memberi tempat strategis.
- **Diferensiasi:** E (believability remediation) — menjelaskan kenapa tool ini beda.
- **Demo:** A (attacker’s view) — membuka cerita dengan empati.

## 4. Brainstorm use case

### Yang paling cocok sekarang

**Self-audit dan consented audit untuk individu berisiko tinggi.**

- eksekutif, founder, board member;
- peneliti, jurnalis, aktivis;
- security professional yang ingin audit dirinya sendiri;
- kreator publik dengan jejak digital besar.

Pertanyaan yang dijawab: *“Apa yang akan dipakai penyerang terhadap saya, dan apa yang harus saya hapus dulu?”*

Kenapa cocok: single-subject, butuh review, ada authorization record, hasilnya laporan yang bisa ditindaklanjuti.

### Yang mungkin nanti

| Use case | Kenapa menarik | Apa yang kurang |
|---|---|---|
| Security awareness dengan consent | Contohnya personal, bukan generik | Perlu izin, privacy review, dan desain agar tidak jadi victim blaming |
| Authorized red-team baseline | Langsung relevan untuk audiens Arsenal | Dual-use; perlu guardrail dan kontrak tertulis |
| Pendidikan OSINT/CTF | Kasus Pokémon/TCG sudah kuat untuk mengajar | Perlu modul dan fixture |
| Executive protection | High-stakes, jelas nilainya | Perlu pemahaman alur kerja EP dan kerahasiaan |
| Konsultan privacy/OSINT | Bisa jadi layanan berbayar per engagement | Perlu template laporan dan proses consent |
| Insurance/risk assessment | Ada potensi pasar | Belum ada validasi dan kerangka legal |

### Yang sebaiknya dihindari dulu

- **Enterprise people-risk ranking** — belum ada batch, agregasi, atau kajian legal; rawan disalahgunakan.
- **HR/recruitment screening** — bukan tujuan tool dan berisiko besar.
- **People-search publik** — bertentangan dengan premis consent.
- **Phishing simulation content generator** — frame yang salah; fokusnya harus remediasi, bukan membuat pesan.
- **Dating safety / personal background check** — sensitif dan mudah disalahgunakan.

## 5. Soal “contoh email siap kirim”

Saya sempat menganggap contoh email siap kirim adalah bukti bahwa tool ini “konkret”. Setelah dipikir ulang, itu keliru untuk branding.

- Email siap kirim adalah **konten**, bukan **kapabilitas tool**.
- Untuk Arsenal, itu justru bisa memindahkan perhatian dari remediasi ke sensasi.
- Untuk pengguna, yang dibutuhkan bukan “contoh serangan”, tapi “apa yang harus saya lakukan”.

Penggantinya: **pretext anatomy**.

| Elemen | Isi |
|---|---|
| Claimed identity | Siapa yang diklaim penyerang |
| Reason for contact | Kenapa menghubungi |
| Urgency cue | Tekanan waktu |
| Request | Permintaan level tinggi, bukan kalimat siap kirim |
| Supporting facts | Fakta publik yang membuatnya spesifik, plus sumber |
| Red flags | Tanda yang bisa dipakai defender |

Ini lebih kuat karena menunjukkan **mengapa** pesan bisa dipercaya dan **fakta mana** yang harus dihapus. Kalau suatu saat butuh simulasi yang lebih realistis, jalankan sebagai latihan terkontrol dengan izin, bukan sebagai bagian dari branding tool.

## 6. Nama dan bahasa

### Nama proyek

**Phish Me If You Can** punya kelebihan:

- mudah diingat;
- sudah ada equity;
- cocok untuk komunitas dan Arsenal;
- punya nada menantang yang menarik.

Kelemahannya:

- terdengar seperti phishing simulator;
- bisa dibaca sebagai alat ofensif;
- kurang serius untuk enterprise.

**Rekomendasi:** pertahankan nama, tambahkan descriptor yang langsung menjelaskan batasnya.

> *Phish Me If You Can — a consent-based phishing pre-mortem and exposure remediation tool.*

### Ide nama produk (kalau nanti komersial)

| Nama | Kesan | Catatan |
|---|---|---|
| **PMIYC** | Singkat, komunitas | Kurang jelas untuk pembeli baru |
| **Pretext** | Langsung ke inti | Generik; banyak arti |
| **Believable** | Unik, emosional | Bagus untuk brand konsumen |
| **Exposure Ledger** | Auditability | Terdengar teknis |
| **Phishing Surface** | Deskriptif | Dekat dengan kategori |
| **Human Surface** | Kategori | Luas, bisa jadi payung |
| **Hookpoint** | Demo-friendly | Bisa terdengar ofensif |

Untuk sekarang, jangan rebrand. Fokus pada descriptor dan bukti.

### Bahasa

- **Untuk Arsenal dan dokumen internasional:** English.
- **Untuk wawancara pengguna Indonesia dan catatan pribadi:** Indonesia.
- **Untuk report:** tetap English, konsisten.

Jangan campur bahasa di dalam satu artefak publik.

## 7. Draft tagline

### English

1. **“See what makes the message believable. Then remove it.”** — paling jelas dan paling dekat dengan mekanisme tool.
2. “The attacker’s view of you — with a remediation plan.” — bagus untuk demo.
3. “Know your phishing surface.” — sederhana, mudah diingat.
4. “Exposure, explained. Remediation, measured.” — cocok untuk audiens teknis.
5. “A phishing pre-mortem for your public footprint.” — cocok untuk Arsenal.

### Indonesia

1. **“Lihat kenapa pesan itu bisa dipercaya. Lalu hilangkan alasannya.”**
2. “Tampilkan sisi yang dilihat penyerang — dan cara menutupnya.”
3. “Bukan cuma tahu kamu terekspos, tapi tahu apa yang harus dihapus dulu.”
4. “Ukur permukaan phishing-mu, lalu kecilkan.”
5. “Sebelum mereka meyakinkanmu, lihat dulu apa yang mereka pakai.”

Favorit saya: versi English nomor 1, versi Indonesia nomor 1. Alasannya: fokus pada **believability**, bukan pada data atau serangan.

## 8. Draft positioning statement

### Untuk individu

> Untuk individu yang berisiko tinggi dan ingin memahami mengapa pesan phishing bisa dipercaya, **Phish Me If You Can** adalah audit exposure berbasis consent yang memetakan fakta publik ke tema pretext dan menghitung rencana penghapusan termurah. Berbeda dari tool OSINT yang hanya menampilkan data, tool ini membuktikan pengurangan risikonya lewat re-score.

### Untuk security team

> Untuk security team yang ingin menguji kesiapan manusia tanpa membuat konten phishing, **Phish Me If You Can** adalah phishing pre-mortem yang menunjukkan fakta publik mana yang membuat pretext spesifik, lalu memberi remediasi yang bisa diukur. Berbeda dari simulasi phishing biasa, fokusnya bukan apakah orang mau klik, tapi mengapa pesan itu masuk akal.

### Untuk Arsenal

> **Phish Me If You Can** adalah consent-based phishing pre-mortem yang menemukan fakta publik yang membuat pesan phishing tailored terasa believable, lalu menghitung cara termurah untuk menghapusnya — dan membuktikan penurunannya lewat re-score.

## 9. Brand story 30 detik

**Versi Indonesia:**

> Kebanyakan saran phishing menyuruh orang mengenali umpannya. Tool ini menunjukkan kenapa umpannya bekerja: kampus yang kamu tulis, acara yang kamu hadiri, hobi yang kamu bagi. Dari situ, tool menghitung fakta mana yang paling murah dihapus supaya pretext-nya tidak lagi masuk akal — lalu membuktikan bahwa temanya benar-benar tertutup.

**Versi English:**

> Most phishing advice tells people to spot the hook. This tool shows why the hook works: the campus you listed, the event you attended, the hobby you share. Then it computes the cheapest facts to remove so the pretext stops making sense — and proves the theme is actually closed.

## 10. Demo narrative yang saya bayangkan

| Babak | Isi | Pesan yang ingin tertinggal |
|---|---|---|
| 1. What they see | Persona, jejak publik, skor, akun yang menyumbang | “Ini yang terlihat oleh penyerang.” |
| 2. Why it matters | Dua tema terbuka, satu tertutup, fakta pendukung, provenance | “Ini kenapa pesannya bisa dipercaya — dan ini yang tidak bisa dikarang.” |
| 3. What to do | Remediasi, fakta yang dihapus, tema yang tertutup, PES before/after | “Ini keputusan yang bisa diambil, dan ini buktinya.” |
| 4. Close | Arsitektur, validasi, batasan, etika | “Ini tool defensif yang bisa dipertanggungjawabkan.” |

Momen “oh” ada di babak 3. Kalau demo berhenti di babak 1, tool ini hanya jadi dashboard.

## 11. Yang bisa membuat premis ini gagal

Saya perlu jujur tentang kemungkinan gagal:

- **Pengguna hanya ingin skor**, tidak mau repot remediasi.
- **Consent terlalu sulit** untuk dipraktikkan di organisasi.
- **Data terlalu berisik**, sehingga remediasi terasa tidak akurat.
- **LLM tidak menambah nilai** dibanding template deterministik.
- **Enterprise menuntut batch dan legal review** yang belum ada.
- **Reviewer melihatnya sebagai alat ofensif** karena nama dan contoh.
- **Manual OSINT sudah cukup** untuk banyak orang.
- **PES tidak cukup tervalidasi** untuk dianggap berguna.

Kalau salah satu dari ini terbukti benar, premisnya perlu diubah, bukan hanya di-polis.

## 12. Eksperimen murah sebelum bangun fitur besar

1. **Wawancara 5 orang:** satu eksekutif/individu berisiko, satu awareness lead, satu konsultan, satu pendidik, satu security engineer. Tanya: “Apa yang paling ingin kamu lihat dari tool seperti ini?”
2. **Tes dua tagline:** tunjukkan “attacker’s view” vs “pre-mortem” ke 5 orang. Minta mereka mengulang satu kalimat setelah 10 detik.
3. **Demo video 3 menit:** tunjukkan tema terbuka → remediasi → tema tertutup. Tanya: “Apa yang kamu pahami?” dan “Apa yang ingin kamu lakukan?”
4. **Report sintetis:** beri satu laporan ke 3 orang. Lihat apakah mereka bertanya “apa yang harus saya hapus?” atau “bisa buat contoh email?”. Itu tes positioning.
5. **Landing page sederhana:** dua versi headline, ukur mana yang lebih banyak menghasilkan permintaan audit.

## 13. Keputusan sementara

Kalau saya harus mengunci arah sekarang:

- **Primary use case:** consented phishing pre-mortem untuk individu berisiko tinggi.
- **Kategori:** Human Attack Surface Management.
- **Hook:** “See what makes the message believable. Then remove it.”
- **Nama:** tetap **Phish Me If You Can**, dengan descriptor *consent-based phishing pre-mortem*.
- **Diferensiasi:** remediasi min-cut + re-score, bukan LLM.
- **Demo:** tiga babak, dengan momen tema tertutup setelah remediasi.
- **Yang tidak dilakukan:** membuat email siap kirim, ranking karyawan, atau klaim prediksi.

## 14. Pertanyaan yang masih terbuka

- Persona mana yang paling realistis untuk pilot pertama?
- Pasar awalnya Indonesia, global, atau komunitas open-source?
- Apakah produk ini open-source core + layanan, atau tool internal dulu?
- Siapa yang menjadi reviewer etika/legal untuk data pribadi?
- Apakah “pretext anatomy” cukup menggantikan kebutuhan contoh email?
- Metrik keberhasilan apa yang mau ditunjukkan ke reviewer Arsenal: akurasi fakta, waktu audit, atau penurunan PES?
- Apakah nama “Phish Me If You Can” membantu atau justru menimbulkan prasangka?

## 15. Tes positioning

Positioning ini berhasil kalau setelah demo orang bisa mengulang tiga kalimat ini:

1. “Tool ini menunjukkan fakta publik yang membuat pretext phishing believable.”
2. “Tool ini menghitung cara termurah untuk menghapusnya.”
3. “Tool ini membuktikan penurunannya lewat re-score.”

Kalau yang ditanya justru “bisa buat contoh email phishing?”, berarti demo dan branding-nya masih melenceng dari premis.

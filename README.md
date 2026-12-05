# Phish Me If You Can

[![Validate](https://github.com/HaikalSatrio/Phish-Me-If-You-Can/actions/workflows/ci.yml/badge.svg)](https://github.com/HaikalSatrio/Phish-Me-If-You-Can/actions/workflows/ci.yml)

Mesin Go untuk menganalisis **exposure** seseorang dari evidence publik, dalam konteks penelitian defensif dan berbasis izin (*consent-based phishing pre-mortem*). Alat ini mengumpulkan jejak publik, meminta operator mereview identitas, lalu menghitung **Personal Exposure Score (PES)** beserta skenario penipuan yang didukung data tersebut dan langkah remediasinya.

> **Status: prototipe eksperimental.** PES adalah indeks exposure, bukan probabilitas seseorang terkena phishing. Bobot, threshold, dan rubric belum divalidasi secara empiris. Evaluasi yang ada bersifat offline dan sintetis, bukan ukuran akurasi web.

## Fitur utama

- **Pengumpulan tanpa API key**: pencarian web (SearXNG lokal, DuckDuckGo, Bing RSS), GitHub, DEV Community, Bluesky, Instagram, dan URL langsung. CAPTCHA/login dilaporkan sebagai hambatan akses, tanpa bypass.
- **Review identitas oleh manusia**: hasil selalu berupa kandidat terpisah beserta bukti; tidak ada yang otomatis menjadi identitas terkonfirmasi.
- **Personal Exposure Score (PES)**: lima dimensi, dengan atribusi Shapley per fakta/akun dan remediasi *min-cut* (fakta mana yang perlu disembunyikan).
- **Pemetaan skenario**: jenis pesan penipuan yang didukung fakta publik subjek, tanpa menulis pesan siap kirim.
- **Exposure graph, ringkasan profil, dan laporan HTML mandiri** yang siap dicetak ke PDF.
- **UI lokal** bertahap, serta ekstraksi relasi dengan aturan deterministik atau LLM lokal (Ollama) yang opsional.
- Semua berjalan lokal; snapshot JSON tidak pernah ditimpa.

## Mulai cepat

Memerlukan Go 1.26 atau lebih baru. Jalankan dari root repository.

```sh
go build -o bin/pmiyc ./cmd/pmiyc
go test ./...
```

Jalankan UI lokal (Windows):

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

Lalu buka `http://127.0.0.1:8787`. Alternatif lintas platform: `go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .`. Lihat [panduan UI lokal](docs/LOCAL-UI.md).

Contoh CLI dengan dataset sintetis:

```sh
go run ./cmd/pmiyc import -input fixtures/kevin.json -out data/kevin.json
go run ./cmd/pmiyc analyze -input data/kevin.json -out data/kevin-report.json
go run ./cmd/pmiyc review -input data/kevin.json -candidate kevin-profile-other -decision REJECT -out data/kevin-reviewed.json
```

Pencarian nyata:

```powershell
.\bin\pmiyc.exe search -username "YOUR_USERNAME"
.\bin\pmiyc.exe search -source web -name "Nama Lengkap" -out data/hasil.json
.\bin\pmiyc.exe challenge -input data/hasil.json -out data/hasil-reviewed.json
.\bin\pmiyc.exe report -input data/hasil-reviewed.json -out data/laporan.html
```

Semua output file harus memakai nama yang belum ada. Pencarian web memakai SearXNG lokal bila tersedia (`scripts/start-local-search.ps1`, memerlukan Docker Desktop); tanpa itu, mesin pencarian publik dipakai dan dapat membatasi akses.

## Alur kerja

```
search  →  review identitas  →  analyze / report  →  graph / profile
(kandidat)   (konfirmasi)        (PES, skenario,       (exposure graph,
                                  remediasi)            ringkasan klaim)
```

| Perintah | Fungsi |
| --- | --- |
| `search` | Mengumpulkan kandidat dari web, GitHub, DEV, Bluesky, Instagram, atau URL |
| `candidates`, `next` | Menampilkan kandidat dan pertanyaan tindak lanjut |
| `challenge`, `review` | Review identitas (interaktif atau per kandidat) |
| `enrich`, `review-relation` | Ekstraksi relasi (pekerjaan, pendidikan) dan review klaimnya |
| `analyze`, `report` | Menghitung PES; `report` menghasilkan HTML mandiri |
| `graph`, `profile` | Exposure graph (JSON/DOT) dan ringkasan profil terkonfirmasi |
| `compare` | Membandingkan dua snapshot |
| `benchmark` | Evaluasi yang dapat diulang pada corpus sintetis |
| `serve` | UI lokal |
| `adapters`, `platforms` | Daftar adapter dan platform yang didukung |

Daftar lengkap flag dan perilaku tiap perintah ada di [referensi lengkap](docs/REFERENCE.md).

## Struktur repository

| Direktori | Isi |
| --- | --- |
| `cmd/pmiyc` | CLI |
| `internal/` | Paket inti: `collector`, `search`, `extract`, `identity`, `clues`, `scoring`, `assessment`, `graph`, `report`, `storage`, `webui`, dll. |
| `configs/` | Policy scoring (`experimental-v*.json`) dan konfigurasi collector |
| `web/`, `ui/` | UI lokal dan visual Three.js |
| `fixtures/` | Dataset sintetis |
| `scripts/` | Skrip PowerShell dan reporter Python untuk evaluasi |
| `docs/` | Dokumentasi |

## Dokumentasi

- [Referensi lengkap](docs/REFERENCE.md): detail fitur, collector, dan contoh perintah
- [Arsitektur](docs/ARCHITECTURE.md)
- [Spesifikasi PES](docs/PES_SPEC.md) dan [draf PES 1.0 bergaya CVSS](docs/PES-1.0-DRAFT.md) (belum diimplementasikan)
- [Positioning, use case, dan batas klaim](docs/POSITIONING.md)
- [Batas riset dan roadmap](docs/RESEARCH_SCOPE.md) dan [backlog](docs/BACKLOG.md)
- Pengumpulan: [web dan sosial](docs/WEB_AND_SOCIAL.md), [Instagram](docs/INSTAGRAM-COLLECTOR.md), [GitHub/collector](docs/COLLECTORS.md), [direct](docs/DIRECT_COLLECTION.md), [penemuan akun publik](docs/PUBLIC-ACCOUNT-DISCOVERY.md), [keandalan akses](docs/ACCESS-RELIABILITY.md)
- Analisis: [ekstraksi](docs/EXTRACTION.md), [review identitas](docs/IDENTITY-REVIEW.md), [ringkasan profil](docs/PROFILE-SUMMARY.md), [penelusuran bertahap](docs/ITERATIVE-RESEARCH.md)
- Evaluasi: [benchmark](docs/BENCHMARK.md), [matriks 200 nama](docs/MATRIX-EVALUATION.md), [validasi](docs/VALIDATION.md), [kualitas narasi](docs/NARRATOR-QUALITY.md)
- [Arsip](docs/archive/): catatan bertanggal, hasil eksperimen, dan brainstorming yang tidak lagi menjadi panduan utama

## Privasi dan etika

Gunakan hanya dengan izin subjek atau pada data Anda sendiri. Proyek dan laporan dapat memuat informasi pribadi: direktori `data/` tidak disertakan dalam Git, dan penyimpanan versi awal tidak terenkripsi. Alat ini tidak mengirim pesan, tidak melewati CAPTCHA/login, dan tidak menghasilkan pesan phishing siap kirim.

## Pengembangan

CI (`.github/workflows/ci.yml`) menjalankan build visual, tes UI (Node), `go test`, `go vet`, build CLI, tes reporter Python, dan pemeriksaan data race di Linux. Jalankan secara lokal:

```sh
npm ci && npm run build:visual && npm run test:ui
go test ./... && go vet ./...
python -m unittest discover -s scripts -p "test_*.py" -v
```

## Lisensi

Copyright 2026 HaikalSatrio. Dirilis di bawah [Apache License 2.0](LICENSE). Komponen pihak ketiga yang disertakan membawa lisensinya sendiri (lihat `third_party/` dan `web/vendor/`).

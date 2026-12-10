<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/banner-dark.png">
    <img src="docs/brand/banner-light.png" alt="Phish Me If You Can" width="720">
  </picture>
</p>

# Phish Me If You Can

**A consent-based phishing pre-mortem and minimum-cost exposure remediation tool.**

[![Validate](https://github.com/HaikalSatrio/Phish-Me-If-You-Can/actions/workflows/ci.yml/badge.svg)](https://github.com/HaikalSatrio/Phish-Me-If-You-Can/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)

> **See what makes the message believable. Then remove it.**

Most phishing advice tells people to *spot the hook*. This tool shows **why the hook works**: the campus you listed, the event you attended, the hobby you share, the role you hold. It then computes the *cheapest set of public facts to remove* so a tailored pretext stops being viable, and **proves the reduction by re-scoring**.

It finds the public facts that make a personalized social-engineering message believable, turns them into a CVSS-style **Personal Exposure Score (PES)**, and ends in a prioritized *remediation plan* rather than a raw data dump.

> **Status: experimental prototype.** PES is an exposure index, **not** the probability that someone will be phished. The default score is the PES 1.0 draft, whose CVSS-style constants have not been calibrated against human raters; thresholds and rubrics have not been empirically validated either. The existing evaluations are offline and synthetic; they do not measure accuracy on the web.

---

## What this product is

Phish Me If You Can (PMIYC) is a **Go engine for a consent-based exposure audit of one person**. It answers four questions that ordinary OSINT tools leave open:

| Question | What PMIYC does |
|---|---|
| Which public facts actually support a phishing theme? | Maps each confirmed fact to scenario prerequisites, with a public source behind every claim. |
| Why would a message built from those facts be credible? | Explains, in plain words, *why* an open theme would work, using only facts in the report. |
| Which facts should be removed first? | Computes the minimum-cost set of fact categories that closes every open theme. |
| Did removing them reduce exposure measurably? | Re-scores the result and reports the PES before and after. |

**The differentiator is not "finding data."** It is turning public facts into a defensible *remediation decision*.

### The workflow

```
search  →  identity review  →  analyze / report  →  graph / profile
(candidates) (confirmation)      (PES, scenarios,      (exposure graph,
                                  remediation)          claim summary)
```

1. **Collect** public traces without any API keys from web search (local SearXNG, DuckDuckGo, Bing RSS), GitHub, DEV Community, Bluesky, Instagram, and direct URLs.
2. **Review**: results always stay *separate candidates with their evidence*; nothing becomes a confirmed identity automatically.
3. **Score**: compute the PES together with the scam scenarios the facts support and the steps to remediate them.
4. **Explain**: Shapley attribution per fact and account, an exposure graph, a profile summary, and a standalone HTML report ready to print to PDF.

### What it is not

- **Not a phishing-message generator**: no send-ready messages are produced.
- **Not a people-search or doxxing engine.**
- **Not employee surveillance or ranking.**
- **Not a background-check product** or a substitute for penetration testing.
- **Not a claim that PES predicts who will be phished.**

CAPTCHA and login walls are reported as *access barriers* and are **never bypassed**. Everything runs locally; JSON snapshots are never overwritten.

For the full positioning, use cases, and limits of claims, see [`docs/POSITIONING.md`](docs/POSITIONING.md).

---

## Personal Exposure Score (PES)

PES measures **how much public material is available to craft a personalized social-engineering attack against one person**. Like CVSS for vulnerabilities, it is designed to be *consistent between raters*, *auditable*, *comparable*, and *easy to read* (a `0.0`–`10.0` score with familiar severity bands).

> PES is **not the chance someone gets tricked**. It measures the *availability of material*, not victim behavior.

### The five base metrics

| Metric | Code | Zero-value | Question it answers |
|---|---|---|---|
| **Contact Channel (CC)** | `N` / `P` / `D` | No public route | Can a message reach this person? |
| **Identity Linkage (IL)** | `S` / `M` | One source | Can the sources be combined? |
| **Pretext Context (PC)** | `N` / `L` / `H` | No categories | How rich is the material for a false story? |
| **Authority Leverage (AL)** | `N` / `O` / `R` | No one to imitate | Can the attacker pose as a trusted party? |
| **Scenario Readiness (SR)** | `N` / `P` / `C` | No ready scenario | How ready is a specific attack scenario? |

### The formula

```
Pretext Sub Score  PSS     = 1 − (1 − PC) × (1 − AL) × (1 − SR)
Pretext            Pretext = 6.42 × PSS
Reach              Reach   = 4.60 × CC × IL

Base Score:
  if PSS = 0  → 0.0
  otherwise   → Roundup( min( Pretext + Reach, 10 ) )
```

`Roundup` follows CVSS v3.1 (4.02 → 4.1). If there is **no story material** (`PC`, `AL`, `SR` all `N`), the score is `0.0`; even a public email alone adds no *personal* exposure.

### Severity categories

| Category | Score | Practical meaning |
|---|---|---|
| None | `0.0` | No confirmed personal material. |
| Low | `0.1`–`3.9` | Thin material; a personal attack needs much more research. |
| Medium | `4.0`–`6.9` | Enough material for a message that feels personal. |
| High | `7.0`–`8.9` | Rich material and a contact route; targeted messages are easy to craft. |
| Critical | `9.0`–`10.0` | Complete scenario, can pose as a known person, and direct contact. |

### The vector string

Every score is written with its vector, so it stays auditable:

```
PES:1.0-draft/CC:P/IL:S/PC:H/AL:O/SR:P
```

### Worked example

One confirmed Instagram account; bio mentions a campus (Binus), a hobby (CTF) and two competitions; no public email or phone. The engine fills: `CC:P` (reachable via DM), `IL:S` (one site), `PC:H` (affiliation + interest + activity), `AL:O` (campus known, no named person), `SR:C` (campus and event scenarios complete).

```
PSS     = 1 − (0.44 × 0.78 × 0.44) = 0.8490
Pretext = 6.42 × 0.8490            = 5.451
Reach   = 4.60 × 0.62 × 0.77       = 2.196
Base    = Roundup(7.647)           = 7.7  → High
Vector  = PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:C
```

### Beyond the score

- **Shapley attribution**: every fact and account is a player; the report shows exactly how much each contributes to the score.
- **Min-cut remediation**: the engine finds the *cheapest* set of fact categories to hide so every open scenario closes, and re-scores the result (`pes_after` + `vector_after`).

### How PES is validated

The *scoring mechanics* are implemented and covered by tests (the worked examples above are regression cases). The *constants themselves* are **not yet calibrated**, which is why the version string reads `PES:1.0-draft`. The calibration protocol (`docs/PES-1.0-DRAFT.md` §10) requires:

1. **3–5 independent human raters** (security lecturers, red-team/SOC practitioners, CTF players), *not* AI models.
2. A **15–20 profile reference set** in one-page cards, without scores.
3. **Round A** (holistic None→Critical rating) followed by **Round B** (per-metric rating).
4. **Inter-rater agreement** measured with Krippendorff's alpha; constants adjusted until the formula matches the raters' reference.

The operational pipeline is evaluated separately on a **200-name public matrix** (four modes per person: web collection with rules, with a supplied account, and local Qwen replay); see below.

For the complete story, read [`docs/PES.md`](docs/PES.md) (overview), [`docs/PES-1.0-DRAFT.md`](docs/PES-1.0-DRAFT.md) (full spec), and [`docs/PES_SPEC.md`](docs/PES_SPEC.md) (legacy v1/v2, retained for reproducibility).

---

## Key features

- **Collection without API keys**: web search (local SearXNG, DuckDuckGo, Bing RSS), GitHub, DEV Community, Bluesky, Instagram, and direct URLs. CAPTCHA and login walls are reported as access barriers, never bypassed.
- **Human identity review**: results stay separate candidates with their evidence; nothing is auto-confirmed.
- **Personal Exposure Score (PES)**: CVSS-style `0.0`–`10.0` score with vector, Shapley attribution per fact/account, and min-cut remediation ("which facts to hide").
- **Scenario mapping**: the *kinds* of scam messages the facts support, without writing ready-to-send messages.
- **Exposure graph, profile summary, standalone HTML report**: ready to print to PDF.
- **Step-by-step local UI** + relationship extraction with deterministic rules or an optional local LLM (Ollama).
- **Fully local**: sensitive material never needs a cloud service; JSON snapshots are never overwritten.

---

## Setup and quick start

> Full step-by-step (Go, Docker Desktop, SearXNG, Ollama, model choice, troubleshooting): see [`docs/SETUP.md`](docs/SETUP.md).

Three components make up a complete setup. Only Go is required; Docker + SearXNG and Ollama + a model are optional but enable local web search and the LLM steps (caption reading, curation, scenario narratives).

| # | Component | What it gives you | Command |
|---|---|---|---|
| 1 | **Go 1.26+** | builds the engine and CLI | `winget install GoLang.Go` |
| 2 | **Docker Desktop + SearXNG** | local web-search engine on `127.0.0.1:8888` | `winget install Docker.DockerDesktop`, then `scripts/start-local-search.ps1` |
| 3 | **Ollama + `qwen3:8b`** | local LLM for captions, curation, and narratives | `winget install Ollama.Ollama`, then `ollama pull qwen3:8b` |

### Step 1: Go

```sh
go build -o bin/pmiyc ./cmd/pmiyc
go test ./...
```

### Step 2: Docker Desktop and local SearXNG

SearXNG is the metasearch the `web` collector tries first. Docker Desktop needs admin rights and WSL 2 on first install.

```powershell
winget install Docker.DockerDesktop      # once; then start it and select Linux containers
powershell -ExecutionPolicy Bypass -File scripts/start-local-search.ps1
Invoke-WebRequest http://127.0.0.1:8888/healthz   # must return OK
```

### Step 3: Ollama and the model

```powershell
winget install Ollama.Ollama
ollama serve
ollama pull qwen3:8b        # ~5 GB; measured default: 2/2 narratives, 0 ungrounded
ollama list                  # qwen3:8b must appear
```

`qwen3:8b` is the recommended model. `qwen2.5:7b` is kept for A/B only: it writes delivered-message prose and false participation claims, so the safety gates reject it. See [NARRATOR-QUALITY.md](docs/NARRATOR-QUALITY.md) for the measured comparison.

### Start the UI (Windows, one command)

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

The script is idempotent: it installs Go and Ollama when missing, pulls the model, starts Docker Desktop and SearXNG, builds the executable, and starts the UI on <http://127.0.0.1:8787>. Flags: `-Model`, `-Port`, `-SkipSearch`, `-NoInstall`, `-SearchTimeout`.

> Cross-platform alternative (needs only Go): `go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .`. See the [local UI guide](docs/LOCAL-UI.md).

### CLI with synthetic data (offline)

```sh
go run ./cmd/pmiyc import -input fixtures/kevin.json -out data/kevin.json
go run ./cmd/pmiyc analyze -input data/kevin.json -out data/kevin-report.json
go run ./cmd/pmiyc review -input data/kevin.json -candidate kevin-profile-other -decision REJECT -out data/kevin-reviewed.json
```

### A real search

```powershell
.\bin\pmiyc.exe search -username "YOUR_USERNAME"
.\bin\pmiyc.exe search -source web -name "Full Name" -out data/results.json
.\bin\pmiyc.exe challenge -input data/results.json -out data/results-reviewed.json
.\bin\pmiyc.exe report -input data/results-reviewed.json -out data/report.html
```

Every output file must use a name that does not exist yet. Web search uses local SearXNG when available; without it, public engines are used and may limit access. CAPTCHA and login walls are reported as access barriers and never bypassed.

---

## Commands

| Command | Purpose |
| --- | --- |
| `search` | Collect candidates from the web, GitHub, DEV, Bluesky, Instagram, or a URL |
| `candidates`, `next` | Show candidates and follow-up questions |
| `challenge`, `review` | Review identities (interactively or per candidate) |
| `enrich`, `review-relation` | Extract relationships (work, education) and review their claims |
| `analyze`, `report` | Compute PES; `report` produces standalone HTML |
| `graph`, `profile` | Exposure graph (JSON/DOT) and summary of confirmed profiles |
| `compare` | Compare two snapshots |
| `benchmark` | Repeatable evaluation on a synthetic corpus |
| `serve` | Local UI |
| `adapters`, `platforms` | List supported adapters and platforms |

All flags and command behavior are covered in the [full reference](docs/REFERENCE.md).

---

## Repository layout

| Directory | Contents |
| --- | --- |
| `cmd/pmiyc` | CLI entry point |
| `internal/` | Core packages: `collector`, `search`, `extract`, `identity`, `clues`, `scoring`, `assessment`, `graph`, `report`, `storage`, `webui`, and others |
| `configs/` | Scoring policies (`pes-1.0-draft.json`, `experimental-v*.json`) and collector configurations |
| `web/`, `ui/` | Local UI and Three.js spatial visual |
| `fixtures/` | Synthetic datasets |
| `scripts/` | PowerShell launch scripts and Python evaluation reporters |
| `docs/` | Documentation |
| `benchmarks/` | Evaluation result artifacts |

---

## Evaluation & validation

There is **no claim of calibrated accuracy**. What exists is a layered, reproducible evaluation discipline:

| Scope | What it measures | Reference |
|---|---|---|
| **Regression corpus** | Deterministic extraction (role/company/relationship) against labeled synthetic cases | [`docs/VALIDATION.md`](docs/VALIDATION.md) |
| **Benchmark** | Rules vs. local Ollama on a 24-case synthetic corpus | [`docs/BENCHMARK.md`](docs/BENCHMARK.md) |
| **200-name matrix** | Operational collection + extraction across 4 modes/person (800 outputs), 160 held out | [`docs/MATRIX-EVALUATION.md`](docs/MATRIX-EVALUATION.md) |
| **PES calibration** | Not yet run; protocol defined (human raters, Krippendorff's alpha) | [`docs/PES-1.0-DRAFT.md#10`](docs/PES-1.0-DRAFT.md) |

These evaluations are offline and synthetic; they do not measure accuracy on the web or on real identities. Provenance is enforced structurally: timestamps cannot lie in the future, URLs cannot carry credentials, and inference quotes must come from the supporting evidence.

---

## Documentation

**Core**

- [Setup guide](docs/SETUP.md): Go, Docker Desktop + SearXNG, Ollama + model, verification, troubleshooting
- [Personal Exposure Score (PES) overview](docs/PES.md)
- [PES 1.0 draft: full CVSS-style specification](docs/PES-1.0-DRAFT.md)
- [PES legacy v1/v2](docs/PES_SPEC.md) *(legacy; retained to reproduce old reports)*
- [Architecture](docs/ARCHITECTURE.md)
- [Full reference](docs/REFERENCE.md)
- [Positioning, use cases, and limits of claims](docs/POSITIONING.md)

**Collection**

- [Web and social](docs/WEB_AND_SOCIAL.md) · [Instagram collector](docs/INSTAGRAM-COLLECTOR.md) · [GitHub collector](docs/COLLECTORS.md) · [Direct collection](docs/DIRECT_COLLECTION.md) · [Public account discovery](docs/PUBLIC-ACCOUNT-DISCOVERY.md) · [Access reliability](docs/ACCESS-RELIABILITY.md)

**Analysis**

- [Extraction](docs/EXTRACTION.md) · [Identity review](docs/IDENTITY-REVIEW.md) · [Profile summary](docs/PROFILE-SUMMARY.md) · [Iterative research](docs/ITERATIVE-RESEARCH.md)

**Evaluation**

- [Benchmark](docs/BENCHMARK.md) · [200-name matrix](docs/MATRIX-EVALUATION.md) · [Validation](docs/VALIDATION.md) · [Narrator quality](docs/NARRATOR-QUALITY.md)

**Other**

- [Research scope and roadmap](docs/RESEARCH_SCOPE.md) · [Backlog](docs/BACKLOG.md) · [Archive](docs/archive/)

---

## Privacy & ethics

Use it **only with the subject's permission or on your own data**. Projects and reports can contain personal information: the `data/` directory is excluded from Git, and storage in this early version is not encrypted. The tool does not send messages, does not bypass CAPTCHA or login, and does not produce ready-to-send phishing messages.

## Development

CI (`.github/workflows/ci.yml`) runs the visual build, UI tests (Node), `go test`, `go vet`, the CLI build, the Python reporter tests, and a data-race check on Linux. Run the same locally:

```sh
npm ci && npm run build:visual && npm run test:ui
go test ./... && go vet ./...
python -m unittest discover -s scripts -p "test_*.py" -v
```

## License

Copyright 2026 HaikalSatrio. Released under the [Apache License 2.0](LICENSE). Bundled third-party components carry their own licenses (see `third_party/` and `web/vendor/`).
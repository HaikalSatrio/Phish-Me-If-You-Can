# Phish Me If You Can

[![Validate](https://github.com/HaikalSatrio/Phish-Me-If-You-Can/actions/workflows/ci.yml/badge.svg)](https://github.com/HaikalSatrio/Phish-Me-If-You-Can/actions/workflows/ci.yml)

A Go engine that analyzes a person's **exposure** from public evidence, for defensive, consent-based research (a *consent-based phishing pre-mortem*). It collects public traces, asks an operator to review identities, then computes a **Personal Exposure Score (PES)** together with the scam scenarios that data supports and the steps to remediate them.

> **Status: experimental prototype.** PES is an exposure index, not the probability that someone will be phished. The default score is the PES 1.0 draft, whose CVSS-style constants have not been calibrated against human raters; thresholds and rubrics have not been empirically validated either. The existing evaluations are offline and synthetic; they do not measure accuracy on the web.

## Key features

- **Collection without API keys**: web search (local SearXNG, DuckDuckGo, Bing RSS), GitHub, DEV Community, Bluesky, Instagram and direct URLs. CAPTCHA and login walls are reported as access barriers and are never bypassed.
- **Human identity review**: results are always separate candidates with their evidence; nothing becomes a confirmed identity automatically.
- **Personal Exposure Score (PES)**: the CVSS-style [PES 1.0 draft](docs/PES-1.0-DRAFT.md), a 0.0–10.0 score with a vector such as `PES:1.0-draft/CC:P/IL:S/PC:H/AL:O/SR:P`, with Shapley attribution per fact and account, and *min-cut* remediation (which facts to hide).
- **Scenario mapping**: the kinds of scam messages the subject's public facts support, without writing ready-to-send messages.
- **Exposure graph, profile summary and a standalone HTML report** ready to print to PDF.
- **Step-by-step local UI**, plus relationship extraction with deterministic rules or an optional local LLM (Ollama).
- Everything runs locally; JSON snapshots are never overwritten.

## Quick start

Requires Go 1.26 or later. Run from the repository root.

```sh
go build -o bin/pmiyc ./cmd/pmiyc
go test ./...
```

Start the local UI (Windows):

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

It installs Go and Ollama with winget when they are missing, pulls the local model, starts Docker Desktop and the local SearXNG, then builds and starts the UI. Then open `http://127.0.0.1:8787`. Cross-platform alternative: `go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .`. See the [local UI guide](docs/LOCAL-UI.md).

CLI example with synthetic data:

```sh
go run ./cmd/pmiyc import -input fixtures/kevin.json -out data/kevin.json
go run ./cmd/pmiyc analyze -input data/kevin.json -out data/kevin-report.json
go run ./cmd/pmiyc review -input data/kevin.json -candidate kevin-profile-other -decision REJECT -out data/kevin-reviewed.json
```

A real search:

```powershell
.\bin\pmiyc.exe search -username "YOUR_USERNAME"
.\bin\pmiyc.exe search -source web -name "Full Name" -out data/results.json
.\bin\pmiyc.exe challenge -input data/results.json -out data/results-reviewed.json
.\bin\pmiyc.exe report -input data/results-reviewed.json -out data/report.html
```

Every output file must use a name that does not exist yet. Web search uses a local SearXNG when available (`scripts/start-local-search.ps1`, requires Docker Desktop); without it, public search engines are used and may limit access.

## Workflow

```
search  →  identity review  →  analyze / report  →  graph / profile
(candidates) (confirmation)      (PES, scenarios,      (exposure graph,
                                  remediation)          claim summary)
```

| Command | Purpose |
| --- | --- |
| `search` | Collect candidates from the web, GitHub, DEV, Bluesky, Instagram or a URL |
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

## Repository layout

| Directory | Contents |
| --- | --- |
| `cmd/pmiyc` | CLI |
| `internal/` | Core packages: `collector`, `search`, `extract`, `identity`, `clues`, `scoring`, `assessment`, `graph`, `report`, `storage`, `webui`, and others |
| `configs/` | Scoring policies (`experimental-v*.json`) and collector configurations |
| `web/`, `ui/` | Local UI and Three.js visual |
| `fixtures/` | Synthetic datasets |
| `scripts/` | PowerShell scripts and Python evaluation reporters |
| `docs/` | Documentation |

## Documentation

- [Full reference](docs/REFERENCE.md): features, collectors and command examples
- [Architecture](docs/ARCHITECTURE.md)
- [PES specification](docs/PES_SPEC.md) and the [CVSS-style PES 1.0 draft](docs/PES-1.0-DRAFT.md) (not implemented)
- [Positioning, use cases and limits of claims](docs/POSITIONING.md)
- [Research scope and roadmap](docs/RESEARCH_SCOPE.md) and the [backlog](docs/BACKLOG.md)
- Collection: [web and social](docs/WEB_AND_SOCIAL.md), [Instagram](docs/INSTAGRAM-COLLECTOR.md), [GitHub collector](docs/COLLECTORS.md), [direct collection](docs/DIRECT_COLLECTION.md), [public account discovery](docs/PUBLIC-ACCOUNT-DISCOVERY.md), [access reliability](docs/ACCESS-RELIABILITY.md)
- Analysis: [extraction](docs/EXTRACTION.md), [identity review](docs/IDENTITY-REVIEW.md), [profile summary](docs/PROFILE-SUMMARY.md), [iterative research](docs/ITERATIVE-RESEARCH.md)
- Evaluation: [benchmark](docs/BENCHMARK.md), [200-name matrix](docs/MATRIX-EVALUATION.md), [validation](docs/VALIDATION.md), [narrator quality](docs/NARRATOR-QUALITY.md)
- [Archive](docs/archive/): dated notes, experiment results and brainstorming that are no longer primary guides

## Privacy and ethics

Use it only with the subject's permission or on your own data. Projects and reports can contain personal information: the `data/` directory is excluded from Git, and storage in this early version is not encrypted. The tool does not send messages, does not bypass CAPTCHA or login, and does not produce ready-to-send phishing messages.

## Development

CI (`.github/workflows/ci.yml`) runs the visual build, UI tests (Node), `go test`, `go vet`, the CLI build, the Python reporter tests, and a data race check on Linux. To run the same locally:

```sh
npm ci && npm run build:visual && npm run test:ui
go test ./... && go vet ./...
python -m unittest discover -s scripts -p "test_*.py" -v
```

## License

Copyright 2026 HaikalSatrio. Released under the [Apache License 2.0](LICENSE). Bundled third-party components carry their own licenses (see `third_party/` and `web/vendor/`).

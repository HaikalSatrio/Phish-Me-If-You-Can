# Setup guide

How to set up Phish Me If You Can from a clean machine: Go, Docker Desktop with local SearXNG, and Ollama with the local model. For the full command reference see [REFERENCE.md](REFERENCE.md); for the UI itself see [LOCAL-UI.md](LOCAL-UI.md).

## What you end up with

| Component | What it gives you | Required? |
|---|---|---|
| **Go 1.26+** | Builds the engine and the CLI | Yes |
| **Docker Desktop + SearXNG** | One stable local web-search engine on `127.0.0.1:8888` | No; without it, public search engines are used and may limit access |
| **Ollama + `qwen3:8b`** | Local LLM for caption reading, curation, and scenario narratives | No; without it, every model step fails with a note naming the cause |

Everything runs on loopback. Nothing calls a cloud API.

## One command (Windows)

If all you want is "make it work":

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

The script is idempotent and does the whole setup on first run:

1. Installs **Go** with winget when missing and builds the UI executable.
2. Installs **Ollama** with winget when missing, starts it, and pulls the default model `qwen3:8b` (several GB, first run only).
3. Starts **Docker Desktop**, waits for its Linux engine, and brings up **SearXNG**.
4. Starts the UI on <http://127.0.0.1:8787>.

Useful flags: `-Model`, `-Port`, `-Restart`, `-NoInstall` (only start what is installed), `-SkipSearch` (leave Docker and SearXNG alone), `-SearchTimeout` (seconds, default 180), `-NarrateTimeout`, `-OllamaUrl`.

The rest of this guide is the same setup, step by step, for when the script cannot do something (Docker Desktop needs admin rights and a reboot on its first install) or when you are on another platform.

---

## Step 1: Go

```powershell
winget install GoLang.Go
go version   # must print 1.26 or later
```

Then build and test from the repository root:

```sh
go build -o bin/pmiyc ./cmd/pmiyc
go test ./...
```

## Step 2: Docker Desktop and local SearXNG

SearXNG is the local metasearch the `web` collector tries first. It runs as one container.

1. Install Docker Desktop (needs admin rights, WSL 2, and often a reboot on first install):

   ```powershell
   winget install Docker.DockerDesktop
   ```

2. Start Docker Desktop and make sure it runs the **Linux** container engine. Check it from a terminal:

   ```powershell
   docker info --format '{{.ServerVersion}}'
   ```

3. Start SearXNG from the repository root:

   ```powershell
   powershell -ExecutionPolicy Bypass -File scripts/start-local-search.ps1
   ```

   The script generates a `SEARXNG_SECRET`, runs `docker compose -f deploy/searxng/compose.yaml up -d`, and waits until the service is healthy.

   Manual equivalent (any platform with Docker):

   ```sh
   export SEARXNG_SECRET=$(openssl rand -base64 32)   # Windows: generate any long random string
   docker compose -f deploy/searxng/compose.yaml up -d
   ```

4. Verify:

   ```powershell
   Invoke-WebRequest http://127.0.0.1:8888/healthz   # must return OK
   ```

SearXNG binds to `127.0.0.1:8888` only. The engine configuration in `deploy/searxng/settings.yml` enables `yahoo` and `google cse` (real destination URLs) and disables `brave` and `duckduckgo` (cloak or TLS problems from this host). Upstream search availability still depends on your network.

## Step 3: Ollama and the model

Ollama serves the local LLM on `127.0.0.1:11434`. Three model-powered features use it: Instagram/post caption reading, Deep Search curation, and scenario narratives in the HTML report.

1. Install:

   ```powershell
   winget install Ollama.Ollama
   ```

   The installer usually starts the service. If not, start it in a background window:

   ```powershell
   ollama serve
   ```

2. Pull the model (about 5 GB download):

   ```powershell
   ollama pull qwen3:8b
   ```

3. Verify both:

   ```powershell
   ollama list                                    # qwen3:8b must be listed
   Invoke-RestMethod http://127.0.0.1:11434/api/tags
   ```

### Which model

`qwen3:8b` is the measured default: 2/2 narratives, 0 ungrounded claims, 15 to 20 seconds per report on an RTX 5050 8 GB. `qwen2.5:7b` is not a sound default; it writes delivered-message prose and false participation claims, and the safety gates reject its output. Measured comparison and the gates are documented in [NARRATOR-QUALITY.md](NARRATOR-QUALITY.md).

| Model | VRAM (Q4) | Verdict on 8 GB GPUs |
|---|---|---|
| `qwen3:8b` | ~5.2 GB | Fits; recommended |
| `qwen2.5:7b` | ~4.7 GB | Fits; weak instruction following, keep for A/B only |
| `qwen3:14b` | ~9 GB | Does not fit at full context |
| `gemma3:12b` | ~7.3 GB | Tight, slow |

To use a different model with the UI: `-Model qwen3:14b`. With the CLI: `serve -model qwen3:8b -ollama-url http://127.0.0.1:11434`, or `report -model qwen3:8b`. A cold model load can take about 90 seconds on CPU; warm, about 20 to 45 seconds. Warm the model before a demo.

## Step 4: start the tool

Local UI:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
# open http://127.0.0.1:8787
```

Cross-platform foreground alternative (needs only Go):

```sh
go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .
```

CLI only, no UI:

```powershell
.\bin\pmiyc.exe search -source web -name "Full Name" -out data/results.json
```

## Verification checklist

Run these in order; every row must pass before the next:

| # | Check | Expected |
|---|---|---|
| 1 | `go version` | 1.26 or later |
| 2 | `go build -o bin/pmiyc ./cmd/pmiyc` | exits 0 |
| 3 | `docker info --format '{{.ServerVersion}}'` | prints a version |
| 4 | `Invoke-WebRequest http://127.0.0.1:8888/healthz` | OK |
| 5 | `ollama list` | lists `qwen3:8b` |
| 6 | `Invoke-RestMethod http://127.0.0.1:8787/api/health` | `service` is `pmiyc-ui` |

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `winget` cannot install Docker Desktop | Docker Desktop needs admin rights, WSL 2, and often a reboot. Install it once manually, then rerun the script. |
| "Docker engine did not start" | Open Docker Desktop, select Linux containers, and resolve any WSL startup error. The script refuses to fake a working search. |
| SearXNG never becomes healthy | `docker compose -f deploy/searxng/compose.yaml logs --tail 50`; a failed `SEARXNG_SECRET` is the usual cause. |
| `Ollama is not reachable at http://127.0.0.1:11434` | Start it: `ollama serve`. Curation and narratives fail until it runs. |
| `Model 'qwen3:8b' is not installed` | `ollama pull qwen3:8b`. |
| Narratives missing from the report | Ollama down, model missing, or validation rejected the output. Rerun with `$env:PMIYC_DEBUG_NARRATIVE = '1'` to see the rejection reason. |
| Port 8787 in use | `-Port 8788`, or stop the other service. |
| Old UI still running from an old build | The script stops it automatically; `-Restart` forces it. |
| Web search returns nothing | SearXNG upstream engines depend on the network; public engines may rate-limit. This is an access barrier, reported as such, never bypassed. |

## Minimal setup

Docker and Ollama are optional. The smallest useful install is Go alone: build the CLI, run the offline fixtures, and `serve` the UI without model steps (they fail with a named cause) and with public search engines.

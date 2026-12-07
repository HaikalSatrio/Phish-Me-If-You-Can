# Public access reliability

Connection success, availability of search results and identity match are three different measures. HTTP 200 does not prove a page contains usable results. Candidates that are found still need identity review.

## Default configuration

New searches use `configs/collector-default-v3.json`. This profile enables a per-host queue, persistent cooldown, respect for `Retry-After`, at most one retry, and at most 5 seconds of waiting on a cooldown. The minimum delay is 1 second per host and 6 seconds for search. State is stored in `data/access-state`, relative to the working directory. The system resolver and standard TLS negotiation are still used, except for `html.duckduckgo.com`, which is resolved through Cloudflare DNS-over-HTTPS because some ISP resolvers block it. Version v2 (system resolver for every host) remains available to resume old sessions.

The default profile has not been retested live against providers; the pilot numbers in the access report apply only to the configuration recorded in that report. Longer delays and retries can add latency. The Google browser and SearXNG engine fan-out are still outside this HTTP queue.

The `collector-v1.json` configuration remains available for reproduction and for continuing old sessions. Resume must pass the same `-config` as the original session; changing the default does not change old snapshots.

## Running on WSL

From the repository directory, with a local SearXNG running on port 8888:

```bash
go build -o bin/pmiyc ./cmd/pmiyc
./bin/pmiyc search -source web -name "Simon Willison" \
  -config configs/collector-reliable-v4.json
```

This profile is opt-in. Old configurations remain available to reproduce the baseline. It selects the Bing and Yahoo engines in SearXNG after local probing; their availability still depends on the instance and the origin services. The `collector-reliable.json`, `v2` and `v3` profiles are earlier experimental configurations, not current recommendations.

## Available changes

| Area | Behavior |
|---|---|
| Engine selection | When `searxng_engines` is set, the request no longer includes `categories=general`. This stops SearXNG from adding general category engines beyond your choice. |
| DuckDuckGo DNS | The profile uses Cloudflare DNS over HTTPS only for `html.duckduckgo.com`. Certificates are still checked and non-public destinations still rejected. Other hosts use the system resolver. |
| Bing TLS | `classical_tls_hosts` limits the key exchange curves to X25519/P-256/P-384 only for `www.bing.com`. Minimum TLS 1.2, certificate and hostname checks, and address checks stay active. This profile does not offer post-quantum key exchange to that host. |
| Request spacing | The per-host schedule is shared between processes that use the same `access.state_dir`: minimum 1 second, or 6 seconds for search. A request reserves a slot, then the gap between starts is still checked so a fast process cannot keep taking another process's turn. |
| Retry | At most one retry in this profile for timeouts or HTTP 502/503/504, within time and budget limits. Certificate failures are not retried. |
| Restrictions | HTTP 429 follows `Retry-After`, or waits 15 minutes if absent. HTTP 401/403 and challenge or login pages also cause a cooldown. |
| Short cooldown | This profile allows up to 5 seconds of total cooldown waiting per gate call, if it still fits within the session deadline. Extending a cooldown does not reset the waiting allowance. Longer cooldowns are recorded as deferred requests. |
| Suspended engines | SearXNG manages each engine's cooldown. One failing engine does not close access to the whole local service. |
| Audit | `search.access` stores host, connection result, HTTP status, duration and the reason for deferral. Queries and credentials are not copied into these transport records. |

`access.state_dir` is relative to the working directory. Use the same directory for all processes that must share access limits. The state does not coordinate browsers, phone apps, other devices, or engine requests inside SearXNG; SearXNG limits still apply on their own.

If a process is killed while writing state, a `.lock` file may be left behind. The tool stops accessing that host rather than ignoring the lock. Make sure no PMIYC process is active before clearing a lock that was truly left behind. Do not delete state files to avoid a cooldown.

## Reading results

- `RESPONSE`: an HTTP response was received; check the status and parser result separately.
- `NETWORK_ERROR`: the connection or request failed, including DNS, TLS and timeouts.
- `DEFERRED`: the request was not sent because of cooldown, deadline, cancellation or budget. **Not successful access.**
- `STATE_ERROR`: the cooldown could not be saved; check the state directory.

The budget covers content request attempts, including retries. DNS lookups are infrastructure requests outside that count. The Google browser has its own mechanism and counting. No content cache was used to produce these test numbers.

Instagram may still refuse anonymous access. An index result about Instagram is not evidence that an Instagram page was retrieved. If direct access is needed, evaluate an official route that fits your permission and study scope; swapping scrapers alone does not guarantee the 429 goes away.

## Retesting

```bash
python3 scripts/benchmark_consistency.py \
  --binary bin/pmiyc --config configs/collector-reliable-v4.json \
  --rounds 3 --out data/new-access-run
python3 scripts/report_access_reliability.py \
  --run data/new-access-run --out data/new-access-run/access-summary.json
python3 scripts/report_consistency.py \
  --run data/new-access-run --out data/new-access-run/consistency-summary.json
```

The runner uses eight public names, two workers, an initial delay of at least six seconds, and a GitHub API control for six known usernames. Use a new directory for experiments with a different binary or config. Do not read repetitions over eight people as a large population sample.

## Tools reviewed

| Tool | Decision for PMIYC |
|---|---|
| [SearXNG](https://docs.searxng.org/dev/search_api.html) | Used; fixed the engine parameter in the existing integration. |
| [go-retryablehttp](https://github.com/hashicorp/go-retryablehttp) | Supports retry and backoff. Not added, because PMIYC needs to count every attempt, share state between processes and keep the existing public destination guard. |
| [Resty](https://github.com/go-resty/resty) | Alternative HTTP client; a full migration is not needed for the problems found. |
| [Colly](https://github.com/gocolly/colly) | Crawler framework; does not by itself fix wrong DNS or provider restrictions. |
| [Instaloader](https://instaloader.github.io/troubleshooting.html) | Its documentation also describes 429 and a rate controller. Not installed as a claimed fix for Instagram access. |
| [Cloudflare DNS over HTTPS](https://developers.cloudflare.com/1.1.1.1/encryption/dns-over-https/make-api-requests/dns-json/) | Used in a limited way to work around an observed difference in DuckDuckGo DNS resolution. |

No new dependencies were installed. The implementation uses the Go standard library and keeps TLS and destination address checks.

Go describes curve configuration and the change to default hybrid key exchange in its [TLS documentation](https://go.dev/pkg/crypto/tls/?m=old) and the [Go 1.26 release notes](https://go.dev/doc/go1.26). Local tests found the Bing handshake hanging with the default of the toolchain used, while the classical profile responded. This indicates a compatibility problem on the tested path; it does not identify the network device or the provider's internal cause with certainty.

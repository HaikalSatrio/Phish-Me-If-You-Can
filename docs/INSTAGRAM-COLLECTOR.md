# Go Instagram collector

Integrated on 30 October 2026. It adapts an anonymous subset of Instaloader 4.16 from a separate Go prototype; it is not a port of all Instaloader features. The source license is in [instaloader-LICENSE](../third_party/instaloader-LICENSE).

**Caption fix:** the collector now reads captions already present in the profile's HTML timeline first. A live test on `YOUR_USERNAME` retrieved the caption **“[test account caption redacted]”** with one request and post status `SUCCESS`. Previously that caption was ignored, and the extra detail request then hit 429.

## Run on WSL

From the repository root:

```bash
go build -o bin/pmiyc ./cmd/pmiyc

# One already known username; old configs still work.
./bin/pmiyc search -source instagram -username YOUR_USERNAME \
  -out data/instagram-search.json

# Alternative: profile URL.
./bin/pmiyc search -source url \
  -url 'https://www.instagram.com/YOUR_USERNAME/' \
  -out data/instagram-url.json

# Combine with web search. Every account remains its own candidate.
./bin/pmiyc search -source web -name 'SUBJECT NAME' \
  -account instagram:USERNAME \
  -out data/web-instagram.json
```

Use a new output name on every run, or drop `-out` so a name is generated. There is no need to activate Python or a venv, run the prototype, or set environment variables. `auto` mode still uses the public API sources that were already available; Instagram is called through the paths above. Direct post URLs do not use this Instagram adapter yet: the adapter takes a profile.

The default is **at most 3 posts**, in the order Instagram returns them, which is not guaranteed to be the three newest. Add this field to a copy of the full collector config if you need a different limit; accepted values are 1–12:

```json
"instagram": { "max_posts": 3 }
```

Then use `-config configs/CONFIG-NAME.json`. Request budget and timeout still apply. If the HTML timeline already contains captions and the publisher identity, one profile request is enough for the available sample. The detail API is called only when that information is missing or invalid; that path needs an anonymous bootstrap and one detail request per post. Pagination can add requests. Profile research from web search results receives a metadata budget matching the post limit, as long as session budget remains.

## What is stored and extracted

| Data | Location in JSON |
|---|---|
| Observed username and display name | `candidates`, with initial decision `PENDING` |
| Caption, URL, publication time, publisher username and ID | `social_posts[]` |
| Mentions, hashtags, explicit labels `Lokasi:`, `Location:`, `Kegiatan:`, `Acara:`, `Event:`, `Organisasi:`, `Organization:` | `social_posts[].clues`, with the original quote and `UNVERIFIED` |
| Evidence ID, source URL, request URL, observation time, response hash, parser rule | `social_posts[].sources` and `instagram_post` evidence |
| Source profile, sample limit, number collected, stop reason, status per stage, request receipts | `instagram_collection` evidence; `value` is serialized JSON |
| Access trace and session status | `search.access`, `search.events`, `search.status` |

`social_posts` is rebuilt from evidence during normalization. Editing the derived view does not change the source evidence. Caption spacing, line breaks, emoji and capitalization are preserved after Unicode NFC normalization. A `null` caption means the source explicitly returned no caption; a missing field is treated as a parser failure.

The HTML timeline does not always provide a publication time. In that case `published_at` is empty, `timestamp_status: "UNAVAILABLE"`, and the CLI shows `Published: unknown (not provided by source)`. The observation time is not used in place of the upload time. Available captions are still stored, without extra requests made only to fill in dates.

A post is linked to a profile only when both the publisher's username **and account ID** match the profile metadata. The `pk` ID and the web `id` are two different kinds of ID: `publisher_id_type` records which one, and the check compares IDs of the same kind. Missing metadata, or the same username with a different ID, stops collection with a failed or partial status. Collaboration posts that appear on the profile grid but were published by another account (different username **and** ID) are skipped without being linked to the profile and without stopping collection; their count is recorded as `skipped_other_publishers`. New post codes can be 39 characters long; codes up to 64 characters are accepted. Multi-account ownership models are not supported yet.

Timeline evidence uses rule `instagram-timeline-v1`. The source URL remains the post URL, while `request_url` and the hash point to the profile response or pagination page that actually supplied the caption. The detail API uses `instagram-post-v1`. Posts from two different responses are not carelessly given the same response hash.

A mention is not proof that two people met. A location label is not proof of current location. A caption does not automatically become an employer, a candidate location, a relationship between people, or PES input. An identity confirmed by the operator also does not verify caption content. `OBSERVED` on evidence means the content was observed at the source; its claims remain `UNVERIFIED`.

The hash is a fingerprint of the response that was read, not proof that a caption is true or an Instagram signature. Full HTTP response HTML/JSON is not stored, so this is not yet a replayable response archive. Caption quotes, selected metadata and the hash are stored in the case.

## Review and reading results

```bash
./bin/pmiyc next -input data/instagram-search.json
./bin/pmiyc challenge -input data/instagram-search.json \
  -out data/instagram-reviewed.json
./bin/pmiyc profile -input data/instagram-reviewed.json \
  -out data/instagram-profile.json

# With jq, if available:
jq '.social_posts // []' data/instagram-search.json
jq '.evidence[] | select(.type == "instagram_collection") | .value | fromjson' \
  data/instagram-search.json
```

Review cards show captions and provenance. The profile report includes only posts from confirmed profiles; caption claims remain unverified. Long diagnostic JSON is not printed in full to the terminal.

## Reliability and what statuses mean

- Transport still validates TLS and restricts connections to public addresses; HTTP/2 is enabled on the Instagram adapter.
- Both the session budget and the adapter's local budget are checked. The minimum gap between Instagram requests is three seconds; adapter time is at most 75 seconds, or the session deadline if shorter. Responses are capped at 8 MiB.
- Anonymous bootstrap cookies and tokens live only in memory. No login session is imported and no media is downloaded.
- There is no automatic Instagram retry. HTTP 429 follows `Retry-After`, or a 15-minute cooldown if none is given. HTTP 401/403 also trigger a cooldown. Cooldown status is shared through `access.state_dir`; the default `data/access-state` stays active for Instagram when an old config has no `access`.
- `PRIVATE_PROFILE_NOT_REQUESTED`: profile metadata succeeded, private posts were not requested.
- `EMPTY`: the timeline is explicitly empty. A missing timeline, a login or challenge page, or a format change is not `EMPTY`.
- `sample_limit`: the sample limit was reached. `source_end`: the source says this is the last page; it does not prove that the whole account history is available anonymously.
- A session can be `PARTIAL` even though the sample succeeded, because account coverage is not declared complete. Check profile and post status separately.
- If the profile succeeds but post details fail, the profile and the posts already retrieved are still stored. A cooldown that prevents access is not counted as a sent HTTP request.

## Integration validation

Automated tests cover 18 caption fixtures compared against Python; Unicode and null; pagination; publisher mismatch; private profiles; response limits; budgets; cross-session cooldown; no retry on 503/429; web and URL dispatch; per-post provenance; quote-based labels; separation of identity review from claims; normalization stability; and no PES increase from captions or diagnostics.

Additional regressions ensure that timeline captions need only one request, unavailable times are not invented, web IDs are not confused with `pk` IDs, publisher mismatch does not trigger a detail request, and pagination evidence uses its own response hash.

```bash
go test ./...
go vet ./...
go test -race ./internal/instagram ./internal/collector ./internal/search ./cmd/pmiyc
```

Initial integration run: 531 tests and subtests passed across 14 packages with tests. After the caption fix: **538 tests and subtests passed**, with no failures; `go vet` and the race check also passed. Network diagnostics are opt-in and skipped in the ordinary suite. The caption fix logs are stored separately in `data/instagram-caption-fix-tests-20261030.jsonl` and `data/instagram-caption-fix-race-20261030.txt`. The WSL binary was built as `bin/pmiyc`; the pre-integration executable is kept as `bin/pmiyc-before-instagram-20261030`.

Live test on 30 October (WIB), one account owned by the user:

| Run | Result |
|---|---|
| Initial integration, before HTTP/2 negotiation | Profile HTTP 302; stopped, not claimed as success |
| Unmodified Go prototype, as control | Profile and one caption succeeded, 3 requests, about 6.5 seconds |
| Integration with HTTP/2 | Profile and bootstrap HTTP 200; post detail HTTP 429, 3 requests; profile stored and cooldown active |
| Final CLI during cooldown | `BLOCKED`, 0 requests sent; `search.access` records `DEFERRED` and the cooldown time |
| Final CLI after cooldown, about 17:33 WIB | Profile and bootstrap HTTP 200; post detail HTTP 429 again. All three used HTTP/2. Profile stored, 0 captions; cooldown active again |
| Timeline reading fix, about 17:53 WIB | One profile response with HTTP 200 produced the caption “[test account caption redacted]”; post status `SUCCESS`, `source_end`, 1 request, about 0.94 seconds of collector time. No detail API request |
| Verification of the final `bin/pmiyc`, about 17:57 WIB | The same caption and URL succeeded again; post status `SUCCESS`, 1 request. Artifacts: `data/instagram-caption-final-20261030.json` and `.txt` |

Artifacts after the fix: `data/instagram-caption-fixed-20261030.json` and `.txt`. The caption and post URL are identical to the prototype control result `../instagram-go-prototype/results/integration-control-20261030.json`. The timeline source does not provide the timestamp that the prototype's detail API result had; this difference is kept explicit.

Artifacts before the fix: `data/instagram-integration-own-20261030.json`, `data/instagram-integration-http2-20261030.json`, `data/instagram-integration-cooldown-20261030.json` and `data/instagram-integration-final-20261030.json`. All account artifacts are in a local directory that is not added to Git.

**Limits of the conclusion:** captions have been retrieved live through the integrated collector for that test account. The cause of the 429 on the detail endpoint has not been isolated; the fix removes the need for that request when the caption is already in the profile response. Instagram's anonymous endpoints can still change or be restricted. One test account is not evidence that access will always succeed for every account.

## Long reads during Deep Search

An ordinary search takes a sample of 12 posts. Deep Search from an Instagram account the subject has confirmed requests up to `deep_max_posts` posts (default 240, maximum 1000, set under `instagram` in the collector config). In this mode the collector reads pages of 12 posts and stops on page boundaries, so `next_cursor` always points to the next unread page; posts without captions are counted in `unread_posts`. The request limit follows the number of pages (`posts/12 + 4`), the delay between requests still applies, and an Instagram restriction stops reading with the cursor saved. The next Deep Search continues from that account's last cursor (`resumed_from`). Location labels (`location`, `location_id`) and tagged accounts (`tagged_users`) are also stored on `instagram_post` evidence.

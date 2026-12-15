# Local UI

The start page shows the title **Phish Me If You Can**, a short English subtitle and a single white input on a plain black background. The first step accepts a name, email, `github:username`, `instagram:username` or profile URL. Press Enter to answer the employer, then the city or region. Both extra clues are optional and can be skipped by pressing Enter on an empty input. Escape goes back a step with the answers kept. The start page only ever holds the title, subtitle and one input. Press Enter to continue. A thin-lined X in a small circle appears only when the input has content and clears it; there is no checkmark button, instruction paragraph or step counter. After the three steps, a dialog shows a summary of the clues and the basis of permission before collection runs. For `@username`, the platform is chosen in that dialog. The subtitle changes with a short animation that follows the reduced motion preference.

## Running

Run from the repository root on Windows:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/start-local-ui.ps1
```

Open `http://127.0.0.1:8787`. The script builds the executable if it is missing or if the Go source (`cmd/`, `internal/`, `go.mod`, `go.sum`) is newer, then runs the server in the background. If a UI server from an old executable is still running on that port, the script stops it and runs the latest build; `-Restart` forces a restart. Choose another port with `-Port 8788`. Logs and the PID are kept in `data/ui-*` and `data/ui-server.pid`.

The script also prepares everything the UI calls, so a fresh clone needs only this one command:

- **Go**: installed with winget when missing and the executable must be built.
- **Ollama**: installed with winget when missing, started when it is down, and the model (`-Model`, default `qwen3:8b`, about 5 GB) is pulled on first run. Curation, caption reading and scenario narratives all use this model.
- **Docker Desktop and SearXNG**: Docker Desktop is started when its engine is down, then `scripts/start-local-search.ps1` brings up SearXNG on `127.0.0.1:8888`. Docker Desktop itself is not installed automatically, because it needs admin rights, WSL 2 and often a reboot; install it once with `winget install Docker.DockerDesktop`.

Any step that fails is reported as a warning and the UI still starts: without Ollama the model steps fail with a note that names the cause, and without SearXNG web search uses public engines. `-NoInstall` starts only what is already installed, `-SkipSearch` leaves Docker and SearXNG alone, and `-SearchTimeout` sets how long to wait for Docker and SearXNG (default 180 seconds). Files in `web/` are read directly from disk, so UI changes only need a page reload.

Foreground alternative on platforms with Go:

```sh
go run ./cmd/pmiyc serve -addr 127.0.0.1:8787 -root .
```

SearXNG is optional and follows the collector configuration. To start the local search engine, use `scripts/start-local-search.ps1`; the UI is available without SearXNG.

## Demo and review

The `/api/cases/demo` endpoint provides the synthetic Mira Example fixture for backend testing. Opening the UI, the demo, an imported snapshot or history does not run collection from external sources. Bootstrap only checks the health of the loopback SearXNG. Source links open only when clicked.

Deep Search on the synthetic sample does not run collection either. After you save a sample candidate as belonging to the subject, Deep Search replays the prepared results in `fixtures/demo-deep-search.json`: a public commit email on the sample GitHub account. Only results for the confirmed seeds are added, and the audit record says that no URL was fetched. This lets the whole demo work offline: sample → review → Deep Search → score → fixes.

Select a candidate to see sources, origin link quotes, claims and the research trail. Identity choices are drafts until **Save review** succeeds. Saving requires a reason and creates a new snapshot; the original is not overwritten. PES and graph numbers follow the saved snapshot, so draft changes do not affect them yet. Confirming a profile does not automatically verify employment or education claims.

The summary above the candidate list is written in English for non-experts and built by `report.Brief`, the same as the top of the HTML report. It contains: the exposure level from the PES 1.0 draft (**None** 0.0, **Low** < 4.0, **Medium** < 7.0, **High** < 9.0, otherwise **Critical**) with the score out of 10 and its vector, shown when hovering the score (snapshots scored under a legacy policy keep the old 0–100 bands); **What gives you away**, the data types with the most influence, labeled Major (≥ 20% of the score), Moderate (≥ 7%) or Minor, with where they were found; **Scam messages someone could write about you**, the scenarios that can already be written (support ≥ threshold) or not, with the data held or still missing; and **What to do first**, steps that start with removing public contacts, then remediation steps, with page links and the estimated score afterwards. Phone numbers, email addresses and other values are shown in full so the owner can make sure the page is really theirs; the same number written differently (for example `+62 822…` and `0822…`) is shown once. Shapley, scenario prerequisites and remediation cuts are inside the **Technical details for researchers** fold. The summary is hidden while there is an unsaved review draft.

The **Check these details** section of the summary lists every detail used by the score and every detail held back, one row per value, with the pages where it appears. A number or email found next to the name on a page that is not the subject's profile is asked about first (**Yes, it's mine** / **Not mine**) and is not counted before it is answered. **Not mine** removes that value from the score, themes and steps on every page; **Undo my answer** restores it. Answers stay drafts until saved; saving calls `POST /api/cases/{id}/facts`, creates a new snapshot with a `review-facts` audit, and does not change the parent snapshot or its sources. Events more than 2 years before collection are marked too old and not counted. Details already published by an encyclopedia or three news sites are marked as common knowledge, with the site names, and not counted. The HTML report lists held details under "Details we didn't count". The section sits right under **What gives you away**; the list opens directly when nothing needs answering. Status chips (**All**, **Needs your answer**, **Counted**, **Not counted**, each with its count) and a text filter narrow the list; the other details are grouped by kind, and groups of more than four fold under their count until opened, filtered or answered.

**Output** is one page with a sticky table of contents (section names and item counts, the current section highlighted); below 1100 px wide it becomes a scrollable bar above the sections. The order is: summary (the verdict plus figures for exposure, confirmed pages, counted details, details waiting for an answer, scam messages and evidence), **What gives you away**, **Check these details**, **What your posts reveal**, **Scam messages someone could write about you** (with **Generate Scenario** and the privacy and security assessment), **What to do first**, **Evidence**, and the technical fold. Each section can be hidden and shown again; the table of contents opens a hidden one. **Evidence** holds identity confidence, the confirmed profiles, observed information, inferred information and exposures. Inferred information is grouped by kind: specific details (schools, places, hobbies) open first, while hashtags, account mentions and posts fold under their count. Hashtags and mentions show as chips (×N when they appear in several posts); selecting one shows its quote and every source. A group shows its first 12 rows or 48 chips and a **Show all** button for the rest, and the evidence filter searches every item, drawn or not. Search-engine sources are named (Local search (SearXNG), DuckDuckGo search, Instagram post) instead of showing 127.0.0.1. Nothing is dropped: every detail stays reachable. The full HTML report has the same order and a table of contents built from plain links, because it runs without scripts.

A subject who confirms encyclopedia or news pages about themselves gets an **In the public eye** note at the top of the summary and report: details that are already public are not counted and need not be hidden; the risk lies in little-known details and in people impersonating the subject, so the subject is advised to announce their official accounts and numbers and that they never ask for money, codes or payment changes by message.

The **Claims** tab shows every employment, education or position claim with its quote, period and source. Three buttons per claim record a decision: **Quote supports it** (ACCEPT), **Not supported** (REJECT) or **Not reviewed** (PENDING). Decisions stay drafts until **Save claim review** is saved with a reason. Saving calls `POST /api/cases/{id}/relations` and creates a new snapshot with a `review-relations` audit; the parent snapshot does not change, and decisions equal to earlier ones are not recorded again. Accepted claims fill the company, role and education summaries on the profile. Claims stay `UNVERIFIED`, do not change identity decisions and do not enter PES. Rejected claims move to the **Rejected claims** list and can be reopened with **Not reviewed** or accepted. This behaves like the CLI `review-relation` command, which now uses the same function (`enrich.ReviewRelations`).

Choose **See my results** to open **Overview**. The profile and exposure score appear together, followed by the first remediation option when available. **Your details** groups entries by category and supports filtering by source, value and review status. Expand a row to inspect sources, change an answer or open a matching confirmed detail in **Map**. Saving creates a new snapshot and returns to **Your details**. **Fix plan** separates additional contact advice from the projected score. Researcher details are under **Why**. The last tab is **Scam examples**. Empty sections are skipped.

In **Map**, pages sit along the top and every detail is grouped by the kind of exposure it is, with the pages it was found on and the points it contributes to the score; selecting a page lists its details. A caption is treated as a source: posts fold into one **Posts read** group, and a detail read only from a caption is marked *read from your posts*. Each group shows the first eight rows and a **Show more** button. Category chips stay above the list and the **More filters** fold holds unconfirmed candidates and clues read from titles and snippets. **Compare fix plan** uses confirmed accounts and the first remediation option; **Hide** labels identify proposed changes, leaving the original snapshot intact. Comparison is unavailable when any action lacks a unique matching link. Returning to **Current** restores the filters.

Snapshots can be imported or exported through the UI. Import validates the schema, not the truth of sources.

## Search

Pressing Enter shows the scope of the query, the basis of permission, and the collector budget and deadline. The default configuration collects up to 20 candidates with a budget of 40 requests and a session deadline of 150 seconds. The operator must choose own data or written permission before collection starts. Queries and clues are sent to search providers while the search runs. Following linked accounts is active only if chosen; links remain candidates for review.

Only one search runs at a time. A search keeps running when the tab is reloaded and is found again as long as the same server process is alive. **Cancel** stops the work through its context; a partial diagnostic snapshot is saved if the engine produces one. Restarting the process does not resume unfinished UI jobs.

## Storage and limits

The server accepts only loopback binding. Host and Origin are validated, mutations require a session token and JSON, and assets use a local CSP. This is not a multi-user service and provides no network authentication. Snapshots and audits are stored as local files in `data/ui`; protect filesystem access on the device, because the application does not encrypt the files.

The audit records query, clues, basis of permission, budget and collection limits before the collector is called. Reviews record the parent snapshot. File writes do not overwrite old files and are atomic per file, not a transaction across files. CAPTCHA and login remain access barriers, with no bypass.

UI testing uses synthetic fixtures and a mock collector. No search for real people was run for this validation.

The input flow test without network can be run with `node --test tests/ui-story.test.cjs`. It covers required clues, answer mapping, skipping optional clues, choosing a username platform, and correction through previous steps.

## Spatial background

The landing page includes a local Three.js scene: a starfield with real depth and an input-driven camera journey. The planet and orbital ring have been removed. Each Enter advances the camera to a new spatial stop as the next input enters with a depth transition. Escape reverses the route and restores the previous answer. Typing adds a brief response to the stars; focusing the input adds a subtle highlight. The gray search input stays above the decorative canvas, without a border or focus glow. The canvas does not capture pointer or keyboard input and is hidden on the results view.

Animation is capped at 30 fps and pixel ratio 1.5. Rendering pauses in hidden tabs. Results retain the spatial scene at a fourth camera stop. Reduced motion renders a static scene. Without WebGL2, or if initialization fails, the regular search interface remains available. No CDN requests, downloaded textures, or third-party runtime scripts are required.

Source lives in `ui/`; the prebuilt `web/ambient.js` is committed so the Go server can run without Node. Rebuild after changing the scene:

```sh
npm ci
npm run build:visual
npm run test:ui
```

Three.js and esbuild versions are pinned in `package-lock.json`. The Three.js MIT license is retained at `web/vendor/THREE-LICENSE.txt`. CI rebuilds the visual and runs the UI, geometry, and fallback checks. GPU rendering and the final visual composition still need direct browser review because the preview host was unavailable during implementation.

The scene receives step numbers and focus/typing activity only, without input values. These events stay inside the local page. Reduced motion jumps directly to the current spatial stop and removes the input transition.

Initial UI look: typography, spacing, restrained glass styling, dark review dialogs, and labeled clue summaries are consolidated in `web/experience.css`; `web/app.css` retains the case and evidence workspace styles. The input action is disabled until the local session is ready and a required clue is present. Optional clues remain skippable. The review shows only the fields that were provided.

The glass input uses a lighter translucent surface and dark text. The custom circular clear control replaces the native search cancel icon; it clears only the current answer and does not advance the flow.

## Backend flow and recovery

Search requests validate authorization, account clues, company/location text, and the optional `site` hint before creating a job or calling a collector. Company/location whitespace is normalized; line breaks, control characters, and values longer than 150 bytes are rejected. The effective domain hint is validated and forwarded to the collector. `site` adds search context; it does not restrict every collection request to that domain.

A search writes its audit record before collection. Its terminal status is saved separately as `<id>.job.json`, alongside the immutable result snapshot. `GET /api/jobs/{id}` can recover this status after a restart without starting collection:

| Persisted state | API result after restart |
| --- | --- |
| Finished job with a valid snapshot | Original terminal status and snapshot ID |
| Cancelled or failed job | Original cancellation or failure |
| Older snapshot without job metadata | Recovered snapshot with a note that the original job status is unknown |
| Search audit without a result | `interrupted`; start a new search explicitly |
| Job references a missing or invalid snapshot | `error`; no usable snapshot ID is advertised |

Snapshots, audit records, and job metadata are atomic individually, not a cross-file transaction. A failure to persist terminal metadata adds a job note. Graceful shutdown on Ctrl+C or SIGTERM rejects new jobs, cancels active work, waits for the workers to save their available result/status, and shuts down HTTP. A forced process kill can still leave an interrupted search.

The synthetic backend integration test covers search, pending identities and claims, claim review, identity confirmation, scoring and HTML export, with authorization carried through review parents. Accepting a claim alone does not bypass identity review. Tests do not contact the fixture URLs or perform live collection.

## Context-first matching and inline results

A one-word name with a company, organization, or domain clue now searches that context before the bare-name fallback. DuckDuckGo and Bing use the same first phrase as SearXNG. The exact-title Wikipedia fallback and broad biography expansion are skipped for these ambiguous contextual searches. Dictionary/name-meaning results are filtered from this candidate flow; multiword identity queries retain their existing fallback behavior.

When a supported individual profile title expands the given name and the collected source repeats the affiliation, the candidate may be ranked likely for review. It stays PENDING: neither the supplied institution nor a first-name match confirms account ownership. The full name must come from source evidence; it is not completed from an expected answer or user history. These changes improve query selection and review ordering, not guaranteed live recall.

Reports now render in the existing workspace after a saved identity confirmation. View report / Review sources switches between the report and evidence without opening another tab. The report iframe has a fixed same-origin case endpoint and is sandboxed without script permissions. Report CSP permits embedding only by the same origin; third-party frames and scripts remain blocked. A saved confirmed profile name personalizes the case heading, while unconfirmed searches display the original name and affiliation clue.

## Selected-profile search defaults and continuous presentation

The case API exposes `deeper_clues` for each candidate. Both the dialog and backend derive these from the selected candidate: a source display name or supported profile title, an account handle from a recognized profile URL, and the selected candidate context when available. The previous search name is a fallback only when no usable source name exists, and the dialog labels that fallback as a name clue. Old input handles are never substituted for the selected account. Post URLs and ordinary pages without a recognized profile route do not invent a username.

The detected platform/username is read-only in the dialog and derived again by the backend; the request cannot silently replace it with a different handle. Source names remain search clues, not independent verification of identity. A saved identity confirmation and explicit authorization are still required before deeper collection starts.

When the selected candidate is a confirmed social account, Deep Search reads its long post history instead of a short sample: up to `instagram.deep_max_posts` posts (default 240) for Instagram, or up to the same count through the public API for Bluesky, Reddit and DEV. Threads, X and Facebook have no login-free public post API and are reported `BLOCKED`. The read turns post locations into places the person went, accounts tagged in two or more posts into people close to them, and asks the local model to read every caption or post body for places, people, events, groups, schools, workplaces, hobbies, plans and routines. Every detail the model proposes must quote its source text, or it is dropped. The job shows which stage is running ("reading what the social posts reveal", then "curating what the collected pages reveal", then "searching the web for …").

After the posts are read, a curation pass reads every other text-bearing source the Deep Search collected about each confirmed candidate (page text, search snippets and descriptions) with the same grounded-and-quoted rule, so a boss, a close friend or a plan named on a collected page also becomes search material. The curation model is set by `-curate-model` and falls back to the narrator's `-model` when unset; a small model can curate because every proposal is checked against the source. The same Deep Search then searches the web for the name next to the details seen in the most sources, on what is left of the request budget, and the curation runs again at the end over the pages that follow-up search found. When a caption or post states the owner's own fuller name ("I'm Haikal Satrio Dewandaru", "nama saya …"), that name is read without the model, adopted as the subject's name for the report and later searches, used as the follow-up's primary name, and shown under **Your own name in your posts**; the next Deep Search form labels it **Name from your own posts**. The summary gains **What your posts reveal**, grouped by kind with the post or page each detail came from; the HTML report has the same section. Details judged too vague are counted but kept in the snapshot. When an account has more posts than one Deep Search can read, or the model ran out of time, the status line says so and the next Deep Search continues from the older posts and the unread captions and pages. The status line sums the readings of all confirmed profiles into one sentence per kind (for example "181 posts collected; the local model has read 64 captions in total. 9 pages collected about this person from 6 profiles; the local model has read 15 pages.") and asks for another Deep Search once.

Landing, source review, and inline reports now share the dark neutral glass palette. The results retain a search bar and the Three.js scene, with restrained depth on cards. Embedded reports use a transparent background so the same spatial scene remains behind the report; downloaded reports retain a standalone background and a light print stylesheet.

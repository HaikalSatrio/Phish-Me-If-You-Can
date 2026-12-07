# Clue-based search and linked public accounts

The CLI supports public email, organizations, employer, location, known accounts and following account links. The goal is to collect candidates that can be examined, not to declare that a profile is a person's second account.

## Getting started

Use your own accounts and data, or those you have permission to assess. The examples below use a synthetic identity; replace it only with clues that fit your testing scope.

```powershell
.\bin\pmiyc.exe search -source web -name "Mira Example" -email "mira@example.org" -organization "Orbit Labs" -organization "Cedar Community"
.\bin\pmiyc.exe search -source web -name "Mira Example" -company "Orbit Labs" -location "Bandung"
.\bin\pmiyc.exe search -source web -account "instagram:YOUR_HANDLE" -account "github:YOUR_HANDLE" -discover-accounts
.\bin\pmiyc.exe search -source web -url "https://your-authorized-public-profile.example/" -discover-accounts
```

`-email` is passed to search providers as an explicit clue and stored in the local snapshot. The address must be a plain email address, without a display name or search operators. The domain is normalized; the mailbox is not changed or split into username guesses. Format support is limited to the simple ASCII addresses the CLI validates; that support does not prove the mailbox exists or who owns it.

When an email is given, an index result must mention the same mailbox in its title or snippet. An email that appears only as a URL parameter is not enough. `mira+other@example.org`, `other.mira@example.org` and `mira@example.org.evil.test` are different from `mira@example.org`. With an additional name or username, that identity clue is still checked. This restriction can miss accounts that do not publish the email; an empty result does not prove an account does not exist. Explicit accounts given by the operator and source links remain source candidates of their own, not proof of the email or of shared ownership.

`-organization` can be repeated for up to four different organizations. Organizations are used in query variations and result ranking; they do not become employment facts or raise identity confidence. An organization alone is not enough to start a person search; add a name, email, account or URL. `-company` remains available for an employer clue and comparison against source fields that were actually read. SearXNG query variations are still limited to four; budget or deadline can stop the variants before every clue is tried.

Email and organization are supported by the web, SearXNG, DuckDuckGo, Bing, Google HTML, Brave and Google API search modes. Username and direct API adapters reject them so that clues are not silently ignored. Google HTML currently reads titles and links, so an email present only in a snippet can be missed. The Wikipedia title fallback is skipped for email queries because it cannot keep the mailbox restriction.

## How linked accounts are found

`-discover-accounts` permits searching for additional public accounts. Accounts given directly through `-account` are still fetched as seeds without this flag; following additional accounts through source links, including `rel="me"`, requires it. Ordinary public biography research remains available.

Accepted link signals include `rel="me"`, explicit labels such as `My Instagram`, `Second account` or `Akun kedua`, and platform links in the supported profile detail area. Company links, navigation and footer links, hidden elements, ordinary mentions, post URLs, login paths, unknown redirect queries and lookalike hosts are not promoted to personal accounts by these rules.

Supported profile routes: Instagram, GitHub, DEV, LinkedIn, Facebook, X/Twitter, TikTok, YouTube handles, Threads, Reddit users, Pinterest and Bluesky handles. A broader search registry does not mean every route has a dedicated profile adapter. Pages that cannot be read may stay `BLOCKED`.

A redirect from a published account to another handle or platform is not accepted as a candidate for that account. Known route aliases, such as Twitter to X, can be compared without removing the original source URL or quote. Similar names or handles do not verify a shared owner.

Links follow the existing request budget, candidate limit, deadline, cancellation, deduplication and research step limits. At most four `follow_link` steps are used in one collection attempt; that limit does not guarantee four accounts will be found. Resumed attempts use the remaining session budget. Results can include biographies and supporting sources, not only social accounts. There is no enumeration of private accounts, no password checking, no mailbox existence check through login or reset, and no message sending.

## Review and resuming a session

```powershell
.\bin\pmiyc.exe next -input data/results.json -out data/new-review-cards.json
.\bin\pmiyc.exe challenge -input data/results.json -out data/results-reviewed.json
.\bin\pmiyc.exe search -input data/results.json -config configs/collector-default-v3.json -organization "Additional organization"
.\bin\pmiyc.exe search -input data/results.json -config configs/collector-default-v3.json -discover-accounts=false
```

Review cards contain `linked_from`, the reason for discovery, and link evidence with quote and provenance when available. That evidence is a statement from the source; sources can be wrong, outdated, or refer to an account that is not the subject's. Candidates stay `PENDING` and need review. Identity confirmation does not verify every claim, and email or organization input does not automatically become evidence or PES.

Email, organization and discovery choices are kept on resume. The configuration must match the original session. An email already set cannot be changed to another mailbox in the same session. `-discover-accounts=false` explicitly turns off additional account discovery on the next attempt, without removing evidence already stored. Old snapshots without the new fields can still be read by this version; old binaries with a strict decoder may reject new snapshots.

## CAPTCHA, login and restrictions

The collector recognizes challenge markers, visible password forms, JavaScript requirements, consent pages and source restrictions. Barriers are reported as `BLOCKED` with a suggestion to use another public source or a permitted API; they are not `EMPTY` and not profile evidence. Ordinary CAPTCHA widgets on contact forms, and articles that discuss CAPTCHA, are tested so they are not always treated as blocking pages.

This change adds no CAPTCHA or login bypass, no browser cookie import and no password storage. Use the service's normal verification interface or an official API that fits your permission. The existing GitHub collector supports a token through `GITHUB_TOKEN`; the token is not written to configuration snapshots. No login or CAPTCHA testing against real services was done for this implementation.

## Offline demo

```powershell
.\bin\pmiyc.exe candidates -input fixtures/linked-accounts-demo.json
.\bin\pmiyc.exe next -input fixtures/linked-accounts-demo.json -out data/new-demo-link-review.json
.\bin\pmiyc.exe analyze -input fixtures/linked-accounts-demo.json -out data/new-demo-link-score.json
```

The fixture was written synthetically to show three candidates and their link evidence. No URL was accessed when the fixture was written or when the review and analysis commands above run. The account URLs in it do not claim that those accounts exist. All candidates still need review, so no PES is given.

## Validation

Tests cover email-only queries through a SearXNG loopback test server; lookalike mailboxes and attacker suffixes; query variants and fallbacks that keep the email; resume without mutating the original snapshot; input not becoming evidence or PES; profile route parsing; opt-in including `rel="me"`; company, hidden, post and login links; redirects that change owner; chains, cycles, budgets and cancellation; provenance on review cards; and access barriers with public page controls.

Testing uses fixtures, HTTP mocks and loopback test servers. There is no measurement yet of success in finding secondary accounts, identity precision, or provider reliability on real networks. Live testing requires the account or domain scope, the basis of permission, allowed techniques and request limits to be set first.

In the 29 November 2026 validation, all Go tests and vet passed, including 23 new test functions. Race checks for collector, search, domain and identity passed; 19 new feature tests were run directly on Windows and six Python reporter tests passed. Replaying the old extraction corpus still gave TP 16 / FP 0 / FN 0 on 24 cases; the old corrections corpus stayed at TP 2 / FP 0 / FN 0 on six cases. These numbers come from the development regression set and do not measure accuracy on real identities.

The [validation summary and artifact hashes](../benchmarks/results/2026-11-29-public-discovery.json) stores check results, the list of new tests, code hashes with LF line endings, and local log references. The offline demo produces three `PENDING` candidates, two cards with source link evidence, and a `null` PES before identities are reviewed.

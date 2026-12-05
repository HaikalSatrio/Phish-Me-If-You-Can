# Direct collection and observation changes

This experimental collection path uses public HTML, without API credentials or a browser. It implements two adapters: GitHub and DEV Community. Regression tests cover matching profile metadata, conflicting URLs, and bounded redirects. See VALIDATION.md for live checks; these do not establish reliability across all accounts and layouts.

The GitHub `github-html-v4` rule maps explicit company, location, website, and email fields inside the visible `vcard-details` container. Matching profile URL metadata, profile type and visible username are required. The public-page path reuses this rule on single-account GitHub URLs without an additional request. Repository content, hidden markup and unsafe website links cannot populate these fields through this rule. Conflicting values remain separate source claims instead of selecting one summary value. These are public self-descriptions, not verified current employment or account ownership; CSS classes and the supported HTML layout can change.

## Usage

Current rules are `github-html-v4` and `devto-html-v3`. Visible profile text excludes hidden child elements. Links nested inside company/location fields are not interpreted as personal website/email fields. See [the corrective regression tests](archive/EXISTING-REPAIRS-2026-11-28.md).

Run from the repository root. Use an account you own or are authorized to assess.

```powershell
.\bin\pmiyc.exe adapters
.\bin\pmiyc.exe search -source direct -username "HaikalSatrio" -platform github
.\bin\pmiyc.exe search -source direct -username "YOUR_USERNAME" -platform all
```

New searches supplying a username default to the free public API mode `auto`. Select `-source direct` for HTML collection. Existing saved sessions retain their original source. `-platform all` in direct mode means only the adapters listed by `adapters`. The larger `platforms` registry describes search-index discovery, not implemented direct adapters. Instagram, Facebook, and LinkedIn do not yet have direct adapters.

The `github` source remains the existing optional API collector. Use `-source direct -platform github` for HTML without an API. Name-only discovery still uses the separate web path and retains its known limitations.

## Detection rules

Both adapters require at least one canonical or Open Graph profile URL. Every supplied profile URL must match the requested account. GitHub also requires profile metadata and the visible exact username in the expected profile element. DEV requires a profile heading, site metadata, and a profile title marker. HTTP 200 alone is insufficient. These extraction rules are versioned as `github-html-v2` and `devto-html-v2`.

Structured display names and usernames become observed fields. Biography and page title remain metadata excluded from PES. Subject-bound relationships retain literal source quotes and periods; historical employment, public office, education, membership and birthplace remain distinct. Only one unambiguous deterministic present-tense or undated profile-headline relationship can fill an inferred summary. Optional model proposals never automatically overwrite summary fields. See [EXTRACTION.md](EXTRACTION.md) for replay, configuration and limitations. Identity confirmation remains an explicit operator decision. Matching usernames on two sites do not automatically merge identities.

Each request respects the configured timeout and session budget. Direct mode follows redirects only when the host and account path still match, allowing case and trailing-slash normalization. Login redirects, different accounts, query-bearing destinations, and HTTPS downgrades are rejected. There is a maximum of five requests including redirects, and every hop consumes budget. Explicit URL mode also permits redirects to other validated public destinations. There are no challenge-solving or authentication steps in the direct adapter.

## Collection receipts

Every selected adapter produces a receipt containing its URL, rule version, timestamp, status, and reason. Successful requests preserve the final fetched URL. HTTP 200 response bodies receive a SHA-256 digest and byte count, including bodies rejected by the parser. Non-200 bodies are not retained or hashed. Successful evidence references the matching response digest and rule.

Receipts distinguish SUCCESS, EMPTY (HTTP 404), BLOCKED, FAILED, and NOT_CHECKED. A 404 describes the requested URL only. A challenge, timeout, changed layout, or budget stop does not establish account absence.

Response hashes identify bytes, not authenticity. They are not digital signatures, ownership proofs, or independent verification of profile claims. Raw HTML is not archived by this command. Capture timestamps are request-start times; evidence timestamps are generated when the collection result is assembled.

## Compare observations

Capture two snapshots with the same username, platform selection, clues, and collector configuration. Choose filenames that do not already exist.

```powershell
.\bin\pmiyc.exe search -source direct -username "HaikalSatrio" -platform github -out data/before.json
# Later, collect another snapshot after reviewing or changing your public profile.
.\bin\pmiyc.exe search -source direct -username "HaikalSatrio" -platform github -out data/after.json
.\bin\pmiyc.exe compare -before data/before.json -after data/after.json -out data/changes.json
```

Comparison runs offline. It checks account URLs and extraction rule versions, reports evidence IDs and values, and includes receipts and hashes of the normalized JSON snapshots. The report is deterministic for the same inputs.

Both observations must be successful under the same rule before fields are compared. Fields can be UNCHANGED, CHANGED, NEWLY_OBSERVED, or NOT_OBSERVED. If either collection was blocked, missing, failed, unattempted, or used a different rule, the account is INCOMPARABLE. An older after-snapshot is rejected.

NOT_OBSERVED means the extractor did not observe that field in the newer successful page. It is not proof of deletion. The report does not claim remediation success or calculate a PES reduction. Different response hashes with unchanged extracted values may simply reflect dynamic page content.

## Research positioning

This stage provides evidence-backed collection decisions and comparisons that preserve uncertainty about access and extraction. These are implemented capabilities, not a claim of novelty over other OSINT tools or readiness for conference submission. Benchmarking, false-positive measurement, broader platform coverage, and a reproducible offline demonstration remain future validation work.

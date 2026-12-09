# Architecture

The core uses Go; HTML ingestion uses the version-pinned golang.org/x/net/html parser. The CLI is an adapter; domain, evidence, identity, scoring, and storage packages can be called by a future local GUI service.

## Pipeline

Search clues now include an exact public email, up to four organization hints, and opt-in traversal of public account self-links. Clues persist in the search session but do not become observed profile evidence. Linked candidates retain their origin URL and published-link evidence in review cards; they remain separate identities requiring operator review. CAPTCHA/login/consent barriers produce blocked-source diagnostics rather than profile facts. See [public account discovery](PUBLIC-ACCOUNT-DISCOVERY.md) for semantics, supported routes, budgets, and validation limits.

1. Decode a single JSON document, rejecting unknown fields.
2. Validate schema version, candidates, facts, provenance, and coverage. Recorded times cannot lie in the future, source URLs cannot carry credentials, and inference quotes must come from the supporting evidence. See [the provenance checks](VALIDATION.md#evidence-provenance-checks-4-december-2026).
3. Normalize whitespace and fact categories. Merge identical observed claims within a candidate, retaining source records and original IDs as aliases.
4. Resolve candidate states under the selected policy.
5. Exclude unaccepted identities, non-observed facts, zero-confidence facts, and conflicting workplace or role claims.
6. Compute the PES 1.0 draft metrics (CC, IL, PC, AL, SR), its 0.0–10.0 score and vector, and scenario prerequisites; the legacy five-dimension formula stays available for old policies. After a Deep Search over a confirmed profile, a local-model curation pass reads every text-bearing source of each confirmed candidate — the posts it collected (Instagram, Bluesky, Reddit, DEV) and the collected page text, snippets and descriptions — and keeps only the details a scammer could use (people close to the subject with their relation, plans, routines, places, groups), each grounded to a quoting source. Those details feed the follow-up web search, the derived clues, the report and the scenario narrator. The curation runs on a separate, usually smaller model (`-curate-model`), falling back to the narrator's model when unset.
7. Produce a report, or abstain from aggregate scoring if coverage or evidence is insufficient.

Evidence status and identity state are independent. Confirming a candidate does not promote inferred facts into observed facts. Explicit identity contradictions remain in REVIEW even after CONFIRM. Resolve contradictory input evidence in a new project snapshot before accepting the linkage.

## Storage decision

Version 1 uses local JSON snapshots rather than SQLite. This keeps the first engine dependency-free and its input/output inspectable. Files carry schema versions. A future storage adapter can migrate snapshots into a database without changing scoring rules.

JSON snapshots and graph DOT exports use a temporary file, sync, and a hard link to publish without overwriting. Filesystems without hard-link support return an error. Temporary files are removed. Publication is atomic per file, not across a JSON/DOT pair; a failure of the second export can leave the first export in place. The implementation does not promise power-loss durability of directory metadata or encryption at rest.

Review creates a new snapshot. There is no authenticated multi-user audit trail yet. Reports record engine/schema versions and SHA-256 hashes of canonical normalized input JSON and policy JSON. Keep source snapshots and policy files together with reports for reproducibility. Source documents themselves are not downloaded or archived.

## Current limitations

Manual datasets retain their supplied identity annotations. GitHub collection adds exact normalized name, username, company, and location comparisons under a configurable experimental policy. Collected candidates always require operator review. Names alone are weak matching evidence.

Search orchestration runs `relations-v13`, described in [EXTRACTION.md](EXTRACTION.md). Structured Person metadata and subject-bound prose produce typed relationships with literal quotes, evidence IDs and periods. Bounded Instagram and LinkedIn profile rules can retain separate title and body evidence for attribution. Unknown-period support no longer contradicts a matching present-tense claim. Unknown-only values retain their temporal label. Multiple roles appear as separate claims, with a joined display summary, without asserting concurrent employment. Historical positions remain in claim lists. Conflicting employers do not populate a single inferred company. The old field extractors remain as evaluation baselines.

Interactive identity review records a complete candidate decision set, time, and reason. Multiple confirmed profiles require explicit association in this record; observations and relationship review states remain unchanged. Replay preserves this history. This is operator association, not automatic cross-source entity resolution. See [IDENTITY-REVIEW.md](IDENTITY-REVIEW.md).

The `profile` command builds a read-only report from explicitly confirmed candidates. Equivalent relationship claims share a display group while retaining each source, subject, quote, period, and review decision. Unaccepted model proposals remain separate. Observed names are not replaced with the search input. Employer alternatives and period questions are flagged without selecting a current employer. This report does not change PES inputs. See [PROFILE-SUMMARY.md](PROFILE-SUMMARY.md).

Optional local Ollama extraction uses a bounded JSON Schema request with the actual subject and evidence IDs enumerated. Literal grounding and candidate ownership are validated. Deterministic corrections and proposal rejection reasons are recorded separately. Traces include prompt hashes, runtime options and the locally reported model digest when available. Model proposals remain unverified and do not automatically populate summaries or scoring. Operator ACCEPT makes a proposal eligible for summary projection; REJECT excludes it and PENDING resets the decision. Review history survives replay through stable relationship keys. Review does not promote identity or PES eligibility. Relationship role values and quotes remain in the source language for audit; inferred summary role values use the canonical English mapping, and company proper nouns are not translated.

The model receives up to 24 exact passages of at most 1000 characters, within a 12000-character total. Short passage IDs are mapped to original evidence IDs after generation; quotations come from the selected source span, not model-generated text. Traces retain the passage mapping. Selection deduplicates text and reaches later full-name mentions in long observations. Company/role extraction remains separate from web discovery, so rules and model comparisons replay identical saved observations.

Divergent observed workplace and role values remain excluded from scoring. Inferred relationships retain separate sources and year precision without synthesizing new role/employer pairs. Distinct candidate profiles are not merged across platforms; cross-profile identity resolution and temporal reconciliation remain future work.

Collectors support public GitHub/Bluesky/Reddit/DEV profiles and post timelines via public APIs, explicit page metadata, and search providers. Instagram has its own reader; Bluesky, Reddit and DEV use their public post APIs to emit `{platform}_post` evidence in the same shape; Threads, X and Facebook have no login-free public post API, so they are reported as `BLOCKED` rather than scraping behind a login wall or solving a CAPTCHA. Google browser mode uses an isolated local browser profile and counts navigations rather than all subrequests. Collection and search orchestration live in separate packages and can be called by a future GUI. Session snapshots preserve clues, budgets, events, and source scope. No message delivery occurs. Model inference is opt-in and local. See COLLECTORS.md and WEB_AND_SOCIAL.md for capabilities and limitations.

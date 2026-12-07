# Confirming profiles and source claims

`challenge` shows each candidate's name, URL, employment or education claims, quotes and sources. The question is which profile the user means. Choosing a profile does not verify the employment or periods in the source.

```powershell
.\bin\pmiyc.exe enrich -input data/results.json -out data/results-enriched.json
.\bin\pmiyc.exe challenge -input data/results-enriched.json -out data/results-reviewed.json
```

- Enter profile numbers separated by commas to link one or more profiles to the target. The other profiles become `UNSURE`.
- `none` rejects all candidates; `unsure` marks all candidates as not certain.
- Enter the reason for the decision. `q` at selection, or interrupted input, cancels without saving partial results.
- Candidates with contradicting clues cannot be confirmed. Fix the clues and run a new search.

For automation, use `-select "1,2" -reason "Reason based on the operator's check"` after inspecting the cards of the same snapshot. Numbers follow candidate order in the snapshot. Use a candidate ID with the `review` command to change a single decision; `review ... -decision CONFIRM` still selects one main candidate and returns other confirmations to `PENDING`.

A new search can ask about identity right away:

```powershell
.\bin\pmiyc.exe search -source web -name "Name searched" -account "github:handle" -interactive -out data/search.json
```

The collection snapshot is saved first. Decisions are saved to `data/search-reviewed.json`. Output must not overwrite a file. `next -input ...` only shows questions without asking for answers.

## Extraction without Ollama

A one-word name in an Instagram profile title is accepted if the handle matches the profile URL. A LinkedIn title can supply an observed name. Posts and reels are not treated as the bio owner's profile.

`profile-binding-v1` links the profile title with a bio or headline fragment that satisfies a limited pattern. `subject_evidence_id` and `subject_quote` store the name evidence; `evidence_id` and `quote` store the relationship evidence. The validator checks both on the same candidate. Quotes are not combined into an artificial sentence. A truncated headline does not produce a dangling job title. Company stays empty if only a profession is supported.

Replaying the Nadia snapshot on 25 October 2026, without Ollama, produced:

| Source | Observed name | Role | Company |
| --- | --- | --- | --- |
| Instagram profile | Nadia | Cyber Security Lecturer | Empty |
| LinkedIn profile result | Nadia Nadia | Deputy Head of Cyber Security Program | Bina Nusantara University |

Both relationships are `UNVERIFIED`, with period `headline`, and both identities stay `PENDING`. This is the result of processing a saved snapshot, not verification of current employment or a new web fetch. A source post that mentions another campus is not turned into an employer. This is a regression on a known case, not an independent accuracy benchmark.

## Storage and limits

`identity_reviews` stores the time, reason and full decision for every candidate. Several profiles can only be confirmed within a search session with a consistent explicit record. Original sources, quotes and relationship decisions are kept. `enrich` preserves the history; a new collection forms new candidates that need review again.

Company and role in a snapshot remain per-profile summaries. After confirmation, `challenge` shows a [combined summary](PROFILE-SUMMARY.md) that can be read again with `profile -input ...`. The summary keeps the origin and period of each claim, name variants, and items that need review. Profile names, profile links and unverified relationships do not enter PES just because an identity is confirmed. Ollama proposals still need `review-relation` to join the source claims; proposals still pending are shown separately.

Bio patterns do not yet cover every language, format or way of mentioning work. Closed sources, failed pages and incomplete text still limit results. The next stage is an independent evaluation corpus to measure misattribution, extraction completeness and abstention accuracy before extending the integration or graph interface.

## Shortened profile names

Search can keep an Instagram or LinkedIn profile whose title contains at least two name words in the same order as the input, with no extra name words. For example, the input `Raka Aditya Pranata` can find `Raka Aditya`, but the partial rule does not accept `Muhammad Raka Aditya Wibowo`. An explicit handle must still match. The candidate is marked as a partial name match, stays `PENDING`, and gets no confirmation or confidence increase from this rule.

For names of three or more words, SearXNG tries the full query, a LinkedIn-only full query when no platform is set, and the first two words LinkedIn-only. Variants are still limited by budget. Giving an account does not remove the cross-platform name search. LinkedIn directories and Facebook name lists are not treated as individual profiles.

Different snippets for the same URL are kept with their own evidence IDs and query sources, limited to eight values per observation type. Identical values are deduplicated. A `Pendidikan:` or `Education:` label in a profile snippet that matches the pattern can produce an education relationship with a separate quote. An experience label is not automatically treated as an employer.

A live test on 25 October 2026 with the full input `Haikal Satrio Dewandaru` produced one LinkedIn candidate named `Haikal Satrio`, role `Undergraduate Cyber Security Student` and education `BINUS University`, without Ollama. Company stayed empty. Six of twenty requests were used. Fetching the LinkedIn page failed with HTTP 999, so the evidence comes from index snippets and proves neither identity nor current education status. This is a regression on a known case, not a general accuracy measure.

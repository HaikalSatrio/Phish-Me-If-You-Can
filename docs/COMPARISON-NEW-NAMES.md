# Rules versus Ollama on new names

Test date: 24 October 2026. The names Katie Moussouris, Meredith Whittaker and Enda Nasution were not found by a text search of local snapshots before this test. They were chosen to cover English biographies, positions at a nonprofit and an Indonesian profile. The sample is small and used for diagnosis and development, not as an independent benchmark or general accuracy measurement.

## Method

Each name was searched once using `search -source web`, the existing free configuration and a limit of five candidates. All three produced status PARTIAL with five candidates each; observation counts were 25, 26 and 27. The same collection snapshots were then processed by rules and Qwen on the version before the change (`0a1375d`, `relations-v3`) and after it (`relations-v4`). No search was repeated to improve the comparison. OBSERVED observation hashes matched on every replay.

The model used was local `qwen2.5:7b`, digest `845dbda0ea48ed749caafd9e6037047aa19acfcfd82e704d7ca97d631a0b697e`, temperature 0, num_ctx 8192, num_predict 3072, with a limit of five generations per snapshot. Raw responses and source passage mappings were saved for inspection.

## Fields shown without Ollama

The numbers are candidates with a filled field out of five per name. This measures how often fields are filled, not precision. All values remain unverified source claims.

| Name | Company before | Company after | Role before | Role after |
| --- | ---: | ---: | ---: | ---: |
| Katie Moussouris | 1, wrong | 4 | 4 | 5 |
| Meredith Whittaker | 0 | 2 | 1 | 2 |
| Enda Nasution | 0 | 0 | 0 | 2 |

The wrong company `vulnerability disclosure` was removed. The founder/CEO form is now separated from Luta Security, including on the [official company page](https://www.lutasecurity.com/founder-ceo). The Chief Policy Officer role was separated from HackerOne in the [Black Hat USA 2015](https://blackhat.com/us-15/speakers/Katie-Moussouris.html) snippet. That page is an old source; present-tense statements in it do not prove current employment.

The Meredith snapshot now yields president/Signal Foundation from the biography introduction and President/Signal from the possessive form. A [Burda announcement](https://www.burda.com/en/news/meredith-whittaker-joins-burdas-board-directors/) also mentions the role at Signal. For Enda, the writer profession in the biography introduction and Digital Activist, Co-Founder and Strategic Communication Advisor & Startup Mentor in the headline appear separately. Company stays empty because the list of organizations in the headline has not been reconciled into individual companies.

One search result is Sorie Enda Nasution. Its biography introduction names a longer name and must not be used as an Enda Nasution relationship. The model once proposed a position from that page; the v4 validator rejected it with `SUBJECT_NAME_CONFLICT`, regardless of whether the proposed year was valid.

## Ollama's contribution

| Name | Proposals passed before | Rejected before | Passed after | Rejected after |
| --- | ---: | ---: | ---: | ---: |
| Katie Moussouris | 1 | 15 | 5 | 1 |
| Meredith Whittaker | 2 | 11 | 4 | 3 |
| Enda Nasution | 0 | 3 | 4 | 2 |
| Total | 3 | 29 | 13 | 6 |

Passed means it passed source and structure checks. It is not the number of true or new facts: some proposals repeat rules results, differ only in capitalization, or take one part of a combined title. After pipeline deduplication there were six additional model rows compared with the rules replay. Examples are the President of Signal claim in a speaker profile snippet and the label Tokoh Blogger Indonesia in an embassy transcript. The model also kept `Suvarna.ID & HiPajak` as a single organization value; the operator must check how to read that list before accepting the relationship.

Summary field counts in hybrid mode equal rules until model relationships are accepted through `review-relation`. Confirming a candidate identity does not accept model relationships. Operator acceptance also does not make a source claim true or PES-eligible.

Total recorded generation time across 15 candidates fell from 135.929 seconds to 32.967 seconds in this single pass. Model input and the way quotes are produced changed, so the figure does not guarantee a speedup on other loads. No repetition was done to measure runtime variance or control for model warm-up.

## Changes tested

- Rules handle the preposition `for`, positions `of` an organization, possessive forms, headlines with commas, the organization-title-name pattern, and biography introductions with birth dates.
- Field phrases after `in` do not directly become employers; institutions with clear markers are still supported.
- Input passages keep source text, remove duplicates, bound context and reach later name mentions in long observations.
- The model picks short passage IDs; the application attaches the quote from the original source instead of the model rewriting it.
- The validator rejects longer personal names in biography introductions and collective bodies used as individual titles. Period and relationship type corrections still need source support.

`go test ./...`, `go vet ./...` and the Windows build passed. The earlier 13-case regression corpus was also run on the real Qwen: the ten expected relationships were kept and the four negative cases produced none. This is a known corpus, not evidence of generalization.

## Artifacts and reproduction

Local artifacts are in the ignored `data/new-name-comparison-20261024/`:

- `*-before-rules.json`: initial collection results.
- `*-before-hybrid.json`: Qwen before the change.
- `*-final-rules.json` and `*-final-hybrid.json`: replays after the change.
- `comparison.json`: field filling, proposal counts, durations and observation and input hashes.
- `regression-v4.json`: regression corpus output with the real model.

Example replay using the identical snapshot:

```powershell
.\bin\pmiyc.exe enrich -input data/new-name-comparison-20261024/katie-before-rules.json -out data/katie-rules-replay.json
.\bin\pmiyc.exe enrich -input data/new-name-comparison-20261024/katie-before-rules.json -out data/katie-hybrid-replay.json -model qwen2.5:7b -debug-extraction
```

This test shows rules problems that can be fixed and an increase in model proposals that can be checked. Independent judgment is still needed on person attribution, periods that actually apply, conflicts between sources, lists of several organizations and profiles with thin evidence. No Black Hat Arsenal readiness is claimed from this sample.

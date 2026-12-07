# Summary after identity confirmation

`challenge` shows a combined summary right after decisions are saved. To read it again or export the report:

```powershell
.\bin\pmiyc.exe profile -input data/results-reviewed.json -out data/profile-report.json
```

The report uses only candidates with a `CONFIRM` decision. `UNSURE`, `PENDING` and `REJECT` candidates are recorded as excluded profiles and contribute no claims to the summary. Without a confirmed profile, the command shows `IDENTITY_REVIEW_REQUIRED`. The user still has to decide whether those profiles belong to the intended person.

The searched name is presented separately from names observed in sources. Structured profile fields such as workplace, role, website and location are still shown with provenance. Employment, education, profession and other relationships are grouped separately. Identical claims can have several references, but the number of sources is not treated as independent proof or a confidence increase.

`public_names` shows relationships between stage names and public names from confirmed candidates, with quote and source. This is separate from `observed_names` on a profile and does not automatically pick one legal name. Different names for the same alias produce `PUBLIC_NAME_VARIANTS`. See [public name extraction](PUBLIC-NAMES.md).

Every claim keeps the origin candidate, the written subject, relationship ID, method, review decision, literal quote, source and period. Profile title evidence and content evidence are shown separately when attribution needs both. Rejected relationships are not used; their IDs are still recorded. Ollama proposals not yet accepted are in `pending_relations`; after `review-relation ... -decision ACCEPT`, a proposal can join the group of source claims. It remains unverified.

The report flags several employers named in headlines or present-tense claims, and employers that appear in both historical claims and present-tense or headline claims. These flags ask for a period check. A person can work in several places or return to a former employer; the report does not pick one or state that sources definitely contradict each other.

The report is a derived result for reading, not an input snapshot for `search`, `challenge` or `enrich`. Use the original reviewed snapshot to continue the process. The command makes no network requests, re-extraction, decision changes or PES computation.

## A repeatable fictional demo

All names, institutions, accounts and observations in this fixture are synthetic demonstration data. The URLs are not fetched from the network.

```powershell
.\bin\pmiyc.exe enrich -input fixtures/profile-review-demo.json -out data/demo-enriched.json
.\bin\pmiyc.exe challenge -input data/demo-enriched.json -select "1,2" -reason "Two profiles of the same fictional demo subject" -out data/demo-reviewed.json
.\bin\pmiyc.exe profile -input data/demo-reviewed.json -out data/demo-profile.json
```

The summary keeps the name variants `Lila` and `Lila Utami`, the profession on Instagram, the job at Cedar University and the education at Harbor University. The fixture tests the application flow, not success in finding real profiles. Output does not overwrite existing files.

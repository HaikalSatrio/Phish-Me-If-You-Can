# Relationship extraction with evidence

Version `relations-v13` keeps question marks when processing explicit statement patterns, so a question such as `Mira Chen studies Computer Science at Harbor University?` does not become an education claim. A statement that follows a question can still be extracted. This corrects sentence splitting; it does not extend extraction ability. See the [implementation repair notes](archive/EXISTING-REPAIRS-2026-11-28.md).

Search now runs `relations-v13`. The old company/role extractor remains available as a test baseline but no longer fills search results. A name mentioned on a page is not enough to link every organization on that page to that person.

Version v12 added explicit study patterns such as `studies Computer Science at Harbor University` and `kuliah Teknik Informatika di Universitas Cendana`. The subject must start the clause, the institution must be named literally, and majors are limited to the supported pattern list. Research statements such as `studies the effects of pollution` are not treated as education. Results stay `UNVERIFIED`, use source quotes, and become neither an employer nor observed evidence for PES. Language forms and majors outside the patterns can still be missed. See [algorithm progress and evaluation limits](archive/ALGORITHM-PROGRESS-2026-11-28.md).

A two adjacent sentence pattern supports `Mira Chen joined Pine Labs. She works there as Researcher.` and the form `bergabung di ... . Ia bekerja di sana sebagai ...`. The full name must start the paragraph, and both sentences must come from the same document and paragraph, with no other person or ambiguous clause between them. The quote keeps both original sentences; this is still an unverified relationship proposal, not general pronoun resolution. The period in the employment sentence is judged separately from the joining time.

Version v8 rejects model proposals that attribute a relative's or friend's explicit profession to the subject, and education proposals that use a role title as the institution. The change came from a [benchmark on identical input](BENCHMARK-BASELINE.md); these rules do not yet cover every form of natural language attribution.

The `profile-binding-v1` pattern supports separate evidence from the title and the bio or headline of an Instagram or LinkedIn profile. A one-word name is accepted in a matching profile format. The name is stored in `subject_quote` with `subject_evidence_id`; the relationship still uses its own literal quote and `evidence_id`. Both must come from the same candidate and pass profile pattern validation. This does not loosen grounding for Ollama proposals. A truncated headline is not used to fill an incomplete job title. See [profile confirmation and extraction limits](IDENTITY-REVIEW.md).

The company field remains active. New snapshots store `company_status`, and the CLI explains an empty company: `no_employment_claim` means there is no qualifying employment relationship yet, `pending_review` means there is a model employment proposal the operator has not decided on, `historical_only` means only history, `non_current_claims` means only claims with other periods, `ambiguous` means several organizations, and `period_conflict` means periods disagree. A filled company has status `available`; that status does not verify the claim. A domain name or an organization that merely appears on a page does not automatically become a company. Run `enrich` to compute the status on old snapshots.

Version 6 restricts words such as `Executive` and `Chief` so publisher names do not become job titles, and separates task descriptions such as `working on ...` from employer names. First-person bios are supported in a limited way: the page title must equal the full name, the text must open with that name and an `I'm`/`I am` statement, and then have an explicit employer clause. Interview narratives, fiction and other subjects are rejected. The quote still comes from the same text and the period is read from the relevant employment clause. Short context supporting this relationship is prioritized for Ollama, but the model can still pick the wrong quote or invent a date. `present_assertion` means the source uses present tense, not verification of current employment. See [version 6 validation and cross-platform accounts](COMPARISON-ACCOUNT-QUALITY.md).

The pipeline stores employment (`employment`), public office (`public_office`), profession (`occupation`), education (`education`), membership (`membership`) and birthplace (`birthplace`) relationships. Every relationship has a subject, literal quote, source observation ID, method, period if written, and status `UNVERIFIED`. URL, observation time and response hash are available through the referenced observation.

The summary uses deterministic relationships or proposals the operator has accepted. `present_assertion` means the source uses present tense, not a guarantee that the position still applies. `headline` means a profile title or description without a period. If only metadata with an `unknown` period is available, the value can be shown with that label; unknown evidence that supports the same value no longer removes the summary. Existing structured profile fields are kept.

Multiple roles are shown separated by semicolons and marked `multiple_claims`. This is a list of claims, not certainty of concurrent jobs. `role_claims` and `company_claims` store the type, period and relationship references of each, including history. Different companies stay ambiguous in the single company field. Historical periods do not fill the current employment field; a historical claim and a present claim for the same value are still marked as a conflict that needs checking. The role summary uses a canonical English mapping; relationship values and quotes stay in the source language. No new role/company pairs are formed from the claim list.

Labels such as `Head of Cyber Security Program` and `Head of Cybersecurity` are stored as `occupation` with the full role, not a company. In contrast, `CEO of Tesla` becomes `employment` with role `CEO` and organization `Tesla`; `Treasurer of HIMTI BINUS University` stays `membership`. A headline that is only a skill list such as `Cybersecurity & Web Development` is not treated as a role. A relationship with a historical period does not turn into a headline and does not fill the summary.

Rules also read the forms `Chief Policy Officer for Example Labs`, `Example's President`, `Founder & CEO, Example Labs` and `Example Labs founder and CEO Full Name`. A field word such as `vulnerability disclosure` after `in` does not become a company. The `in` form is used as an organization separator only when it has a clear organization marker. A company name containing Security is not automatically treated as a function when preceded by a title such as CEO or founder. A biography introduction with a birth date in parentheses can produce a profession without making the birth year the employment year. All patterns apply generally, with no special list of person names.

History does not become current employment. For example the quote `Joko Widodo ... Presiden Indonesia ketujuh dari tahun 2014 sampai 2024` produces a historical public office, not a company. A hospital name in a birth story and other people's positions in a cabinet table do not become the subject's company or title. Results depend on the text actually collected, not on general knowledge slipped in silently.

`public-page-v4` keeps paragraph boundaries, table rows, cell separators and profile or article headers. Site banners, navigation and hidden elements are still excluded. `Person` JSON-LD is extracted as a bounded `person_jsonld` observation; `name`, `jobTitle`, `worksFor`, `alumniOf`, `memberOf` and `birthPlace` are separated per person. `@id` references are resolved only from objects on the same page, including separate JSON-LD scripts. Ambiguous IDs are not used, duplicate results are removed, and traversal is bounded. External contexts and references are not fetched. The name must match exactly after whitespace and case normalization. JSON-LD periods stay `unknown`; multiple employers and job titles are not paired by cross product. Free-form tables do not have a general relationship parser yet.

Rules read profile blocks that begin with the full name, including honorifics, followed by an explicit job title line or labeled `Role`/`Company` and `Jabatan`/`Perusahaan` fields. Reading stops at an unrecognized line. An unlabeled organization name is not automatically joined to the title. The quote stays one original span from one observation. Ollama context selection keeps adjacent profile fields on long pages. A lowercase one-word brand name can be accepted in an explicit employer clause; an explanatory sentence after a comma is no longer part of the title and does not replace an employer already named. See the [profile validation results](COMPARISON-PROFILE-QUALITY.md).

## Reprocessing old snapshots without searching again

```powershell
.\bin\pmiyc.exe enrich -input data/old-results.json -out data/relation-results.json
.\bin\pmiyc.exe candidates -input data/relation-results.json
```

The original input is not changed and output must not overwrite a file. Old inferences are kept with `superseded_by: relations-v8` for audit but no longer form the summary. Reprocessing a snapshot does not recover truncated text or HTML structure that is already lost. Run a new search if you need new observations.

## Optional local LLM

The default mode needs no LLM, Docker, API key or payment. Hybrid mode calls local Ollama through `/api/chat` with a JSON Schema, `stream: false` and temperature 0, following the [Ollama structured outputs documentation](https://docs.ollama.com/capabilities/structured-outputs).

Install [Ollama](https://ollama.com/download) and a local model of your choice. The example configuration uses [Qwen2.5 7B](https://ollama.com/library/qwen2.5:7b); it is a compatibility example, not a model proven best for the project corpus. Downloading a model uses network and disk space; inference afterwards runs locally.

```powershell
ollama pull qwen2.5:7b
# Run if the Ollama service is not active yet:
ollama serve
```

In another terminal, once the service is ready:

```powershell
.\bin\pmiyc.exe enrich -input data/old-results.json -out data/hybrid-results.json -model qwen2.5:7b
# Or a new collection with extraction:
.\bin\pmiyc.exe search -source web -name "Joko Widodo" -config configs/collector-local-llm.json
```

Replace `-model` or `extraction.model` with an installed model. No model is downloaded automatically. The endpoint accepts only a loopback HTTP origin; proxies and redirects are disabled. SearXNG and Ollama are separate services. An Ollama failure produces a FAILED diagnostic for the model stage and keeps the rules results; successful scraping does not mean the model stage succeeded.

Under `serve`, Deep Search from a confirmed profile uses two different local models: the report narrator (`-model`) and a **curation model** (`-curate-model`) that reads every text source of confirmed candidates (Instagram, Bluesky, Reddit and DEV posts plus collected page text, snippets and descriptions) and keeps only details a scammer could use (close people and their relationship, plans, routines, places, groups). Every proposal must copy its value and quote from the source, or it is discarded. If `-curate-model` is not set, the narrator model is the fallback; a small model is enough because every proposal is checked against the source text. Curation runs before and after the follow-up web search, so the name of a boss or close friend read from a page can become a search topic.

Each candidate sends at most one context of up to 12,000 characters containing at most 24 source passages of at most 1,000 characters each. Passages keep the exact source text, remove duplicates, and pick up later mentions of the name in long observations. Page descriptions and snippets are prioritized over long text. One follow-on sentence with a pronoun can be included, but its semantic attribution still needs checking. The default is at most five local generation requests of 90 seconds each; response at most 256 KiB, 12 proposals and 3,072 output tokens. Search session limits still apply. `enrich` provides `-timeout`, `-max-requests` and `-ollama-url`. Every generation also tries to read local `/api/tags` metadata with a three-second limit inside the same deadline; this is not counted as a generation request.

The model picks a short passage ID such as `s1` through `evidence_id` in its internal response. The application maps it back to the original observation ID and attaches the passage text as the quote. The model may not produce a `quote` field. The full mapping is stored in `extraction[].passages`; `input_sha256` refers to the passage input actually sent. If rules can prove the same relationship, the quote is narrowed to that relationship span with a correction note. This avoids invented quotes and mistyped long IDs, but does not guarantee that every field or interpretation by the model is right.

`extraction` stores input, output and prompt hashes, runtime options, weight digest when available, duration, and the reason for each rejected proposal. Model status distinguishes `EMPTY`, `REJECTED_ALL`, `PARTIAL`, `SUCCESS`, `FAILED` and `SKIPPED`. Service failures have an `error_code`; proposal rejections have `rejections[].code`, detail and the original proposal. `accepted` means it passed the validator, not that the operator accepted it or that it is proven true. Corrections with deterministic support are recorded in `adjustments`, including separating relationship types, public office titles, functions duplicated as organizations, and verbs wrongly used as roles. No new years are invented to complete a proposal.

Add `-debug-extraction` to `enrich`, or `extraction.save_raw_response: true` in the configuration, to store size-limited raw responses locally. Raw responses are not stored by default. Quote information and rejected proposals are recorded without that flag.

The quote must really exist in an observation owned by the candidate; subject, organization, title and year must be literally supported by the quote. Responses that are broken, truncated, excessive or use another passage ID are rejected. The JSON Schema restricts subjects and passage IDs to the actual input. The validator rejects biography introductions that clearly name a longer person name, collective bodies used as an individual's title, and periods without source support. This name check is limited to introduction patterns, not general identity resolution. Instructions inside a page are treated as data. Literal validation does not prove a semantic relationship: a quote can mention several people. Model proposals therefore stay visible as `ollama/relations-v8`, need relationship checking, and do not automatically fill the summary or PES. Confirming a candidate identity also does not verify the relationship.

To compare modes fairly, collect once and process the same snapshot:

```powershell
.\bin\pmiyc.exe search -source web -name "Full Name" -out data/comparison-input.json
.\bin\pmiyc.exe enrich -input data/comparison-input.json -out data/comparison-rules.json
.\bin\pmiyc.exe enrich -input data/comparison-input.json -out data/comparison-hybrid.json -model qwen2.5:7b -debug-extraction
```

Ollama does not widen web search coverage in this flow. Inspect `relations` and `extraction` for the model's contribution; the company/role summary keeps following rules until model relationships are reviewed. See the [new name comparison results](COMPARISON-NEW-NAMES.md).

## Reviewing relationships

See IDs, quotes, method and review status with `candidates`, then create a decision snapshot:

```powershell
.\bin\pmiyc.exe candidates -input data/hybrid-results.json
.\bin\pmiyc.exe review-relation -input data/hybrid-results.json -out data/reviewed-results.json -relation "ID_FROM_OUTPUT" -decision ACCEPT -reason "The source quote states this relationship explicitly"
```

`ACCEPT` makes a model proposal eligible for the summary according to period and conflict rules. `REJECT` excludes the relationship from the summary. `PENDING` revokes an earlier decision; model proposals need review again, while rules relationships follow their default. Decision history, time and reason are kept. A relationship ID is stable for the same candidate, document, subject, type, value and period tuple, so decisions survive when `enrich` runs again. The input source is not changed. This review does not change identity, the `UNVERIFIED` status or PES eligibility.

## Limits and evaluation

Version `relations-v11` handles citation markers in biography openings, nested parentheses, and clause and period boundaries for professions. Interface labels such as `Player profile` and verbs such as `plays as` are not treated as jobs. A description after `known for` does not become a company, and education proposals need a study or qualification statement. `article-binding-v1` can use the title and opening of the same Wikipedia article for a name with extra components; both quote references are stored and rechecked. It does not merge profiles, infer arbitrary aliases or verify legal names. See the [200 international name evaluation](archive/MATRIX-RESULTS-2026-10-26.md).

Education is available as `candidates[].education_claims` with relationship and period references. Company remains specific to employment relationships. Names observed on a candidate's page become extraction subjects before the search name, so a first-name input can be enriched from a full name that really appears in the source. Claims from other candidates are not moved to the starting account. See the [iterative research flow](ITERATIVE-RESEARCH.md).

- Prose rules mainly cover Indonesian and English. Less guessing means more abstention; some profile titles that used to produce fields are now only stored as observations.
- Aliases or typos such as `Jokowi dodo` do not automatically become `Joko Widodo`. An alias written in a biography helps parse the canonical name, not merge identities across pages.
- The parser recognizes years, ISO dates and full English or Indonesian dates, but stored periods keep year precision. End years up to the evaluation year are conservatively treated as historical; status within a month or day is not fully modeled.
- Sources can be wrong, outdated or contradictory. Candidates from different URLs are not merged automatically, and cross-candidate conflicts are not reconciled.
- `go test ./internal/extract -run TestRelationshipChallenge -v` compares attribution cases against the old baseline. This is a regression corpus known at implementation time, not an accuracy measurement on independent data.
- `TestRelationRegressionEvaluation` measures company, role, relationship tuples, abstention, period and subject errors, and duration on the same regression corpus for rules and the optional local model. See [VALIDATION.md](VALIDATION.md) for commands and results. An independent corpus is still needed to judge generalization. This implementation does not claim Black Hat Arsenal readiness.

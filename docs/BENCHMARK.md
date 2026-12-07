# Candidate and extraction evaluation

The `benchmark` command runs the candidate filter and enrichment on frozen observations. Rules and hybrid modes receive identical input; each case's input hash is stored so the comparison can be checked. This command does no web search or identity confirmation. Ollama is called only through the configured loopback origin.

```powershell
.\bin\pmiyc.exe benchmark -out data/benchmark-rules.json
.\bin\pmiyc.exe benchmark -model qwen2.5:7b -timeout 30 -deadline 600 -out data/benchmark-hybrid.json
```

The model must already be installed and the Ollama server running. The command does not download models. `-timeout` limits each model request and `-deadline` limits the whole run. Cancellation produces a partial report and a nonzero exit. A failed or skipped model is still recorded; successful rules are not treated as evidence that the model succeeded. Output files are not overwritten.

## Corpus and labels

The default corpus is `fixtures/benchmark-exploratory-v1.json`, with 24 new synthetic cases frozen before the first baseline. Cases cover single names, shortened names, people with the same name, directories, minimal text, negation, a relative's job, truncated titles, historical periods, education, Indonesian and pronoun narratives.

This corpus was not labeled by independent judges. Some patterns resemble existing regression cases. Once results have been inspected and used for fixes, the corpus becomes a regression set. Its numbers do not measure accuracy on new people on the internet or Black Hat Arsenal readiness.

Each case has a `name`, a `category` and a list of `results`. Each result has a URL, title, snippet, optional additional documents, a `keep` label and an `expected` array. An empty array means no claim is supported within the scope of the evaluation; a missing array is rejected. `keep` judges suitability as a review candidate, not whether the profile certainly belongs to the target. Two people with the same name can both be worth showing. Claims and values are labeled per candidate so relationships between people do not mix.

`expected` holds subject, kind, role, organization, temporal and years when stated. Educational institutions go only into `education`; employers only into `employment`. Labels follow the information in the document, not outside knowledge. Copy the corpus to a new version to fix annotations and document why; do not change labels just to raise scores.

## Reading the report

- `candidate_filter`: TP/FP/FN for suitability of the provided index results. It does not measure search engine recall, ranking, request budget or provider availability.
- `metrics.rules` and `metrics.hybrid`: counts of matching, extra and missed claims, with precision and recall. Identical claims count once. Subject, candidate, type, value and period must match; other still-supported forms can count as mismatches.
- Role, company and education metrics are computed separately. An empty denominator gives `null`, not 100%.
- `correct_abstentions`: negative cases that completed without claims. A failed or cancelled pipeline does not count as a correct abstention. Empty positive cases are recorded separately.
- `model_status_counts`: distinguishes SUCCESS, EMPTY, PARTIAL, REJECTED_ALL, FAILED and SKIPPED. `model_success` means the response was processed, including empty responses or all proposals rejected; it is not the number of correct predictions.
- `runs`: each case's results, input hash, candidates, evidence, relationships, model trace, missed claims, extra claims and failure categories.
- Metadata stores the corpus and hash, extractor version, build revision, local changes, Go version, model configuration, and model and prompt digests in the trace when available.

Hybrid includes rules plus model proposals that pass grounding. Model proposals stay `UNVERIFIED` and are not yet accepted by the operator. A proposal's score does not mean the product's company or role automatically changes. Identity checks are still needed.

## Toward an independent evaluation

Collect public observations from volunteers or public profiles within the research scope, then have a separate judge label them before machine output is seen. Keep failed source fetches, not only successful searches. Separate development and test sets; run the test set after changes are frozen. To measure live search, add a list of known reference profiles and record provider, query, time, budget and fetch results. The current snapshot evaluation does not provide that measure.

See the [baseline results and first fixes](BENCHMARK-BASELINE.md).

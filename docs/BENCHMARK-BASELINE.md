# Baseline, 25 October 2026

Corpus: 24 synthetic cases, 25 provided index results and 16 labeled relationships. SHA256 of the corpus canonicalized through JSON: `247c342d37d5b4a7096f8856c4860777d20b0e39ab0d95fab6085db435042c0d`. All case input hashes are the same in the baseline and the run after fixes. The corpus and labels were not changed after the first results were seen.

Local model: `qwen2.5:7b`, digest `845dbda0ea48ed749caafd9e6037047aa19acfcfd82e704d7ca97d631a0b697e`, temperature 0, num_ctx 8192, num_predict 3072. Each hybrid run had 21 generation requests, with none FAILED or SKIPPED. Empty responses and responses with every proposal rejected still count as requests. The times below are a single local measurement, not a device performance benchmark.

| Mode | Matching claims | Extra beyond labels | Missed | Strict precision | Strict recall | Matching abstentions | Time |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Rules v7 | 14 | 0 | 2 | 100% | 87.5% | 11/11 | 48 ms |
| Rules + Qwen v7 | 15 | 5 | 1 | 75% | 93.75% | 9/11 | 40,669 ms |
| Rules v8 | 14 | 0 | 2 | 100% | 87.5% | 11/11 | 37 ms |
| Rules + Qwen v8 | 15 | 3 | 1 | 83.33% | 93.75% | 10/11 | 26,729 ms |

Precision and recall use tuple matching on candidate, subject, kind, role, organization, temporal and years. The extra beyond labels count is not the same as the number of factual falsehoods: redundant relationships, field boundary choices and period differences also count. No identity was confirmed automatically. The candidate filter kept the 21 results labeled suitable and rejected the 4 labeled unsuitable; this does not measure success in finding profiles on the web.

## Findings and fixes

1. `relative-profession`: Qwen moved a husband's profession to the bio owner. v8 grounding rejects claims when the proposed role or organization sits in an explicit clause about a relative or friend. Tests cover English, Indonesian and an owner profession different from the relative's.
2. `student-education-label`: Qwen used `Undergraduate Computer Science Student` as the educational institution. v8 grounding rejects institutions that are role or student titles. Education already supported by an institution label is still produced by rules.
3. `narrative-pronoun`: rules missed a relationship in a following sentence with a pronoun. Qwen completed it as labeled. This is a real model contribution on this corpus.
4. `education-in-prose`: Qwen found the right institution but used role `studies Computer Science` and period headline, while the label specifies an empty role and present_assertion. On the education institution metric, hybrid recall reached 2/2; on the full tuple there is still one missed claim and one extra.
5. `shortened-last-name`: Qwen added an occupation redundant with an already correct employment. No new institution or role was invented, but the extra tuple still counts as FP.
6. `truncated-employer`: Qwen took the role visible before a truncated employer. The corpus specifies abstention for truncated headlines; this mismatch shows the need for a separately reviewed annotation policy. The initial label is kept for comparison.

The v8 fix rejects two clear semantic errors. Rejections still carry a diagnosis code and quote; there is no automatic relationship acceptance. The fix is limited to recognized patterns and is not yet general attribution understanding.

## Artifacts and interpretation

- [Full v7 report](../benchmarks/results/2026-10-25-v7.json)
- [Full v8 report](../benchmarks/results/2026-10-25-v8.json)
- [Corpus and labels](../fixtures/benchmark-exploratory-v1.json)
- [How to run it and metric definitions](BENCHMARK.md)

These results support using Ollama as a proposer of relationships to be reviewed. The data is not enough to state that hybrid is more accurate in general. The corpus was made by the implementer, partly uses known patterns, and has now been used for fixes. The next measurement needs separate annotators and real snapshots not used to tune rules or prompts. Do not use these numbers as a claim of OSINT accuracy on the internet.

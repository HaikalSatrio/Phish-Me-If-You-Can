# Stage names, public names and ambiguity

Search and enrichment store `name_claims`: name relationships stated explicitly in public sources, such as sentences with the patterns `known professionally as`, `nama panggung`, `bernama asli` or `whose real name is`. The feature runs without Ollama and without paid APIs. Web search still needs an accessible provider; the default configuration uses a local SearXNG with a public fallback.

```powershell
.\bin\pmiyc.exe search -source web -name "Lorde" -out data/lorde-search.json
.\bin\pmiyc.exe next -input data/lorde-search.json
.\bin\pmiyc.exe challenge -input data/lorde-search.json -out data/lorde-reviewed.json
.\bin\pmiyc.exe profile -input data/lorde-reviewed.json -out data/lorde-profile.json
```

Old snapshots can be reprocessed without web requests:

```powershell
.\bin\pmiyc.exe enrich -input data/old-results.json -out data/name-results.json
```

Every claim carries the alias, public name, origin candidate, evidence ID, literal quote, method and status `UNVERIFIED`. The quote keeps the source text including titles; recognized post-nominal honors such as KBE are separated from the name value. An extracted name does not replace `display_name`, does not become a verified legal identity, and does not raise PES or confirm a candidate.

The extractor uses alternative names to look for employment or profession relationships only inside documents that explicitly connect both names. A name from one page is not automatically attached to another account or page. `Evidence.aliases` still means evidence ID aliases, not a person's aliases.

Different names for the same alias are kept and flagged for review. This can mean different people, a shortened name, a name change or inconsistent sources. For example, results for `Sting` can contain a musician and a wrestler, and `Bono` a musician and a footballer. `next` and `challenge` show the names with their sources. The `profile` report uses only candidates the operator confirmed, and still flags name variants.

A name-only web search without a platform restriction sets aside one candidate slot for a biography search when the budget is at least eight requests and the candidate limit at least three. If the initial results contain no explicit name relationship, the engine adds a biography query. The extra query is still checked against the original input name, uses the same budget and time limit, and is recorded in `search.research`. Snippets with an explicit name relationship are ranked first. A username alone, name similarity or a model's memory is not proof of a real name.

Clearly compound professions can be kept as separate claims. A former stage name does not turn an active profession into historical work. Educational institutions stay separate from employers; a company without employment evidence stays empty.

## Validation, 25–26 October 2026

Live searches were run on 17 queries with the default limits of five candidates and 20 requests. Every run had coverage status `PARTIAL`. Eight additional names were tested beyond three initial examples, then six more before their results were inspected. Findings from both stages were used for fixes, so this collection is now a regression set, not an independent accuracy measurement.

| Query | Name claims in the final replay | Notes |
| --- | --- | --- |
| IShowSpeed | Darren Jason Watkins Jr. | Name and profession read without Ollama |
| PewDiePie | Felix Arvid Ulf Kjellberg | The biography query helped obtain evidence |
| Rich Brian | Brian Imanuel Soewarno | A former alias note no longer makes the profession historical |
| Lady Gaga | Stefani Joanne Angelina Germanotta | Claim from a biography source |
| Bruno Mars | Peter Gene Hernandez; Peter Eugene Hernandez | Source spellings differ, none chosen automatically |
| The Weeknd | Abel Tesfaye | Name not completed with knowledge outside the source |
| Lorde | Ella Marija Lani Yelich-O'Connor | Apostrophe and hyphen preserved |
| MrBeast | Jimmy Donaldson | Source name not changed to a longer version |
| Cak Lontong | Lies Hartono | Supports Indonesian stage name patterns |
| Sting | Gordon Matthew Thomas Sumner; Steve Borden | Musician and wrestler candidates stay separate |
| Banksy | No name claim accepted | No name guess made from the collected results |
| Eminem | Marshall Bruce Mathers III | Name suffix preserved |
| Snoop Dogg | Calvin Cordozar Broadus Jr. | The period in Jr. does not break attribution |
| Doja Cat | Amala Ratna Zandile Dlamini | Name and profession read |
| Bono | Paul David Hewson; Yassine Bounou | Honors separated; two people remain different candidates |
| Agnez Mo | Agnes Monica Muljoto | Claim from a biography source |
| Deddy Corbuzier | Deodatus Andreas Deddy Cahyadi Sundjojo; Deodatus Andreas Deddy Cahyadi Sunjoyo | Source spelling difference preserved |

The table records what sources state, not a certification of a name's truth or account ownership. In the final replay, 16 queries produced at least one name claim and one did not. These numbers are not precision or recall. Index sources and destination pages can also carry the same information and are not counted as independent confirmation.

Automated tests cover synthetic names, Unicode, initials, mononyms, negated claims, rumors, companies and bands, fan pages, similar names, fake quotes, evidence owned by another candidate, two people with the same alias, replay and the review flow. A fuzz test checks that names and quotes remain literal parts of the source, not that the source claim is true.

Public snippets and per-candidate expectations are stored in the [regression fixture](../fixtures/public-name-snapshots-v1.json). These are curated snippets from snapshots, not full page copies. The origin snapshot hash is recorded per case. Expectations judge extraction of source claims and were checked after output was available; there are no independent annotations. Run:

```powershell
go test ./...
go vet ./...
go test ./internal/enrich -run TestLivePublicNameSnapshots -v
go test ./internal/personname -run '^$' -fuzz FuzzNamesRetainLiteralEvidence -fuzztime=20s -parallel=2
```

The old extraction benchmark still gives TP=14, FP=0, FN=2 on 24 synthetic cases, with 11/11 correct abstentions. The two cases still missed are pronoun narratives and education in prose. This change does not solve every form of attribution.

A comparison with Ollama `qwen2.5:7b` on four identical inputs (Bruno Mars, Cak Lontong, Lorde, Rich Brian) kept the same name claims. The model produced extra relationship proposals that still need review; it did not fill names from memory. Measured results are stored in the [validation notes](../benchmarks/results/2026-10-26-public-names.json).

## Remaining limits

Implicit name patterns, unsupported languages, pages that were not retrieved and contradicting sources still need review. Not every profession or employer is found. Without an explicit name or relationship in the collected sources, a field may stay empty. The next evaluation step is independent annotation on new snapshots not used to improve the rules, with measures of retrieval success and misattribution per candidate.

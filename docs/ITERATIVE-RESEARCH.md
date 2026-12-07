# Iterative public research

`search -source web` uses the sources it finds as clues for the next requests. This planner is deterministic and free. Ollama remains optional for extracting relationships from text; the model does not plan searches or control a browser.

```powershell
powershell -File scripts/start-local-search.ps1
.\bin\pmiyc.exe search -source web -name "Haikal" -account "instagram:@haikal_satrio" -account "github:HaikalSatrio" -out data/research.json
.\bin\pmiyc.exe next -input data/research.json
.\bin\pmiyc.exe enrich -input data/research.json -model qwen2.5:7b -out data/research-hybrid.json
```

## Flow

1. Read the given URL or account. Save metadata and text with the response hash.
2. Follow bio links, portfolios, `rel=me`, about pages on the same site, or profile README repositories that are really linked. Bio pages are prioritized over extra social accounts; About navigation on the same site is checked too. Forked repositories and random links do not become education clues.
3. Run an account search on the origin platform. Set aside some requests and one result slot for follow-up research when limits allow.
4. Search for the display name actually observed, then the handle across the web. If the input is only a first name, splitting a handle such as `LailaKartika` or `laila_kartika` can produce the hypothesis `Laila Kartika`.
5. Read result pages and use new names or links for the next step. A hypothesized name is never copied into the observed name field.
6. Extract relationships per page. Show education as `education_claims`, separate from `company_claims`. All claims still need identity and period checks.

A page name is taken from the GitHub display name field, an Instagram profile title that matches the handle, or a single Person object whose name matches the main heading. Other sources can still have an empty name. The observed name becomes the extraction subject for that candidate, so a first-name input does not replace the full name in the source.

A LinkedIn profile title can also supply an observed name. A profile name that is an ordered subset of at least two words of the input can be kept for review, without automatic confirmation. SearXNG search provides full and short name variants for LinkedIn; a given account is still accompanied by a cross-platform name query. Different snippets from several queries for the same URL are stored separately with their provenance. See the [name matching limits](IDENTITY-REVIEW.md).

## Trail and limits

`search.research` stores actions, queries, origin and destination URLs, reasons, status and request counts. `discovery_basis` and `linked_from` explain where a candidate came from. Explicit backlinks to a given account are recorded in `matches` with evidence references. These links do not raise confidence or confirm account ownership.

Follow-up queries are active when there is an account or URL clue and the initial budget is at least eight requests. At most three follow-up queries and four bio link fetches per collection. All requests, including redirects, use the same session budget and deadline. Candidates are still limited by `candidate_limit`; when it is full, research stops. Names and relationships from different URLs are not yet merged into one identity. A service that fails because of network or challenge is not retried for every clue in the same collection; finding nothing for one query does not disable the service.

`next` first asks for a public bio URL if research has not yet produced a name, education, company or role. Identity questions include candidate cards and source quotes. `challenge` or `search -interactive` accepts the user's choice and stores the profile association explicitly; questions do not make automatic decisions. See the [identity confirmation flow](IDENTITY-REVIEW.md).

## Validation

Fixtures test the chain account → website → bio, full name sources, separate education, backlinks, handles as hypotheses, URL cycles, budgets, cancellation, unavailable sources and prevention of claim transfer between people. Fixtures do not measure web accuracy in general.

A live test on 25 October 2026 used the input `Haikal` and the two handles above, without entering the full name from the conversation. SearXNG had been inactive and was started again. Once ready, one collection produced five pages in 16/20 requests: the two starting accounts, two repositories and one profile with a similar name. No full name, campus or job was attributed to the owner of the two accounts. The result shows that additional research runs, but does not yet prove successful identification. Index and source availability change between attempts.

The next limitations are separating the document quota from the candidate quota, name extraction for more bio formats, and evaluating cross-source identity resolution on an independent corpus. This implementation does not yet claim Black Hat Arsenal readiness.

A comparison test with the input `Julia` and `github:jvns` got the display name `Julia Evans` from the GitHub source and followed its public site link. No company, role or education was extracted in that snapshot. The test also revealed the need to prioritize About pages over extra social profiles; that priority was added and covered by a regression test.

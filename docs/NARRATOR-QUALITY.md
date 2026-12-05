# Narrator quality — diagnosis and measured results

Branch: `feat/narrator-quality`

## Verdict on "is the LLM the problem?"

**Partly, but less than it looks.** Swapping the model alone would have changed
almost nothing, because the narrator was never given the material. Two things
were wrong at once: the input was starved, and nothing checked whether the
prose described an attack or narrated a delivered message. Both are fixed here,
and the model swap is now measured rather than assumed.

## Disease 1 — the narrator was blind to provenance

`Generate` set `Account` to `json:"-"`. The intent was to keep raw page titles
out of the prompt. The effect was that the model could not reason about what a
stranger searching the name would plausibly have seen.

Fixed: facts now carry `Where`, the *kind* of page (`Instagram post`,
`LinkedIn post`, `Facebook group post`), derived from the confirmed card URL.
Titles still never reach the model.

One subtlety matters: `Where` is sent to the **ranking** pass but stripped from
the **writer**. Handed provenance, the small model wrote "on his Instagram
profile", which is a platform claim the facts do not support. The ranking pass
only needs it to judge findability; the writer must not be able to name it.

## Disease 2 — the narrator was starved

`NarrationSeeds` reads `r.Attributions`, which is the Shapley player list. The
Shapley game caps its player count, so only a fraction of the corpus survived,
and derived clues were dropped whenever `Attributions` was non-nil.

Fixed: `exposedFacts` now always appends `r.DerivedFacts` and deduplicates by
category and value.

Measured on `data/ui/565bdd2d3d6e75ab0445d905.json` (coverage 100%, PES present):

| | before | after |
|---|---|---|
| distinct facts reaching the narrator | 5 | 7 |
| `username` included | no | yes |
| `where` provenance | none | on every fact |

`data/ui/e2a662d7d8b9027c0de53854.json` stays at 5. That is honest and worth
stating plainly: 18 of its 20 confirmed accounts are Facebook marketplace posts
("WTS" = want to sell). The pages carry no biographical text, so the clue
extractor has nothing richer to find. More code cannot fix a thin corpus; more
sources can. This fixture also sits at 45% coverage, below the 75% minimum, so
PES is nil and remediation is empty. That is a separate product decision, still
open.

## Disease 3 — the narrator starved the story further on purpose

Each scenario previously received exactly one hook and at most one second fact.
That was a defence against a small model concatenating unrelated values, and it
also capped specificity at two facts forever.

Fixed with a **two-pass narrator**:

1. **Rank** — the model receives the scenario's grounded fact pool with
   provenance and returns the ids it would actually put in a message
   (up to 6, JSON-schema constrained to the supplied ids).
2. **Write** — the writer receives the required hook, the required second
   anchor, plus the ranked picks, capped at 8 facts total.

The ranking pass has a deterministic fallback (first four pool facts in declared
category order) on any failure, so output is never weaker than before.

## Disease 4 — validation was single-pass and punitive

A narrative failing one exactness check was dropped with no retry. With a 7B
model and a 400-character budget, good stories died on wording.

Fixed: up to 3 repair attempts per run, each re-sending only the affected
scenario with the failure reason appended. Safety failures are re-validated on
the rewritten output exactly like a first attempt.

## Disease 5 — a real safety hole, found by reading the output

The prompt forbade claiming that the subject did anything, but **no validator
enforced it**. The live model wrote, unprompted:

> Haikal Satrio Dewandaru participated in the Red Campus Futurist Informatics
> Competition at Binus University.

and

> Haikal Satrio Dewandaru received an email from what appeared to be a Pokémon
> community organizer.

Both are exactly the false claims this tool must never print next to someone's
evidence. Added gates in `internal/scenario/scenario.go`:

- **`unsupportedParticipation`** — a claim word (`participated`, `attended`,
  `joined`, `involvement`, `participation`, ...) inside the subject's clause
  window, not grounded by a supplied fact value. Negations are honoured:
  "has not participated" is true and must survive.
- **`describesDeliveredMessage`** — the subject clause contains a delivery stem
  (`receiv`, `gett`, `was sent`, `contacted`, `emailed`, `messaged`). The report
  describes an attack an attacker could attempt, never a message that arrived.
- **`inventsAttackerIdentity`** — the story names the attacker ("An attacker
  named 'Siti'"). An attacker is a role, never a person: a supplied name asserts
  that a real individual attempted a crime. This one shipped in live output and
  was found by reading the prose, not by a failing test.

Both are covered by `internal/scenario/participation_test.go`, including the
exact real strings that slipped through.

### One gate was wrong, and the tests proved it

`unsupportedEventClaim` used to treat *any* supplied `public_event` fact as
licence for any event noun. With "Bootcamp Merdeka Siber" supplied, the narrator
wrote "a Pokémon event" and the gate passed it. The rule now requires the
supplied fact to itself contain the activity noun.

`event` alone is deliberately **not** in the claim list. "about the Bootcamp
Merdeka Siber event" is legitimate framing of a supplied value, and rejecting it
dropped every grounded narrative in the suite. Only nouns that name a specific
activity (`competition`, `tournament`, `festival`, ...) are gated. A vague "a
Pokémon event" therefore survives on a thin fixture. That is a known, stated
limit, not an oversight: tightening it further costs grounded stories.

## The real cause of the timeouts was a misplaced option

`think: false` was being sent inside `options`. Ollama ignores it there, so
qwen3 spent most of `num_predict` on hidden reasoning before writing any JSON.
A probe that generated 12 evaluation tokens with the field at the top level
generated 111 with it nested, with 453 characters of thinking first. The writer
then ran out of budget mid-object and the run failed as `INCOMPLETE_OUTPUT`.

Fixed: `think` is a top-level request field. Measured effect on the same
fixture, same binary, same gates:

| | `think` in `options` | `think` top-level |
|---|---|---|
| status | PARTIAL / REJECTED_ALL, stochastic | **SUCCESS, stable** |
| wall time | 266 s | **15–20 s** |
| repairs | 1–2 | **0–1** |

This was the timeout. The 300 s ceiling was never the constraint; the budget was
simply being spent on tokens nobody could see.

## Measured model A/B

Same fixture, same policy, same gates, same binary:

| | `qwen2.5:7b` | `qwen3:8b` |
|---|---|---|
| status | PARTIAL | **SUCCESS** |
| generated | 1 / 2 | **2 / 2** |
| dropped | 1 | **0** |
| ungrounded | 1 | **0** |
| repairs used | 2 | **0** |
| wall time (measured after the `think` fix) | 74 s | **15–20 s** |

`qwen3:8b` writes attacker-action prose on both scenarios and clears every
gate. `qwen2.5:7b` repeatedly emits "Haikal might receive an email ... his
recent involvement", which the gate correctly rejects. The 233–253 s figures
earlier in this branch's history were measured before the `think` fix; they were
almost entirely hidden reasoning tokens.

qwen3 is a thinking model, so `think=false` is sent as a **top-level** request
field. Plain models ignore it.

### VRAM

| Model | VRAM (Q4) | Verdict on 8151 MiB |
|---|---|---|
| `qwen2.5:7b` | ~4.7 GB | fits, weak instruction-following |
| `qwen3:8b` | ~5.2 GB | **fits, recommended** |
| `qwen3:14b` | ~9 GB | does not fit at full context |
| `gemma3:12b` | ~7.3 GB | tight, slow |

## Also fixed

`scripts/start-local-ui.ps1` never forwarded `-model` to `serve`, so restarting
the UI silently disabled the narrator. It now accepts and forwards `-Model`,
`-OllamaUrl` and `-NarrateTimeout`, and defaults to **`qwen3:8b`** — the model
measured to clear every gate. Leaving `qwen2.5:7b` as the default meant a plain
`start-local-ui.ps1` quietly produced worse narratives with no error.

Timeout semantics changed with these findings. The flag bounds **one model
call**, not the whole report: the report makes a ranking call and one or two
write calls per scenario, so it can legitimately exceed the flag value. A shared
deadline meant one slow phase aborted a run that was still making progress and
dropped every scenario at once.

## Acceptance criteria — status

1. Narrator input carries the grounded corpus, not a Shapley slice. **Met**
   (provenance every fact; deep derived clues included where the corpus has
   them).
2. At least one narrative per open scenario survives validation. **Met on
   `qwen3:8b` (2/2, stable); partial on `qwen2.5:7b` (1/2).**
3. No narrative names an ungrounded platform, event or merged name. **Partly
   met.** Platforms, specific invented activities, merged names, fabricated
   attacker identities and false participation claims are gated. A vague "a
   Pokémon event" can still pass on a thin fixture; see the `event` note above.
4. `Facts used` lists at least four exact values for a rich scenario. **Met**
   (4 on the campus scenario; 5 on the community one).
5. `go test ./...`, `go vet ./...`, `npm run test:ui` green. **Met.**

## Open item, not addressed here

The coverage gate: below `minimum_coverage` there is no PES, so there is no
remediation and no scenario narratives are produced at all. Whether the product
should ship an official "preliminary" mode, require certain sources, or refuse
to score is a decision about what the tool promises, not a narrator fix.

## Reproduce

```powershell
# build and run the real pipeline (writes an HTML report)
go build -o bin/pmiyc.exe ./cmd/pmiyc
.\bin\pmiyc.exe report -input data/ui/565bdd2d3d6e75ab0445d905.json `
  -out report.html -policy configs/experimental-v2.json `
  -model qwen3:8b -timeout 300

# see why a narrative was rejected
$env:PMIYC_DEBUG_NARRATIVE = '1'
```

`PMIYC_DEBUG_NARRATIVE` prints the rejected scenario, reason and exact fields.
Add it once, keep it: a rejection is only diagnosable with the story that caused
it.
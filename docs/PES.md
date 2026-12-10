# Personal Exposure Score (PES) — overview

A one-page overview. For the full CVSS-style specification see [PES-1.0-DRAFT.md](PES-1.0-DRAFT.md); for the legacy `experimental_v1` / `experimental_v2` formula (0–100) see [PES_SPEC.md](PES_SPEC.md).

## What PES is

PES measures **how much public material is available to craft a personalized social-engineering attack against one person**. It is modeled on CVSS for vulnerabilities: consistent between raters, auditable, comparable, and easy to read (a `0.0`–`10.0` score with the same severity bands as CVSS).

> PES is **not the chance that someone gets tricked** — it measures the *availability of material*, not victim behavior.

Status: **draft, implemented in the engine, constants not calibrated.** The UI and CLI score with it by default (`configs/pes-1.0-draft.json`, `internal/scoring/pes10.go`); reports write the vector as `PES:1.0-draft/...`.

## What PES is not

- Not a probability that someone will be phished.
- Not a calibrated scientific scale (yet).
- Not comparable across PES versions — `experimental_v2` 0–100 scores cannot be converted into PES 1.0 scores.

## The five base metrics

Every metric is filled **automatically by the engine** from the evidence of **ACCEPTED** (reviewer-confirmed) identities, and each value points to its supporting evidence IDs.

| Metric | Code | Values | Question it answers |
|---|---|---|---|
| **Contact Channel (CC)** | `CC` | `N` / `P` / `D` | Can a message reach this person? |
| **Identity Linkage (IL)** | `IL` | `S` / `M` | Can the sources be combined? |
| **Pretext Context (PC)** | `PC` | `N` / `L` / `H` | How rich is the material for a false story? |
| **Authority Leverage (AL)** | `AL` | `N` / `O` / `R` | Can the attacker pose as a trusted party? |
| **Scenario Readiness (SR)** | `SR` | `N` / `P` / `C` | How ready is a specific attack scenario? |

| Metric | Value codes (when) |
|---|---|
| **CC** | `N` no public route · `P` reachable via platform DM/comment · `D` a personal email or phone (not a generic `info@` mailbox) |
| **IL** | `S` all confirmed identities from one site · `M` from two or more registered domains |
| **PC** | `N` 0 categories · `L` 1 category · `H` 2+ categories. Categories: affiliation, role, interest, activity, relationship |
| **AL** | `N` no one to imitate · `O` the institution (workplace/school) is known · `R` a named person with a relationship is known |
| **SR** | `N` no scenario ≥ 50% support · `P` a scenario ≥ 50% but none 100% · `C` a scenario with all prerequisites met |

## The formula

The structure follows CVSS v3.1: a sub-score for **story material** (like Impact) and one for **reach** (like Exploitability).

```
Pretext Sub Score  PSS     = 1 − (1 − PC) × (1 − AL) × (1 − SR)
Pretext            Pretext = 6.42 × PSS
Reach              Reach   = 4.60 × CC × IL

Base Score:
  if PSS = 0  → 0.0
  otherwise   → Roundup( min( Pretext + Reach, 10 ) )
```

- **Roundup** is CVSS v3.1: the smallest one-decimal number ≥ the input (`4.02 → 4.1`, `4.00 → 4.0`).
- **No story material, score 0.** An exposed email without context allows mass phishing but adds no *personal* exposure.
- **Score bounds.** The lowest non-zero Base is `2.2` (`CC:N/IL:S/PC:L/AL:N/SR:N`); the highest is `9.8` (`CC:D/IL:M/PC:H/AL:R/SR:C`). A score of `10.0` is only reachable through Target Value High.

### Optional Threat & Environmental metrics

| Metric | Values | Effect |
|---|---|---|
| **Freshness (F)** | `X` (default) · `C` (≤12 months) · `S` (all older) | Multiplies the result (`1.00` / `1.00` / `0.90`) |
| **Target Value (TV)** | `X` · `L` · `M` · `H` | Adjusts Pretext (`0.75` / `1.00` / `1.25`); `TV:H` is the only path to `10.0` |

Freshness is read from post dates / event years; Target Value is never filled by the engine.

## Severity categories

| Category | Score | Practical meaning |
|---|---|---|
| None | `0.0` | No confirmed personal material. |
| Low | `0.1`–`3.9` | Thin material; a personal attack needs much more research. |
| Medium | `4.0`–`6.9` | Enough material for a message that feels personal. |
| High | `7.0`–`8.9` | Rich material and a contact route; targeted messages are easy to craft. |
| Critical | `9.0`–`10.0` | Complete scenario, can pose as a known person, and direct contact. |

## Vector string

```
PES:1.0/CC:<N|P|D>/IL:<S|M>/PC:<N|L|H>/AL:<N|O|R>/SR:<N|P|C>[/F:<>][/TV:<>]
```

All five base metrics are required and their order is fixed. A score is always reported with its vector, e.g. `6.9 Medium (PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:P)`.

## Worked examples

### One Instagram account with a rich bio

Facts: one confirmed Instagram account; bio mentions campus (Binus), hobby (CTF), and two competitions; no email or phone.

| Metric | Value | Reason |
|---|---|---|
| CC | P (0.62) | Reachable only through Instagram DM |
| IL | S (0.77) | One site |
| PC | H (0.56) | Affiliation, interest, activity: 3 categories |
| AL | O (0.22) | Campus known, no named relationship |
| SR | C (0.56) | Campus and event scenarios 100%: the DM is the channel |

```
PSS     = 1 − (0.44 × 0.78 × 0.44) = 0.8490
Pretext = 6.42 × 0.8490            = 5.451
Reach   = 4.60 × 0.62 × 0.77       = 2.196
Base    = Roundup(7.647)            = 7.7  → High
Vector  = PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:C
```

### A student with LinkedIn, a club page, and competition posts

Facts: LinkedIn, a campus club page, and competition posts naming a teammate; no email.

| Metric | Value | Reason |
|---|---|---|
| CC | P (0.62) | LinkedIn messages |
| IL | M (1.00) | Several different sites |
| PC | H (0.56) | Affiliation, role, interest, activity |
| AL | R (0.56) | A teammate is named |
| SR | C (0.56) | Campus and event scenarios 100% |

```
PSS     = 1 − (0.44 × 0.44 × 0.44) = 0.9148
Pretext = 6.42 × 0.9148            = 5.873
Reach   = 4.60 × 0.62 × 1.00       = 2.852
Base    = Roundup(8.725)            = 8.8  → High
```

### Quick reference table

| Vector | Base | Category |
|---|---|---|
| `CC:N/IL:S/PC:L/AL:N/SR:N` | 2.2 | Low |
| `CC:P/IL:M/PC:L/AL:O/SR:N` | 5.4 | Medium |
| `CC:P/IL:S/PC:H/AL:O/SR:P` | 6.9 | Medium |
| `CC:P/IL:M/PC:H/AL:R/SR:P` | 8.4 | High |
| `CC:D/IL:M/PC:H/AL:O/SR:P` | 8.7 | High |
| `CC:D/IL:M/PC:H/AL:R/SR:C` | 9.8 | Critical |
| `CC:D/IL:S/PC:N/AL:N/SR:N` | 0.0 | None |

## Beyond the score

- **Shapley attribution** — every OBSERVED fact that counts and every confirmed own account is a player; the value of a set of facts is the PES that set alone would receive under the same policy. The report shows the largest contributors, and the values sum to PES. Up to 16 players are computed exactly; above that, 5,000 random orderings are used (seed derived from input + policy hashes, so results stay reproducible).
- **Min-cut remediation** — a scenario is *open* while its support is ≥ the threshold (0.5). The engine looks for the **cheapest set of categories** that brings every open scenario below the threshold (a minimum-cost hitting set), and reports up to three minimal cuts with the facts to hide (`actions`), the cost, scenario support afterwards, and `pes_after` + `vector_after`. Accounts are never hidden.

## How PES is validated

The *mechanics* are implemented and covered by tests; the **constants are not yet calibrated**, which is why the version reads `PES:1.0-draft`. The calibration protocol (full text in [§10 of the draft](PES-1.0-DRAFT.md)) is:

1. **3–5 independent human raters** who understand social engineering (lecturers, SOC/red-team practitioners, experienced CTF players). The PES designer may be one rater but not the only one. **AI models are not used as raters.**
2. A **15–20 profile reference set** as one-page cards *without scores or metric values*. Profiles are synthetic, the researcher's own, or used with written permission.
3. **Round A** — holistic None→Critical rating per profile (the main reference). **Round B** — per-metric rating to check definition clarity and engine auto-filling accuracy.
4. **Inter-rater agreement** via Krippendorff's alpha for ordinal data. Alpha ≥ 0.667 is acceptable, ≥ 0.8 good; below 0.667 the *definitions* are revised and rating repeated before constants are touched.
5. Constants are adjusted until the formula's category matches the raters' reference as often as possible (constraints preserve value order, and a higher metric value must never lower the score), then **frozen as PES 1.0**.

The operational extraction pipeline is evaluated **separately** on a 200-name public matrix — see [MATRIX-EVALUATION.md](MATRIX-EVALUATION.md) and [VALIDATION.md](VALIDATION.md).

## Implementation status (December 2026)

| Component | Status |
|---|---|
| Base metrics, formula, Roundup, severity, vector string | ✅ Implemented |
| Automatic filling, Shapley, remediation (counterfactual vectors) | ✅ Implemented |
| Freshness (F), Target Value (TV) | ⚠️ Not implemented (vector omits them → count as `X`) |
| Reviewer corrections of metric values | ⚠️ Not implemented |
| Calibration against human raters | ❌ Not yet run |

## Eligibility

Only **OBSERVED** facts with positive confidence and **ACCEPTED** candidate linkage participate. Unknown, inferred, rejected, unresolved, and conflicting workplace/role facts are excluded and listed in the report. Discovery metadata types (search titles, snippets, page descriptions) support source review, not a personal-exposure claim; a metadata-only project stays `INSUFFICIENT_EVIDENCE` even after candidate confirmation.

The score **never falls when a fact is added** (PES 1.0 is monotone), so a search where fewer sources completed than expected reports its score as a *lower bound*.

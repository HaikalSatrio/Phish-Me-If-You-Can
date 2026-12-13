# PES 1.0 (draft): a CVSS-style Personal Exposure Score

Status: **draft, implemented in the engine, constants not calibrated.** The UI and CLI score with it by default (`configs/pes-1.0-draft.json`, `internal/scoring/pes10.go`); reports write the vector as `PES:1.0-draft/...`. The legacy `experimental_v2` score (0–100) stays available with `-policy configs/experimental-v2.json`.

> For a one-page overview with worked examples and the calibration checklist, see [PES.md](PES.md).

Implementation notes (December 2026):

- **Implemented:** the Base metrics, formula, Roundup, severity categories and vector string (§3, §5–§7), automatic filling (§9), Shapley per player and remediation as counterfactual scores with the vector after each cut.
- **Not implemented yet:** Freshness and Target Value (§4; the vector omits them, so they count as X), reviewer corrections of metric values (§9), and calibration (§10).
- **Answers to §11:** (1) an email or phone without story material scores 0.0; (2) IL counts only the subject's own accounts, not third-party pages; (3) every platform with direct messages counts as CC:P; (4) Partial starts at 50%; (5) only the 0.0–10.0 score is shown; (6) the scenario catalog is the policy's ten scenarios.
- **Departures from this draft:** AL is R for a named *personal* relationship too (a friend, a sibling), not only a professional one, because the `personal_trust_request` scenario rests on it. Generic organization mailboxes (`info@`, `humas@`) still satisfy a scenario's channel prerequisite but never set CC:D. Each confirmed own account is a Shapley player of its own, so the reach and linkage it adds is attributed to it. A confirmed own account on a platform with direct messages also meets a scenario's `channel` prerequisite (listed as `direct_message`), the same route that sets CC:P; otherwise a scenario would count as closed, and hiding an email would count as closing it, while a stranger can still send the message. A workplace or role field with two values on one account (a job history) counts toward PC and AL instead of being set aside for review, so an added fact never lowers the score. When fewer sources completed than the coverage gate expects, the score is still reported as a lower bound (see §9).

## 1. Purpose

PES measures **how much public material is available to craft a personalized social engineering attack against one person**. Like CVSS for vulnerabilities, PES 1.0 must be:

1. **Consistent between raters.** Two people rating the same profile get the same vector and score.
2. **Auditable.** The score is always written with its vector string, and every metric value points to supporting evidence.
3. **Comparable.** Constants are locked per specification version, not per configuration.
4. **Easy to read.** A 0.0–10.0 score with the same severity categories as CVSS.

PES is not the chance that someone gets tricked. It measures the availability of material, not victim behavior.

## 2. Metric groups

| Group | Filled by | Purpose |
|---|---|---|
| **Base** | The engine from evidence, correctable by a reviewer | The person's own exposure. Does not change between organizations. |
| **Threat** | The engine from evidence dates | Whether the material is still fresh. |
| **Environmental** | The user organization | How valuable the person is as a target in a given environment. |

The Base score is the main score compared between people. Threat and Environmental only adjust it, as in CVSS.

## 3. Base metrics

Only evidence from **ACCEPTED** identities (confirmed by a reviewer) is used, following the existing PES eligibility rules (OBSERVED facts and `derived_clues` with `profile` or `near-name` scope).

### 3.1 Contact Channel (CC): can a message reach this person?

| Value | Code | Choose when | Constant |
|---|---|---|---|
| None | N | No public contact route from confirmed identities. The attacker must find a route elsewhere. | 0.20 |
| Platform | P | Reachable only through the messaging or comment features of confirmed social accounts (Instagram DM, LinkedIn, X, Facebook, Telegram and similar). | 0.62 |
| Direct | D | A personal email or phone number is publicly available. Generic organization mailboxes (`info@`, `humas@`) do not count. | 0.85 |

### 3.2 Identity Linkage (IL): can the sources be combined?

| Value | Code | Choose when | Constant |
|---|---|---|---|
| Single | S | All confirmed identities come from one site. | 0.77 |
| Multiple | M | Confirmed identities come from two or more sites (counted per registered domain, for example `instagram.com` and `linkedin.com`). | 1.00 |

### 3.3 Pretext Context (PC): how rich is the material for a false story?

Count the context categories present:

1. **Affiliation:** workplace or education
2. **Role:** job title or position
3. **Interest:** hobby or community
4. **Activity:** events, competitions or activities joined
5. **Relationship:** other people stated to be connected to the subject

| Value | Code | Choose when | Constant |
|---|---|---|---|
| None | N | 0 categories | 0.00 |
| Low | L | 1 category | 0.22 |
| High | H | 2 or more categories | 0.56 |

### 3.4 Authority Leverage (AL): can the attacker pose as a trusted party?

| Value | Code | Choose when | Constant |
|---|---|---|---|
| None | N | No institution or person can be imitated. | 0.00 |
| Organization | O | The institution where the subject works or studies is known, so the attacker can pose as it. | 0.22 |
| Named | R | The name of a person with a specific relationship is known (manager, colleague, lecturer, teammate), so the attacker can pose as them. | 0.56 |

### 3.5 Scenario Readiness (SR): how ready is a specific attack scenario?

Scenarios and prerequisites follow the scenario catalog in the specification (see §9). Support is the fraction of *story* prerequisites met. The `channel` prerequisite is a gate, not a point of support: an unmet channel (no email, phone, messaging account, or direct-message account) closes the scenario at 0%, while a met channel adds nothing and leaves the story to stand on its own facts. This is why a scenario never reaches Partial on a city and a message route alone.

| Value | Code | Choose when | Constant |
|---|---|---|---|
| None | N | No scenario has support ≥ 50%. | 0.00 |
| Partial | P | A scenario has support ≥ 50% but none is 100%. | 0.22 |
| Complete | C | A scenario has all prerequisites met. | 0.56 |

## 4. Threat and Environmental metrics (optional)

| Metric | Value | Choose when | Constant |
|---|---|---|---|
| **Freshness (F)** | Not defined (X) | No dated evidence. | 1.00 |
| | Current (C) | Some evidence is dated within 12 months before the assessment date. | 1.00 |
| | Stale (S) | All dated evidence is older than 12 months. | 0.90 |
| **Target Value (TV)** | Not defined (X) | The organization does not rate it. | 1.00 |
| | Low (L) | No privileged access. | 0.75 |
| | Medium (M) | Ordinary access to internal data or systems. | 1.00 |
| | High (H) | Privileged access: finance, IT admin, executive or sensitive data. | 1.25 |

## 5. Formula

The structure follows CVSS v3.1: one sub score for **story material** (like Impact) and one for **reach** (like Exploitability).

```
Pretext Sub Score  PSS     = 1 − (1 − PC) × (1 − AL) × (1 − SR)
Pretext            Pretext = 6.42 × PSS
Reach              Reach   = 4.60 × CC × IL

Base Score:
  if PSS = 0  → 0.0
  otherwise   → Roundup( min( Pretext + Reach, 10 ) )

Score with Threat and Environmental:
  if PSS = 0  → 0.0
  otherwise   → Roundup( min( Pretext × TV + Reach, 10 ) × F )
```

- **Roundup** is the same as CVSS v3.1: the smallest number with one decimal that is ≥ the input (4.02 → 4.1, 4.00 → 4.0).
- **No story material, score 0.** An exposed email without any context allows mass phishing but adds no *personal* exposure. This choice is listed in §11 as an open decision.
- **Score bounds.** The lowest non-zero Base is 2.2 (`CC:N/IL:S/PC:L/AL:N/SR:N`). The highest is 9.8 (`CC:D/IL:M/PC:H/AL:R/SR:C`). A score of 10.0 can only be reached through Target Value High.

## 6. Severity categories

| Category | Score | Practical meaning |
|---|---|---|
| None | 0.0 | No confirmed personal material. |
| Low | 0.1–3.9 | Thin material; a personal attack needs much more research. |
| Medium | 4.0–6.9 | Enough material for a message that feels personal. |
| High | 7.0–8.9 | Rich material and a contact route; targeted messages are easy to craft. |
| Critical | 9.0–10.0 | Complete scenario, can pose as a known person, and direct contact. |

## 7. Vector string

```
PES:1.0/CC:<N|P|D>/IL:<S|M>/PC:<N|L|H>/AL:<N|O|R>/SR:<N|P|C>[/F:<X|C|S>][/TV:<X|L|M|H>]
```

All five Base metrics are required and their order is fixed. Optional metrics may be omitted, and a missing value equals X. A score is always reported with its vector, for example `6.9 Medium (PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:P)`.

## 8. Worked examples

### 8.1 One Instagram account with a rich bio

Facts: one confirmed Instagram account; the bio mentions a campus (Binus), a hobby (CTF) and two competitions; no email or phone.

| Metric | Value | Reason |
|---|---|---|
| CC | P (0.62) | Reachable only through Instagram DM |
| IL | S (0.77) | One site |
| PC | H (0.56) | Affiliation, interest and activity: 3 categories |
| AL | O (0.22) | Campus known, no named relationship |
| SR | C (0.56) | Campus and event scenarios 100%: the Instagram DM is the channel |

```
PSS     = 1 − (0.44 × 0.78 × 0.44) = 0.8490
Pretext = 6.42 × 0.8490            = 5.451
Reach   = 4.60 × 0.62 × 0.77       = 2.196
Base    = Roundup(7.647)           = 7.7  → High
Vector  = PES:1.0/CC:P/IL:S/PC:H/AL:O/SR:C
```

An earlier version of this example read SR as P because no email was public, which gave 6.9 Medium; the scenario catalog's `channel` prerequisite is met by any route a message can take, a DM included.

### 8.2 A student with LinkedIn, a club page and competition posts

Facts: LinkedIn, a campus club profile page and competition posts naming a teammate; no email.

| Metric | Value | Reason |
|---|---|---|
| CC | P (0.62) | LinkedIn messages |
| IL | M (1.00) | Several different sites |
| PC | H (0.56) | Affiliation, role, interest, activity |
| AL | R (0.56) | A teammate is named |
| SR | C (0.56) | Campus and event scenarios 100%: LinkedIn messages are the channel |

```
PSS     = 1 − (0.44 × 0.44 × 0.44) = 0.9148
Pretext = 6.42 × 0.9148            = 5.873
Reach   = 4.60 × 0.62 × 1.00       = 2.852
Base    = Roundup(8.725)           = 8.8  → High
```

If the organization rates this person as a high-value target (`TV:H`, `F:C`): `min(5.873 × 1.25 + 2.852, 10) × 1.00 = 10.0 Critical`.

### 8.3 Quick reference table

| Vector | Base | Category |
|---|---|---|
| `CC:N/IL:S/PC:L/AL:N/SR:N` | 2.2 | Low |
| `CC:P/IL:M/PC:L/AL:O/SR:N` | 5.4 | Medium |
| `CC:P/IL:S/PC:H/AL:O/SR:P` | 6.9 | Medium |
| `CC:P/IL:M/PC:H/AL:R/SR:P` | 8.4 | High |
| `CC:D/IL:M/PC:H/AL:O/SR:P` | 8.7 | High |
| `CC:D/IL:M/PC:H/AL:R/SR:C` | 9.8 | Critical |
| `CC:D/IL:S/PC:N/AL:N/SR:N` | 0.0 | None |

## 9. Automatic filling by the engine

The engine fills every metric from the evidence of ACCEPTED identities and stores the supporting evidence IDs:

| Metric | Automatic rule |
|---|---|
| CC | D if there is an eligible `email` or `phone` (not a generic mailbox). P if there is a confirmed identity on a platform with messaging. Otherwise N. |
| IL | M if confirmed identities come from ≥ 2 registered domains. Otherwise S. |
| PC | Map evidence categories: `workplace`/`education` → Affiliation, `role` → Role, `hobby` → Interest, `public_event` → Activity, `professional_relationship` → Relationship. |
| AL | R if there is a `professional_relationship` or the name of a person in such a relationship. O if there is a `workplace` or `education`. Otherwise N. |
| SR | From the maximum scenario support, using the policy scenario catalog (`work_related_request`, `community_event`, `campus_request`). |
| F | From post dates and event years in the evidence. |
| TV | Not filled by the engine. |

**Reviewer corrections.** A reviewer may change any metric value with a written reason, like a CVSS analyst. The report shows the automatic value, the final value and the reason.

**Relation to other features:**
- **Shapley** still explains each fact's contribution, plus which metric that fact determines.
- **Remediation** is expressed as metric changes, for example "hide the event facts → PC stays H (affiliation and interest remain), SR drops from C to P → 7.7 High becomes 6.9 Medium" for example §8.1. A DM channel cannot be hidden as a fact; only the account's message settings close it.
- **Severity targets.** Closing every scenario can mean hiding most of a rich profile. The engine therefore also gives, for each band below the current score (below 9.0 High, below 7.0 Medium, below 4.0 Low), the minimum-cost set of categories whose removal brings the score under that band's ceiling (`remediation.targets`). The search is exact over the categories that hold a fact. Every target is reachable, because hiding every story fact leaves 0.0. The briefing shows these as "one step at a time" stages and leaves out a stage that hides the same categories as the full plan.
- **The coverage gate** no longer withholds the score. Because the Base score never falls when a fact is added, a search where fewer sources completed than the policy expects reports its score as a lower bound, with the completed share in the report's limitations and notes.

## 10. Calibrating the constants

The constants above imitate the CVSS v3.1 scale (0.22/0.56 for Low/High levels, 0.85 for a direct route) and **have not been tested**. The CVSS constants themselves were chosen by an expert panel so the formula matched their judgment. PES 1.0 needs the same process before a final version. Until calibration is done, reports must write the version as `PES:1.0-draft`.

### 10.1 Raters

- **At least 3 people, ideally 3–5**, who understand social engineering: cyber security lecturers, SOC or red team practitioners, or experienced CTF players.
- **The PES designer may be one rater** but not the only one, and must rate before seeing the engine score. The designer tends to rate with PES's own logic, so agreement can look high without being right. The designer's main role is organizer.
- **AI models are not used as raters.** Calibration looks for human judgment as the reference.
- **Raters work alone** and do not discuss during rating.

### 10.2 Reference set and profile cards

- **15–20 profiles** covering the range from None to Critical.
- **Profile sources:** synthetic profiles imitating real patterns, the researcher's own profiles, or profiles with written permission. Raters see personal data, so real profiles without permission must not be used. For academic research, ask the supervisor whether ethics committee approval is needed.
- **One profile card** per profile, one page, **without scores or metric values**, containing:
  - confirmed accounts and pages (for example "Instagram, LinkedIn, campus club page");
  - exposed facts (for example "campus: Example University · hobby: CTF · joined competition X 2025 · teammate: …");
  - contact routes (for example "Instagram DM, no public email").
- **2 practice profiles** outside the reference set to align understanding before rating starts.

### 10.3 Round A: holistic rating

This is the main calibration reference. For each profile, the rater answers one question:

> "With only this material, how easy is it to craft a convincing personal phishing message for this person?"
> None / Low / Medium / High / Critical

Every category uses the written anchors from the §6 table so all raters use the same yardstick. Round A happens before Round B so the holistic rating is not influenced by the metrics.

### 10.4 Round B: per-metric rating

Raters fill CC, IL, PC, AL and SR for each profile using the §3 guide. This round checks two things:

- **Clarity of definitions.** If raters often differ on a metric, that definition is revised.
- **Accuracy of automatic filling.** The engine's values (§9) are compared with the raters' majority.

### 10.5 Execution rules

1. Profile order is randomized per rater.
2. One form per rater (spreadsheet or Google Form), with rater identities disguised in the report.
3. Record rating time per profile; very short times indicate careless rating.
4. Engine scores are opened only after every rater has finished.

### 10.6 Processing the results

1. **Inter-rater agreement** is computed with Krippendorff's alpha for ordinal data, separately for Round A and for each metric in Round B. Alpha ≥ 0.667 is still acceptable, ≥ 0.8 good. Below 0.667, definitions are revised and rating repeated before the constants are touched.
2. **The reference answer** for each profile is the majority category from Round A. Without a majority, use the median category.
3. **Constants are adjusted** until the formula's category matches the reference answer as often as possible. Constraints: value order within each metric is preserved (for example the constant Direct > Platform > None), and a higher metric value must not lower the score.
4. **The calibration report** lists the number of profiles and raters, alpha for Round A and per metric, the percentage of category agreement before and after adjustment, and the final constants.
5. **Freeze** the constants as PES 1.0. The reference set and anonymized forms are kept with the calibration report for reproduction.

### 10.7 Material prepared by the developer

Synthetic profile cards based on existing case patterns, rating forms, and a script to compute alpha and adjust constants.

## 11. Open decisions

1. **Email only, without context:** stay at 0.0, or give a Low score?
2. **Pages about the subject versus accounts owned by the subject:** do third-party pages (organizer posts, competition result PDFs) count for IL, or only the subject's own accounts?
3. **DM as contact:** do all social platforms count as CC:P, including those that restrict messages from strangers?
4. **SR threshold:** should Partial start at 50%?
5. **Display scale:** only 0.0–10.0, or also show the `experimental_v2` score (0–100) during the transition?
6. **Scenario catalog:** are the current three scenarios enough, or are others needed (for example a request from a manager, a job offer, or IT support)?

## 12. Relation to earlier versions

`experimental_v1` and `experimental_v2` remain to reproduce old results. Their 0–100 scores cannot be converted into PES 1.0 scores, and the two must not be compared as a change in exposure.

## 13. Implementation plan and time estimates

Estimates as of December 2026. A "session" is one development work session of a few hours. The code needs about 3–4 sessions. Calibration needs about 2–4 calendar weeks because it depends on rater availability.

### 13.1 Code work

| Stage | Contents | Estimate |
|---|---|---|
| 0. Open decisions | Answer the decisions in §11 | ±1 hour of discussion |
| 1. Scoring engine | Automatic vector filling from evidence, formula, Roundup, severity categories, parsing and formatting the vector string, tests with the §8 examples | 1 session |
| 2. Reviewer corrections and UI | Storing metric corrections with reasons; showing score, category, vector and metric table with supporting evidence | 1 session |
| 3. Integration | Shapley per metric, remediation as metric changes, documentation | ½–1 session |
| 4. Freshness | Reading post dates and event years. The least certain, because much evidence is undated. | ½ session |

After stage 3, PES 1.0 can be used with the `PES:1.0-draft` label.

### 13.2 Calibration

| Stage | Who | Estimate |
|---|---|---|
| Prepare 15–20 reference profiles (own, with written permission, or synthetic) | Researcher | 2–5 days |
| Independent rating by at least 3 raters, Rounds A and B (§10) | Raters | ±2–3 hours per rater for both rounds; waiting for schedules can take 1–2 weeks |
| Compute inter-rater agreement, adjust constants, freeze version 1.0 | Developer | 1 session |

### 13.3 Schedule risks

- **Low inter-rater agreement:** metric definitions need clarifying and rating repeating, adding about 1–2 weeks.
- **Open decisions unanswered:** stage 1 can start with this draft's default choices, but changing decisions later requires adjusting the automatic rules and tests.

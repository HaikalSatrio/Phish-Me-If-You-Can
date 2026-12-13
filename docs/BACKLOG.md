# Improvement backlog

> Working notes, 4 December 2026. This list combines the project owner's feedback with findings from an audit of the tool flow. Priority: **P0** damages the correctness of results or trust; **P1** needed before Black Hat Arsenal USA 2027; **P2** improvement. Source: **M** = owner feedback, **A** = audit finding.

## P0 — Fact correctness

> Status 4 December 2026: P0-1, P0-2, P0-3, P0-5 and the rule part of P0-4 (old events) are done; see "Done". LLM curation stays in P1-7.

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P0-1 | `ownProfile` (`internal/clues/clues.go`) treats every confirmed candidate as the subject's profile, including group posts, photos and documents. All page text is read as the subject's writing. | In a real case, 34 of 39 derived facts came from posts or documents: 2 phone numbers belonging to others, 31 hobbies that may only be group topics, 1 school from a document with many names. The headline "they know how to reach you directly" and the step "Remove your phone numbers" were wrong; the score was too high. | Only profile URLs get `profile` scope. From posts, photos and documents, personal facts are taken only from text around the subject's name (`near-name`). Use the same profile/post distinction as the report (`sourceKind`). | M, A |
| P0-2 | No per-fact rejection. Claim review covers only employment and education; derived facts (numbers, hobbies, schools) can only be rejected by rejecting the whole page. | One wrong number enters the score and remediation. | A **Yes / Not mine** button per fact, stored as a review with an audit, like claim review. | M |
| P0-3 | Contacts (numbers, email) enter the score directly without subject confirmation. | Another person's number is treated as a channel to reach the subject. | An "is this mine?" bridge: contacts stay *needs confirmation* until the subject answers Yes. Show supporting signs: present in the bio or wa.me of their own profile, right after the subject's name, or in a post written by another account. **Do not** build reverse lookup of number owners (third parties without consent, Indonesia's PDP law, ToS, contrary to positioning). | M |
| P0-4 | All facts are treated as equally strong regardless of age and relationship type. A 2015 competition counts the same as a 2026 event. | Themes and remediation tell people to remove things scammers can no longer use, and can miss ones that are still relevant. | **Fact curation**: every fact gets status *Fresh*, *Still usable*, *Stale*, *Not about you* or *Too generic*, with a reason and a plausible sender. A durability table per relationship type (events short; schools long because of friends, teachers, reunions, alumni; current versus former workplace). Only *Fresh* and *Still usable* open themes and enter remediation; stale facts are still recorded because they can answer security questions and link accounts. | M |
| P0-5 | No regression tests for the cases above. | Bugs can return. | Anonymized fixtures: a number from a group post is not the subject's; an old event is stale; an old school stays *Still usable*. | A |

## P1 — Threat model and remediation

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P1-1 | ~~Only 3 themes (campus, community, workplace).~~ **Done:** 10 themes now — campus, community, workplace, someone close, marketplace, courier/parcel, job/recruiter, account security/OTP, IT helpdesk, alumni reunion. A policy prerequisite that names no collectable category is now rejected at validation instead of leaving the theme silently closed forever. | Common scams are covered. | — | A, M |
| P1-2 | ~~Theme prerequisites are only "AND"; all three themes require email.~~ **Done:** the `channel` prerequisite means email, phone or a messaging account. **Refined:** the channel is now a gate, not a point of support — an unmet channel closes the scenario (0%), a met one adds nothing, and support counts only story facts (threshold raised to 0.67). Before this, one public detail plus a DM read as two thirds of a scene, so a person whose only public fact was a city had an open courier and personal-trust pretext. | People contacted through WhatsApp or DM are no longer considered hard to reach, and a scene cannot be built from the channel and a city alone. | — | A |
| P1-3 | Remediation is only counterfactual; nothing checks after facts are really removed. | The "proves the reduction" claim is not proven in the real world. | A **Re-check** button: collect the pages in the remediation steps again, compare, show themes that actually closed. | A |
| P1-4 | Remediation steps are generic ("Hide or remove") and can tell you to remove something from another person's post. | Advice cannot be carried out. | Guidance per platform and ownership: delete or make private for your own content; request removal, report, or leave the group for others' content. | A |
| P1-5 | Remediation cost is a policy assumption. | Priority order may not match real effort. | Cost based on ownership and platform (own content cheap, others' content expensive); record as an assumption until there is data. | A |
| P1-6 | No *pretext anatomy* view yet. | The report does not explain message structure defensively. | Per theme: claimed identity, reason for contact, time pressure, request, supporting facts with sources, warning signs. No ready-to-send text. | A |

## P1 — LLM

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P1-7 | The LLM is used only for employment and education claim proposals and report stories. | The LLM's value over templates is not visible. | LLM for fact curation (P0-4): distinguish roles (committee or participant, alumni or student), ongoing or ended relationships, facts about the subject or someone else, too generic, and unifying spellings. Only proposals with quote and reason; validated; reviewer can change; rules still run without Ollama. | M |
| P1-8 | Reports with an LLM take 36–50 seconds with no indicator, and stories are regenerated each time they are opened. | "Open report" looks like an empty or broken tab. | Cache stories per snapshot and model; a "writing stories…" indicator; a regenerate button. | M, A |
| P1-9 | The LLM guesses pronouns ("him/He"). | Gender can be wrong. | Prompt: use the name or "they". | A |
| P1-10 | AI stories exist only in the HTML report. | The local UI does not show LLM results. | Show stories on the UI's scam message cards, with LLM status (running, failed, off). | A |
| P1-27 | Details from Instagram posts (`caption_facts`) are stored, but places, close people, organizations and plans have no score category and are not chosen by the narrator for scenario stories. | Stories do not use "you were at … yesterday" or "your friend @…", which is what makes a message feel like it comes from an insider. | Give the narrator useful `caption_facts` with quotes and posts; add place and close-person categories to the policy with tested weights. | M |
| P1-28 | The `common_knowledge` rule holds all non-contact details published by an encyclopedia or 3 news sites, including family, partners and sponsors. | Relationships that can be imitated (claiming to be family, manager, sponsor) disappear from the score. | Do not hold relationship types; hold only facts that cannot be imitated (genre, work titles, birth city). | M |
| P1-29 | The caption reader uses the same model as the narrator (`-model`); qwen3:8b has been measured for narration (see NARRATOR-QUALITY) but not for caption sorting. | Sorting quality is unmeasured. | Measure qwen2.5:7b and qwen3:8b on the same test account: quote accuracy, useful details, time per 8 captions. | M |

## P1 — Data collection

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P1-11 | Search coverage is often low (latest snapshot 45%, threshold 75%). | No score appears. | Per-source diagnosis in the UI (which source failed and why), targeted retry, suggested action. | M, A |
| P1-12 | Depends on scraping SearXNG, DuckDuckGo and Bing; LinkedIn and Instagram often block. | Results are unstable for a live demo. | Demo from offline fixtures; record blocked sources as a limitation. | A |
| P1-13 | Review burden is heavy: 20+ pages, mostly group posts. | Review is slow and prone to careless confirmation. | Group by site or group, bulk actions, and clearly distinguish "this is my account" from "a page that mentions me". | A |

## P1 — Arsenal readiness

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P1-14 | No LICENSE file. (Done: Apache-2.0 added in December 2026.) | Not formally open source; an Arsenal requirement. | Apache-2.0 or MIT. | A |
| P1-15 | README and most documents were in Indonesian. (Being addressed: active docs translated.) | Arsenal needs at least 3 pages of English documentation (features, license, installation, usage). | English README and Quickstart, How it works, Scoring, Ethics & limits documents. | A |
| P1-16 | Installation needs Go, Docker (SearXNG) and Ollama; no release binaries. | Hard for reviewers to try. | Windows/macOS/Linux release binaries; optional docker compose. | A |
| P1-17 | No one-command offline demo. | The demo depends on the internet. | `pmiyc demo` with a synthetic persona, including the remediation and re-check flow. | A |
| P1-18 | Evaluation is synthetic only; PES is not validated. | Claims are not backed by real data. | Pilot with 15–30 consenting volunteers (for example on campus, with an ethics committee): fact accuracy, identity accuracy, agreement of themes and LLM curation with human raters, story faithfulness, time to report, change after remediation. | A |
| P1-19 | Authorization is only the operator's statement. | The "consent-based" claim is weak. | Self-proof mode: the subject proves control of one account (for example a code in the bio). Ethics document and rules of use. | A |

## P1 — Public figures (artists, influencers, executives)

For people with a very large digital footprint, the problem shifts from *collecting* data to *selecting* the data that gives a scammer an advantage. Facts known by millions do not make a message feel like it comes from an insider and cannot be removed; the risky ones are rare, specific, fresh and accidentally exposed details.

**Status:** the first stage is done (see "Done"). Encyclopedia and news pages are recognized and never treated as the subject's profile (part of P1-22). Details published by an encyclopedia or at least 3 news sites that mention the subject are held as `common_knowledge` and not counted (part of P1-21: rarity done, specificity and freshness not). A subject who confirms encyclopedia or news pages about themselves gets the "In the public eye" note: do not hide what is already public, announce official channels, and watch for impersonators (part of P1-24). Not done: threat-driven collection (P1-20), fan, parody and impersonator accounts (P1-22), circle and audience as targets (P1-23), strict consent (P1-25) and LLM triage (P1-26). In the real Windah Basudara case, all 20 candidate slots went to Wikipedia, fandom wikis, IMDb, YouTube and news, so only "Video games" was detected as common knowledge; P1-20 is the next most influential step.

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P1-20 | Collection fetches "everything about this person" with limits of 20 candidates and 40 requests (`collector-default-v3.json`). | For public figures, slots are used up by Wikipedia, news and fan pages; risky details are never reached. | **Threat-driven collection**: queries aimed at each theme's prerequisites (who manages their contacts, schedule, business partners, family), not just the name. Stop when theme prerequisites are found with enough evidence. Drop syndicated news duplicates. | M |
| P1-21 | Facts are judged by presence, not by the advantage they give an attacker. | PES saturates near 100 for public figures and distinguishes nothing. | **Information advantage score** = rarity × specificity × freshness. A fact in hundreds of sources or in a Wikipedia summary is worth little as bait; a fact on a single obscure page is worth a lot. Main metric: number of pretext paths with "insider" detail, not raw PES. | M |
| P1-22 | All sources are treated the same. | Fan pages, parodies and impersonators mix with official accounts; identity gets messier. | **Source classification**: official (verified, linked from the official site) as anchor; press; fan or parody; impersonator; leaks by others. Impersonator accounts are recorded as a separate risk, not as the subject. | M |
| P1-23 | The model only imagines the subject receiving messages. | For public figures the real target is often their circle or audience. | **Wider targets**: (1) circle: manager, assistant, family, business partners (fake endorsement or booking offers, bank account changes); (2) impersonation: scammers claim to be the figure to cheat fans or employees (fake giveaways, CEO fraud/BEC, voice cloning from public videos). | M |
| P1-24 | Remediation is only "hide or delete". | Public figures' official data cannot and need not be deleted. | **Separate official from accidental exposure.** Remove accidental exposure (personal numbers in old posts, family accounts, home location from photos, routines). Strengthen the official: an official verification page ("we never ask for…"), callback policy for payment changes, impersonator monitoring. | M |
| P1-25 | This feature is most attractive to stalkers and scammers themselves. | Abuse risk and reviewer rejection. | **Public figure mode with strict consent**: only for subjects with self-proof or their security team with a letter of authority. Sensitive categories (home address, routines, family, children) are shown only to verified subjects and never summarized for unverified operators. | A |
| P1-26 | The LLM is not yet used for large-scale triage. | Thousands of pages cannot be reviewed manually. | The LLM sorts pages (official, press, fan, impersonator, leak), marks facts that are already common knowledge and summarizes news clusters. Rarity counts stay deterministic; the LLM only gives quoted proposals, as in P1-7. | M |

## P2 — UX and technical

| ID | Problem | Impact | Proposed fix | Source |
|---|---|---|---|---|
| P2-1 | The "Search deeper" button is hard to find: inside an opened candidate, about 1,355 px from the top, only for "Belongs to subject" candidates, absent in the demo. | It feels missing. | A shortcut in the top summary, or a collapsible summary. Confirm first where the owner expects it. | M |
| P2-2 | When the score is withheld, "What gives you away" and "What to do first" do not appear. | Users do not see findings that already exist. | Show findings without effect labels and steps without estimated scores. | A |
| P2-3 | UI files are read from disk while the report template is embedded in the binary. An old binary with new UI files renders broken. | Happened on 4 December: the UI looked "worse" because of an old server. | Embed UI files in the binary, or warn when server and UI versions differ. | M |
| P2-4 | A collector test sometimes fails on its own (`TestAccessQueuedSessionGetsTurnBeforeFastSessionRepeats`). | CI cannot be trusted. | Fix the test timing. | A |
| P2-5 | Many old files use CRLF, so `gofmt -l` is noisy. | Hides real formatting problems. | Normalize line endings in a separate commit. | A |

## Done (4 December 2026)

| Commit | Contents | Source |
|---|---|---|
| `56007ef` | Plain English summary for non-experts in the UI and report; technical details folded. | M |
| `f2393ac` | Numbers and emails shown in full so the owner can confirm they are theirs; the same number written differently shown once. | M |
| `708eb9b` | LLM themes and stories still appear when the search has not fully finished; LLM status logged in the server terminal. | M |
| `cbc4e05`, `1c5d945` | P0-1: confirmed posts, photos, videos and documents are no longer read as profiles; numbers in lists must follow the subject's name. P0-2/P0-3: Yes / Not mine answers per detail, and contacts outside a profile are held until confirmed. P0-4 (rule): events older than 2 years are held as stale. P0-5: regression tests. In the real case, counted values fell from 10 to 6: two numbers belonging to others, "Music" and "SMP Nasional Satu" (from a student list document) were removed; Pokémon and trading card games remain because they appear right next to the name ("… posted in JUAL BELI POKEMON TCG …"). The score fell from 71 to 51. The "Check these details" list moved below "What gives you away" and opens when there are no questions. | M |
| `c8eeb49` | First stage of P1-21/22/24: encyclopedias (Wikipedia, fandom wikis, IMDb) and news sites are recognized; their pages are never treated as the subject's profile even if the title starts with the name. Details published by an encyclopedia or 3 news sites that mention the subject are held as `common_knowledge` (policy `derived_clues.common_knowledge`); contacts are never held this way. An "In the public eye" note when the subject confirms encyclopedia or news pages about themselves. Of 178 stored cases only one changed (Windah Basudara: "Video games" held because it is on Wikipedia); ordinary people's cases did not change. | M |
| (Instagram reading commit) | Deep Search from a confirmed Instagram account reads up to 240 posts per run and continues from the last cursor next time; locations and tagged accounts are stored. Captions are sorted by a local model with required quotes; all details are stored in `caption_facts`. Useful events, schools, hobbies and workplaces are counted. Follow-up web search uses the name with places, events and organizations from posts. A "What your Instagram posts reveal" section in the UI and report. | M |
| (curation and social collectors commit) | P1-27: an LLM curation stage runs automatically at the end of Deep Search and before the follow-up search. Curation reads **all** text sources of confirmed candidates (captions and posts on every platform, page text, snippets, descriptions), not only Instagram captions; every proposal must copy its value and quote from the source. Close people (with explicit relationship), plans and routines now feed follow-up search, derived clues and the narrator. The `personal_relationship` category and `personal_trust_request` scenario were added to the policy, briefing, report and narrator. P1-29: a separate curation model (`-curate-model`), defaulting to the narrator model. Social post collectors for all platforms: Bluesky (`getAuthorFeed`), Reddit (`submitted.json`), DEV (`/api/articles`) through public APIs, each writing `{platform}_post`/`{platform}_collection` in the same shape as `instagram_post`; Threads, X and Facebook are honestly reported `BLOCKED` without login or CAPTCHA. `captions.Posts`, curation, dedupe, graph, clues and PES were generalized to every post type. | M |

## Suggested order of work

1. P0-1 through P0-5 together as one **fact curation** feature (is it about the subject, is it still usable, who could a scammer claim to be).
2. P1-14 through P1-17 (open source foundations and offline demo).
3. P1-1, P1-2, P1-6 (threat model), then P1-3 and P1-4 (re-check and actionable remediation).
4. P1-8 through P1-13 (LLM and data collection).
5. P1-18 and P1-19 (evaluation and consent), then the Arsenal submission package.
6. P1-20 through P1-26 (public figures) after fact curation is stable, because they use the same engine plus rarity and source classification. For Arsenal, one synthetic executive persona is enough, not the full feature.
7. P2 in between.

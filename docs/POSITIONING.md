# Positioning and use cases

> Status: positioning hypothesis for discussion. This document describes a direction for the project; it is not a claim of product-market fit, validated accuracy, or readiness for a Black Hat Arsenal submission.

## The premise

> Attackers do not need your password. They need a reason to be believed. This tool finds that reason in your public footprint — and shows you how to take it back.

Most phishing advice tells people to spot the hook. This project shows why the hook works: the campus someone listed, the event they attended, the hobby they share, the role they hold. It then computes the cheapest set of public facts to remove so that a tailored pretext stops being viable, and proves the reduction by re-scoring.

## The problem

Phishing defense usually focuses on filters, authentication, and training. Those controls matter, but they do not measure the public facts that make a message believable in the first place.

Existing OSINT tools tend to list exposure. They rarely answer:

- Which facts actually support a specific phishing theme?
- Why would a message built from those facts be credible?
- Which facts should be removed first?
- Did removing them reduce the exposure in a measurable way?

That gap is the product.

## What the tool is

A consent-based exposure audit for one person. The workflow is:

1. Collect public evidence from permitted sources.
2. Require a reviewer to confirm which accounts belong to the subject.
3. Map confirmed facts to phishing themes and their prerequisites.
4. Show which themes are open, which are closed, and which facts are missing.
5. Explain why an open theme would be believable, using only the facts in the report.
6. Compute the minimum-cost set of fact categories to remove so that every theme closes.
7. Re-score the result and publish a standalone report with provenance, limitations, and authorization context.

The differentiator is not "finding data." It is turning public facts into a defensible remediation decision.

## What the tool is not

- Not a phishing message generator.
- Not a people-search or doxxing engine.
- Not an employee surveillance or ranking system.
- Not a background-check product.
- Not a replacement for penetration testing.
- Not a general-purpose OSINT platform.
- Not a claim that PES predicts whether a person will be phished.

These boundaries are part of the brand, not an afterthought.

## Primary use case

**Consented phishing pre-mortem for a high-risk individual.**

A pre-mortem is a structured look at how an attack would succeed before it happens. In this case, the subject or an authorized assessor asks:

> What would a social engineer use against this person, and what should be removed first?

Who it is for:

- executives, founders, and board members;
- researchers, journalists, activists, and other publicly visible people;
- security professionals who want to audit their own footprint;
- consultants and executive-protection teams running a consented engagement.

Why the current tool fits:

- it is single-subject and review-driven;
- it records authorization context;
- it preserves provenance for every fact;
- it ends in a prioritized remediation plan rather than a raw data dump;
- it can run locally with an optional local model, so sensitive material does not need a cloud service.

The outcome is not a scarier score. It is a smaller set of viable pretexts, a measured PES reduction, and a short list of actions.

## Secondary use cases

| Use case | User | Question it answers | Fit |
|---|---|---|---|
| Security awareness, with consent | Awareness lead, educator, community organizer | "Show me my own phishing bait, not a generic example." | Strong, but requires privacy review and explicit consent |
| Authorized red-team baseline | Red team, consultant | "How rich is the target's public pretext surface before an engagement?" | Medium; dual-use, needs guardrails and written authorization |
| OSINT and security education | Lecturer, student, trainer | "How do public facts become a pretext, and how do we close it?" | Strong for community and teaching |
| Enterprise people-risk dashboard | Security team, HR | "Rank every employee by exposure." | Not yet: no batch workflow, aggregation, legal review, or validation at that scale |

The near-term go-to-market is consulting-led pilots plus self-audits. An enterprise dashboard would require capabilities and safeguards that do not exist yet.

## Users and buyers

- **Primary user:** the assessed person, a security awareness lead, an executive-protection analyst, or a consultant.
- **Primary buyer:** a security consultancy, an executive-protection team, or a security-aware organization running a consented pilot.
- **Secondary buyer:** an individual who wants a self-audit, or an educator who needs a reproducible teaching case.
- **Not a near-term buyer:** an organization that wants to rank or monitor employees without a legal and ethical framework.

## Brand architecture

| Element | Recommendation |
|---|---|
| Project and Arsenal name | **Phish Me If You Can** |
| Descriptor | **Consent-based phishing pre-mortem** |
| Category | **Human Attack Surface Management** |
| Engine and report | **PMIYC Exposure Audit** |
| Primary tagline | **See what makes the message believable. Then remove it.** |

The name is memorable and already has equity. It also sounds playful, so it needs a serious descriptor wherever it appears. The descriptor should make the defensive and consent-based nature clear within the first sentence.

### Tagline alternatives

- "The attacker's view of you — with a remediation plan."
- "Know your phishing surface."
- "Exposure, explained. Remediation, measured."
- "A phishing pre-mortem for your public footprint."

### Brand story

> Most phishing advice tells people to spot the hook. This tool shows why the hook works: the campus you listed, the event you attended, the hobby you share. Then it gives you the shortest path to removing that believability — and proves the theme is closed.

### Message hierarchy

1. **Category:** human attack surface management.
2. **Differentiator:** evidence-grounded pretext analysis plus minimum-cost remediation.
3. **Proof:** provenance, open and closed themes, Shapley attribution, before-and-after re-scoring.
4. **Safety:** consent, local processing, no send-ready phishing content.
5. **Action:** run a consented audit and remove the facts that make a pretext believable.

## Name guidance

Keep **Phish Me If You Can** for the open-source project, the community, and Arsenal. Pair it with a subtitle such as:

> *Phish Me If You Can — a consent-based phishing pre-mortem and exposure remediation tool.*

If the project is later commercialized to enterprises, consider a neutral product name while keeping PMIYC as the open-source engine. Avoid rebranding now; the existing name is distinctive and the descriptor can carry the seriousness.

## Arsenal framing

**Title:**

> *Phish Me If You Can: Consent-Based Phishing Pre-Mortem and Minimum-Cost Exposure Remediation*

**One-liner:**

> *It finds the public facts that make a tailored phishing message believable, then computes the cheapest way to remove them — and proves the reduction by re-scoring.*

**Demo hook:**

> *Watch a campus-themed pretext go from open to closed after removing two public facts — and see the exact score drop.*

### Three takeaways

1. **Provenance:** every fact in the story can be traced to a public source.
2. **Explainable scoring:** the report shows which accounts and facts contribute to exposure.
3. **Measurable remediation:** the tool computes a minimum-cost removal plan and re-scores the result.

### Demo plan (three acts and a close)

| Act | Time | What the audience sees |
|---|---|---|
| What they see | 5 min | A consented or synthetic persona, their public footprint, the PES, and the accounts that contribute to it |
| Why it matters | 7 min | Two open themes, one closed theme, the public hooks, and the provenance behind each claim |
| What to do | 8 min | A remediation option, the facts it removes, the themes that close, and the PES before and after |
| Close | 5 min | Architecture, validation, limitations, ethics, and roadmap |

The "oh" moment is the closed theme after remediation. That is the moment the tool stops being a dashboard and becomes a decision aid.

## What must be true before submitting

- A demo sized for the confirmed Arsenal slot, rehearsed against a 25-minute working target and run offline from a deterministic fixture.
- An evidence ledger that makes every claim traceable during the demo.
- A small evaluation with consenting profiles: fact precision, theme agreement, narrative faithfulness, and time to report.
- A recorded video backup in case the live demo fails.
- An abstract and rehearsal built around remediation, not around phishing copy.
- A clear ethics and limitations section, including what PES does not predict.
- No claim of calibrated accuracy or guaranteed acceptance.

## Claims to avoid

- "AI-powered phishing tool."
- "Find anyone's personal data."
- "Rank employee risk."
- "Predict who will be phished."
- "Replace penetration testing."
- "Generate a ready-to-send phishing email."
- "Validated at internet scale."

These claims misstate the tool, invite the wrong audience, and create avoidable legal and ethical risk.

## Open decisions

1. Which primary persona to lead with: high-risk individual, security awareness, or education.
2. Whether to add a structured **pretext anatomy** view to the report before building the Arsenal demo.
3. Whether the evaluation will use consenting real profiles, synthetic personas, or both.
4. Whether the commercial product, if any, uses a neutral name separate from PMIYC.
5. Which remediation story becomes the canonical demo: campus, community, or work.

## Positioning test

The positioning is working if a reviewer can repeat these three sentences after the demo:

- "It shows the public facts that make a phishing pretext believable."
- "It computes the cheapest way to remove them."
- "It proves the reduction by re-scoring."

If the reviewer instead asks for a sample phishing email, the demo has drifted back to the wrong frame.

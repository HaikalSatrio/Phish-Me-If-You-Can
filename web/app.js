"use strict";

const $ = (id) => document.getElementById(id);
const state = {
  token: "",
  view: null,
  selected: "",
  detail: "sources",
  draft: new Map(),
  original: new Map(),
  // Unsaved claim decisions: relation ID -> ACCEPT, REJECT or PENDING.
  claimDraft: new Map(),
  // Unsaved answers about details: "category|value" -> {category, value, decision}.
  factDraft: new Map(),
  job: null,
  timer: null,
  pending: null,
  story: { step: 0, values: ["", "", ""] },
  freshFacts: new Set(),
  graphHidden: new Set(),
  graphSelected: null,
};
const decisions = {
  PENDING: "Not reviewed",
  CONFIRM: "Confirmed",
  REJECT: "Rejected",
  UNSURE: "Unsure",
};
const claimDecisions = {
  PENDING: "Not reviewed",
  ACCEPT: "Accepted",
  REJECT: "Rejected",
};
const platforms = {
  instagram: "Instagram",
  github: "GitHub",
  linkedin: "LinkedIn",
  x: "X / Twitter",
  facebook: "Facebook",
  bluesky: "Bluesky",
  devto: "DEV Community",
  threads: "Threads",
  tiktok: "TikTok",
  youtube: "YouTube",
  reddit: "Reddit",
  pinterest: "Pinterest",
  web: "Public website",
};
function node(tag, className, text) {
  const n = document.createElement(tag);
  if (className) n.className = className;
  if (text !== undefined) n.textContent = text;
  return n;
}
function clear(n) {
  n.replaceChildren();
  return n;
}
function toast(message, error = false) {
  const n = $("toast");
  n.textContent = message;
  n.classList.toggle("error", error);
  n.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => {
    n.hidden = true;
  }, 6500);
}
function readableDate(value) {
  if (!value) return "Time unavailable";
  const d = new Date(value);
  return Number.isNaN(d.getTime())
    ? value
    : d.toLocaleString("en-US", { dateStyle: "medium", timeStyle: "short" });
}
function host(value) {
  try {
    return new URL(value).hostname.replace(/^www\./, "");
  } catch {
    return value || "Source unavailable";
  }
}
function platform(value) {
  const h = host(value);
  for (const [name, domain] of [
    ["instagram", "instagram.com"],
    ["github", "github.com"],
    ["linkedin", "linkedin.com"],
    ["x", "x.com"],
    ["x", "twitter.com"],
    ["bluesky", "bsky.app"],
    ["devto", "dev.to"],
    ["facebook", "facebook.com"],
    ["threads", "threads.com"],
    ["threads", "threads.net"],
    ["youtube", "youtube.com"],
    ["tiktok", "tiktok.com"],
    ["reddit", "reddit.com"],
    ["pinterest", "pinterest.com"],
  ]) {
    if (h === domain || h.endsWith("." + domain)) return name;
  }
  return "web";
}
function safeLink(value, label) {
  const a = node("a", "", label || value);
  try {
    const u = new URL(value);
    if (!["https:", "http:"].includes(u.protocol) || u.username || u.password)
      throw Error();
    a.href = u.href;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
  } catch {
    a.removeAttribute("href");
  }
  return a;
}
async function api(path, options = {}) {
  const headers = { ...(options.headers || {}) };
  if (options.method && options.method !== "GET") {
    headers["Content-Type"] = "application/json";
    headers["X-PMIYC-Token"] = state.token;
  }
  const response = await fetch(path, {
    ...options,
    headers,
    cache: "no-store",
  });
  let data;
  try {
    data = await response.json();
  } catch {
    throw Error("Could not read the server response.");
  }
  if (!response.ok) {
    const error = Error(data.error || `Request failed (${response.status}).`);
    error.status = response.status;
    throw error;
  }
  return data;
}
function changed() {
  let n = 0;
  for (const [id, d] of state.draft) if (d !== state.original.get(id)) n++;
  return n;
}
// PES needs saved confirmations and enough completed sources; the note names
// whichever condition is missing so an empty score is never unexplained.
function renderPES() {
  if (!state.view) return;
  const r = state.view.report;
  const percent = (v) => `${Math.round(v * 100)}%`;
  const accepted = Object.values(r.identity_states || {}).filter(
    (s) => s === "ACCEPTED",
  ).length;
  const b = state.view.briefing || {};
  $("pesValue").textContent = b.scored ? b.level : "—";
  $("pesValue").className = b.scored ? `level-${b.level_key}` : "";
  let note = b.scored ? `Score ${b.score} out of 100 · experimental` : "";
  const unread = r.excluded_coverage
    ? r.excluded_coverage.total - r.excluded_coverage.completed
    : 0;
  if (b.scored && unread)
    note = `Score ${b.score} out of 100 · ${unread} of ${r.excluded_coverage.total} pages couldn't be read, so it may be low`;
  if (changed()) note = "Save your review to update this";
  else if (r.pes == null && !accepted) note = "Confirm your pages first";
  else if (r.pes == null && r.coverage < r.minimum_coverage)
    note = `Only ${percent(r.coverage)} of searches finished; search again later`;
  else if (r.pes == null) note = "No personal details found yet";
  $("pesNote").textContent = note;
  // The report reads the saved snapshot, so unsaved decisions would not
  // appear in it.
  const report = $("openReport");
  report.setAttribute("aria-disabled", String(changed() > 0));
  report.title = changed() ? "Save the review first; the report reads the saved snapshot" : "Printable report of the saved snapshot";
  renderBriefing();
  renderPESBreakdown();
  renderScenarios();
  renderRemediation();
}
// The briefing is written by the server from the saved snapshot in plain
// words; the technical panels below it keep the score's internals.
function renderBriefing() {
  const b = state.view?.briefing;
  const hide = !b?.headline || changed() > 0;
  $("briefing").hidden = hide;
  $("technicalDetails").hidden = !state.view?.report?.attributions || changed() > 0;
  if (hide) return;
  $("briefVerdict").className = `brief-verdict${b.scored ? ` level-${b.level_key}` : ""}`;
  const level = clear($("briefLevel"));
  if (b.scored)
    level.append(
      node("span", `badge level-${b.level_key}`, `${b.level} exposure`),
      node("span", "muted", ` score ${b.score} out of 100`),
    );
  level.hidden = !b.scored;
  $("briefHeadline").textContent = b.headline;
  $("briefContext").textContent = b.context;
  $("briefNext").textContent = b.next ? `What to do next: ${b.next}` : "";
  $("briefNext").hidden = !b.next;
  $("briefCaveat").textContent = b.caveat;
  const confirm = clear($("briefConfirm"));
  if (b.confirm) {
    const go = node("button", "button quiet", "Check them");
    go.type = "button";
    go.addEventListener("click", () =>
      $("factsBlock").scrollIntoView({ behavior: "smooth", block: "start" }),
    );
    confirm.append(node("span", "", `${b.confirm} `), go);
  }
  confirm.hidden = !b.confirm;
  const pub = clear($("briefPublic"));
  if (b.public)
    pub.append(
      node("strong", "", "In the public eye: "),
      node("span", "", b.public),
    );
  pub.hidden = !b.public;

  const findings = clear($("briefFindings"));
  for (const f of b.findings || []) {
    const li = node("li");
    const head = node("div", "brief-row-head");
    head.append(node("strong", "", f.title), node("span", `badge impact-${f.impact_key}`, `${f.impact} effect`));
    li.append(head, node("p", "brief-values", f.values), node("p", "", f.why), node("small", "muted", f.where));
    findings.append(li);
  }
  $("briefFindingsBlock").hidden = !findings.children.length;

  const messages = clear($("briefMessages"));
  for (const m of b.messages || []) {
    const li = node("li", m.possible ? "possible" : "");
    const head = node("div", "brief-row-head");
    head.append(node("strong", "", m.title), node("span", "brief-status", m.status));
    li.append(head, node("small", "muted", m.description), node("p", "", m.why));
    messages.append(li);
  }
  $("briefMessagesBlock").hidden = !messages.children.length;

  const steps = clear($("briefSteps"));
  for (const s of b.steps || []) {
    const li = node("li");
    const text = node("p");
    text.append(node("strong", "", s.text), s.reason ? ` ${s.reason}` : "");
    li.append(text);
    if (s.places?.length) {
      const places = node("ul", "brief-places");
      for (const p of s.places) {
        const item = node("li");
        item.append(p.url ? safeLink(p.url, p.name) : node("span", "", p.name), node("small", "muted", ` · ${p.kind}`));
        places.append(item);
      }
      li.append(places);
    }
    steps.append(li);
  }
  $("briefOutcome").textContent = b.outcome || "";
  $("briefOutcome").hidden = !b.outcome;
  $("briefStepsBlock").hidden = !steps.children.length && !b.outcome;
  renderFacts();
}

// A detail's saved answer, from its status in the view.
const factAnswer = { mine: "MINE", not_mine: "NOT_MINE" };
const factKey = (f) => `${f.category}|${f.value}`;
function placeList(places, limit = 3) {
  const list = node("ul", "brief-places");
  for (const p of places.slice(0, limit)) {
    const item = node("li");
    item.append(
      p.url ? safeLink(p.url, p.name) : node("span", "", p.name),
      node("small", "muted", ` · ${p.kind}`),
    );
    list.append(item);
  }
  if (places.length > limit) {
    const more = node("li", "muted", `and ${plural(places.length - limit, "more page")}`);
    more.title = places.slice(limit).map((p) => p.name).join("\n");
    list.append(more);
  }
  return list;
}
function factRow(f) {
  const key = factKey(f);
  const saved = factAnswer[f.status] || "";
  const draft = state.factDraft.get(key)?.decision;
  const current = draft === "PENDING" ? "" : draft || saved;
  const li = node(
    "li",
    `fact-row status-${f.status}${current === "NOT_MINE" ? " rejected" : ""}`,
  );
  const head = node("div", "brief-row-head");
  head.append(node("strong", "", f.value), node("span", "muted", f.label));
  li.append(head);
  if (f.note) li.append(node("p", "", f.note));
  if (f.quote && f.quote !== f.value)
    li.append(node("small", "muted fact-quote", `“${f.quote}”`));
  if (f.places?.length) li.append(placeList(f.places));
  const choices = node("div", "claim-decisions");
  choices.setAttribute("aria-label", `Is ${f.value} yours?`);
  const options =
    f.status === "needs_confirmation"
      ? [
          ["MINE", "Yes, it's mine"],
          ["NOT_MINE", "Not mine"],
        ]
      : [["NOT_MINE", "Not mine"]];
  if (saved) options.push(["PENDING", "Undo my answer"]);
  for (const [value, label] of options) {
    const chosen = value === "PENDING" ? draft === "PENDING" : current === value;
    const button = node("button", `decision-button${chosen ? " chosen" : ""}`, label);
    button.type = "button";
    button.setAttribute("aria-pressed", String(chosen));
    button.addEventListener("click", () => {
      const back = value === saved || (value === "PENDING" && !saved) || chosen;
      if (back) state.factDraft.delete(key);
      else state.factDraft.set(key, { category: f.category, value: f.value, decision: value });
      renderBriefing();
    });
    choices.append(button);
  }
  if (draft) choices.append(node("small", "muted", "draft"));
  li.append(choices);
  return li;
}
function renderFacts() {
  const facts = state.view?.facts || [];
  const ask = clear($("factAsk"));
  const rest = clear($("factRest"));
  for (const f of facts)
    (f.status === "needs_confirmation" ? ask : rest).append(factRow(f));
  const others = rest.children.length;
  $("factMoreTitle").textContent = ask.children.length
    ? `All other details (${others})`
    : `All details (${others})`;
  $("factMore").hidden = !others;
  // With nothing to ask, a closed fold under the heading looks like an empty
  // section; show the list itself.
  if (
    !ask.children.length ||
    [...state.factDraft.keys()].some((k) =>
      facts.some((f) => factKey(f) === k && f.status !== "needs_confirmation"),
    )
  )
    $("factMore").open = true;
  $("factsBlock").hidden = !facts.length;
  const n = state.factDraft.size;
  $("factDraftBar").hidden = !n;
  $("factDraftCount").textContent = n ? `${plural(n, "answer")} not saved yet` : "";
}
// Shapley values split the PES among facts and accounts; they add up to the
// score, so each row reads as "points of PES this item accounts for".
const PES_ROWS = 6;
function accountName(id) {
  const card = state.view.cards.find((c) => c.candidate_id === id);
  return card?.name || card?.title || host(card?.url || "") || id;
}
function renderPESBreakdown() {
  const a = state.view?.report?.attributions;
  $("pesBreakdown").hidden = !a || changed() > 0;
  if (!a) return;
  const points = (v) =>
    `${v > 0 ? "+" : v < 0 ? "−" : ""}${Math.abs(v).toLocaleString("en-US", { maximumFractionDigits: 1, minimumFractionDigits: 1 })}`;
  const fill = (list, items, label, detail) => {
    clear(list);
    const largest = Math.max(...items.map((i) => Math.abs(i.shapley)), 0.0001);
    for (const item of items.slice(0, PES_ROWS)) {
      const row = node("li", item.shapley < 0 ? "negative" : "");
      const text = node("div", "pes-row-text");
      text.append(node("strong", "", label(item)), node("small", "muted", detail(item)));
      const bar = node("span", "pes-bar");
      bar.style.setProperty("--share", `${(Math.abs(item.shapley) / largest) * 100}%`);
      row.append(text, bar, node("span", "pes-points", points(item.shapley)));
      row.title = `Contribution ${item.shapley} score points · evidence ${item.evidence_ids.join(", ")}`;
      list.append(row);
    }
    if (items.length > PES_ROWS)
      list.append(node("li", "pes-more muted", `+${items.length - PES_ROWS} more`));
  };
  fill(
    $("pesFacts"),
    a.facts,
    (f) => f.value,
    (f) =>
      `${GRAPH_TYPES[f.category] || f.category} · ${f.source === "derived" ? "clue" : "observed"} · ${accountName(f.candidate_id)}`,
  );
  fill($("pesAccounts"), a.accounts, (x) => accountName(x.id), (x) => `${x.evidence_ids.length} evidence items`);
  const total = `Total exposure score ${Number(state.view.report.pes).toLocaleString("en-US", { maximumFractionDigits: 2 })}`;
  $("pesMethod").textContent =
    a.method === "exact"
      ? `${total} · the rows add up to it`
      : `${total} · estimated from ${a.samples.toLocaleString("en-US")} orderings; the rows add up to it`;
}
// Remediation options are minimal cuts: hiding every fact in the listed
// categories leaves each scenario below the policy threshold.
const SCENARIO_NAMES = {
  work_related_request: "Work-related request",
  community_event: "Community event invite",
  campus_request: "Campus request",
};
const SCENARIO_HINTS = {
  work_related_request: "A message that poses as a colleague, client or employer.",
  community_event: "An invitation tied to a hobby, community or event.",
  campus_request: "A message that poses as the campus, a lecturer or classmates.",
};
const scenarioName = (id) => SCENARIO_NAMES[id] || id.replaceAll("_", " ");
// Scenario mapping: each pretext class needs a set of fact categories; the
// report says which ones the confirmed accounts already reveal.
function renderScenarios() {
  const r = state.view?.report;
  const list = r?.scenarios || [];
  const accepted = Object.values(r?.identity_states || {}).includes("ACCEPTED");
  $("scenarios").hidden = !list.length || !accepted || changed() > 0;
  if ($("scenarios").hidden) return;
  const threshold = r.remediation?.scenario_threshold ?? 0.5;
  const ordered = [...list].sort((a, b) => b.support - a.support || a.id.localeCompare(b.id));
  const open = ordered.filter((s) => s.support >= threshold).length;
  $("scenariosNote").textContent = `${open} of ${list.length} open · attack stories are generated only for open themes · open means ${Math.round(threshold * 100)}% or more of the prerequisites are public`;
  const target = $("scenarioList");
  clear(target);
  for (const s of ordered) {
    const isOpen = s.support >= threshold;
    const li = node("li", isOpen ? "open" : "");
    const head = node("div", "scenario-head");
    head.append(
      node("strong", "", scenarioName(s.id)),
      node("span", "scenario-state", `${isOpen ? "Open" : "Closed"} · ${Math.round(s.support * 100)}%`),
    );
    const needs = node("ul", "scenario-needs");
    for (const c of s.met || []) {
      const chip = node("li", "met", `✓ ${GRAPH_TYPES[c] || c.replaceAll("_", " ")}`);
      chip.title = "Public in the confirmed accounts";
      needs.append(chip);
    }
    for (const c of s.missing) {
      const chip = node("li", "", GRAPH_TYPES[c] || c.replaceAll("_", " "));
      chip.title = "Not found in the confirmed accounts";
      needs.append(chip);
    }
    li.append(head, node("p", "muted", SCENARIO_HINTS[s.id] || ""), needs);
    // Name the exact public values behind a theme, so the reader can see why
    // the pretext is specific even when no model narrative is available.
    const facts = r.attributions?.facts || [];
    const met = new Set(s.met || []);
    const seen = new Set();
    const hooks = [];
    for (const f of facts) {
      const value = (f.value || "").trim();
      if (!met.has(f.category) || !value) continue;
      const key = `${f.category}|${value.toLowerCase()}`;
      if (seen.has(key)) continue;
      seen.add(key);
      hooks.push(`${value} (${GRAPH_TYPES[f.category] || f.category.replaceAll("_", " ")})`);
      if (hooks.length === 6) break;
    }
    if (hooks.length) {
      const row = node("p", "scenario-facts");
      row.append(node("span", "small muted", "Public hooks: "));
      for (const hook of hooks) row.append(node("span", "fact-chip", hook));
      li.append(row);
    }
    if (!isOpen && (s.missing || []).length) {
      const missing = s.missing
        .map((c) => GRAPH_TYPES[c] || c.replaceAll("_", " "))
        .join(", ");
      li.append(
        node(
          "p",
          "small muted",
          `No attack story is generated for a closed theme. It still needs ${missing}.`,
        ),
      );
    }
    li.title = s.evidence_ids.length ? `Evidence: ${s.evidence_ids.join(", ")}` : "No supporting evidence";
    target.append(li);
  }
}
function renderRemediation() {
  const m = state.view?.report?.remediation;
  $("remediation").hidden = !m || changed() > 0;
  if (!m) return;
  const scenario = scenarioName;
  const category = (c) => GRAPH_TYPES[c] || c.replaceAll("_", " ");
  const score = (v) => Number(v).toLocaleString("en-US", { maximumFractionDigits: 1, minimumFractionDigits: 1 });
  const threshold = `${Math.round(m.scenario_threshold * 100)}%`;
  $("remediationMethod").textContent =
    m.method === "exact" ? "Cheapest combinations found" : "Too many categories to calculate exactly";
  $("remediationOpen").textContent = m.open_scenarios.length
    ? `Open at ${threshold} or more of their prerequisites: ${m.open_scenarios.map(scenario).join(", ")}.`
    : `No scenario reaches ${threshold} of its prerequisites; nothing needs hiding under this policy.`;
  const list = $("remediationOptions");
  clear(list);
  m.options.forEach((o, i) => {
    const row = node("li", i === 0 ? "best" : "");
    const head = node("div", "remediation-head");
    head.append(
      node("strong", "", `Hide ${o.categories.map(category).join(" + ")}`),
      node("span", "remediation-score", `PES ${score(m.pes_before)} → ${score(o.pes_after)}`),
    );
    // The same value on several pages is hidden on each of them; list it
    // once with the places it appears.
    const groups = new Map();
    for (const a of o.actions) {
      const key = `${a.category}|${a.value.toLowerCase()}`;
      if (!groups.has(key)) groups.set(key, { value: a.value, category: a.category, places: [] });
      groups.get(key).places.push(a);
    }
    const facts = node("ul", "remediation-facts");
    for (const g of groups.values()) {
      const li = node("li");
      const where = g.places.map((p) => accountName(p.candidate_id)).join("; ");
      li.append(
        node("span", "", g.value),
        node("small", "muted", ` · ${g.places.length > 1 ? `${g.places.length} places: ` : ""}${where}`),
      );
      li.title = g.places
        .map((p) => `${category(p.category)} · ${p.source === "derived" ? "clue" : "observed"} · cost ${p.cost} · evidence ${p.evidence_ids.join(", ")}`)
        .join(" | ");
      facts.append(li);
    }
    const after = Object.entries(o.scenario_support_after)
      .map(([id, s]) => `${scenario(id)} ${Math.round(s * 100)}%`)
      .join(" · ");
    row.append(
      head,
      facts,
      node("small", "muted", `${groups.size} facts in ${o.actions.length} places · cost ${score(o.cost)} · after: ${after}`),
    );
    list.append(row);
  });
}
function updateDraftBar() {
  renderPES();
  const count = changed();
  $("draftSummary").textContent = count
    ? `${count} decisions ready to save`
    : "No identity decisions changed";
  $("saveReview").disabled = !count;
}
function queryKind() {
  const q =
    state.story.step === 0 ? $("query").value.trim() : state.story.values[0];
  $("platformPanel").hidden = !q.startsWith("@");
  $("queryPlatform").required = q.startsWith("@");
  let label = "Public sources. Every connection is open to review.";
  if (/^https?:\/\//.test(q)) label = "Clue: public source URL";
  else if (q.startsWith("@"))
    label = "Clue: username · select a platform below";
  else if (q.includes("@") && !q.includes(":"))
    label = "Clue: exact public email";
  else if (q.includes(":")) label = "Clue: known account";
  else if (q) label = "Clue: public search name";
  $("queryKind").textContent = label;
}
function collectInput() {
  const query = state.story.values[0];

  const organizations = $("organizations")
    .value.split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
  if (organizations.length > 4)
    throw Error("Use up to four related organizations.");
  return {
    query,
    platform: $("queryPlatform").value,
    company: state.story.values[1],
    location: state.story.values[2],
    organizations,
    discover_accounts: $("discoverAccounts").checked,
  };
}

async function openCase(id) {
  if (
    (changed() || state.claimDraft.size || state.factDraft.size) &&
    !window.confirm("You have unsaved decisions. Discard this draft?")
  )
    return;
  state.claimDraft = new Map();
  state.factDraft = new Map();
  const view = await api(`/api/cases/${encodeURIComponent(id)}`);
  state.view = view;
  state.freshFacts = new Set();
  state.graphSelected = null;
  // With no confirmed account the confirmed-only map is empty, so start
  // from all candidates; once identities are confirmed, start from those.
  $("includeUnconfirmed").checked = !graphCounts(view.confirmed_graph).accounts;
  state.draft = new Map(view.cards.map((c) => [c.candidate_id, c.decision]));
  state.original = new Map(state.draft);
  state.selected =
    (view.cards.find((c) => c.linked_from) || view.cards[0] || {})
      .candidate_id || "";
  state.story = { step: 0, values: [view.title, "", ""] };
  showStoryStep(false);
  document.body.classList.add("has-case");
  $("workspace").hidden = false;
  $("demoBanner").hidden = !view.demo;
  $("caseTitle").textContent = view.title;
  const snapshot = view.snapshot;
  const session = snapshot.search;
  $("caseSubtitle").textContent =
    `${view.demo ? "Synthetic review data" : session ? "Public source collection results" : "Imported snapshot"}${session?.updated_at ? " · " + readableDate(session.updated_at) : ""}`;
  $("downloadCase").href = `/api/cases/${encodeURIComponent(id)}/download`;
  $("openReport").href = `/api/cases/${encodeURIComponent(id)}/report`;
  $("candidateCount").textContent = view.cards.length;
  const sources = new Set(
    (snapshot.evidence || []).flatMap((e) =>
      (e.sources || []).map((s) => host(s.url)),
    ),
  );
  $("sourceCount").textContent = sources.size;
  $("confirmedCount").textContent = view.cards.filter(
    (c) => c.decision === "CONFIRM",
  ).length;
  renderPES();
  $("candidateFilter").value = "all";
  renderCandidates();
  renderDetail();
  renderGraph();
  renderDiagnostics();
  updateDraftBar();
  renderQuestion();
  await refreshHistoryCount();
}
function renderCandidates() {
  if (!state.view) return;
  const list = clear($("candidateList"));
  const filter = $("candidateFilter").value;
  const relevance = state.view.relevance || {};
  const rank = { likely: 0, possible: 1, unlikely: 2 };
  // Saved decisions, not drafts, set the order, so cards do not jump on click.
  const order = (c) =>
    (c.decision === "CONFIRM" ? 0 : 10) +
    (rank[relevance[c.candidate_id]?.level] ?? 3);
  const cards = state.view.cards
    .filter((c) =>
      filter === "all"
        ? true
        : filter === "likely"
          ? relevance[c.candidate_id]?.level === "likely"
          : (state.draft.get(c.candidate_id) || c.decision) === filter,
    )
    .map((c, i) => [c, i])
    .sort((a, b) => order(a[0]) - order(b[0]) || a[1] - b[1])
    .map(([c]) => c);
  $("noCandidates").hidden = !!cards.length;
  for (const card of cards) {
    const p = platform(card.url);
    const decision = state.draft.get(card.candidate_id) || card.decision;
    const item = node(
      "article",
      "candidate-card" +
        (card.candidate_id === state.selected ? " selected" : ""),
    );
    const open = node("button", "candidate-open");
    open.type = "button";
    open.setAttribute(
      "aria-pressed",
      String(card.candidate_id === state.selected),
    );
    const avatar = node(
      "span",
      "avatar " + p,
      p === "web"
        ? "W"
        : p === "instagram"
          ? "IG"
          : p === "github"
            ? "GH"
            : (platforms[p] || p).slice(0, 2).toUpperCase(),
    );
    const summary = node("span", "candidate-summary");
    summary.append(
      node("strong", "", card.name || card.title || host(card.url)),
      node("span", "account-label", platforms[p] + " · " + host(card.url)),
    );
    if (card.linked_from)
      summary.append(
        node("span", "origin", "Linked from " + host(card.linked_from)),
      );
    else
      summary.append(
        node(
          "span",
          "origin",
          state.view.demo
            ? "Source in a synthetic fixture"
            : "Candidate from public sources",
        ),
      );
    const level = relevance[card.candidate_id]?.level;
    if (level && decision !== "CONFIRM")
      summary.append(
        node(
          "span",
          "relevance-pill " + level,
          {
            likely: "Likely related",
            possible: "Possibly related",
            unlikely: "Weak match",
          }[level],
        ),
      );
    const pill = node(
      "span",
      "status-pill" +
        (decision === "CONFIRM"
          ? " confirmed"
          : decision === "REJECT"
            ? " rejected"
            : decision === "UNSURE"
              ? " unsure"
              : ""),
      (decisions[decision] || decision) +
        (decision !== state.original.get(card.candidate_id) ? " (draft)" : ""),
    );
    open.append(avatar, summary, pill);
    open.addEventListener("click", () => {
      state.selected = card.candidate_id;
      renderCandidates();
      renderDetail();
    });
    item.append(open);
    if (card.candidate_id === state.selected) {
      const choices = node("div", "candidate-decisions");
      choices.setAttribute("aria-label", "Identity decisions");
      for (const [value, label] of [
        ["CONFIRM", "Belongs to subject"],
        ["REJECT", "Not the subject"],
        ["UNSURE", "Unsure"],
      ]) {
        const button = node(
          "button",
          "decision-button" + (decision === value ? " chosen" : ""),
          label,
        );
        button.type = "button";
        button.setAttribute("aria-pressed", String(decision === value));
        button.addEventListener("click", () => {
          state.draft.set(
            card.candidate_id,
            decision === value ? "PENDING" : value,
          );
          renderCandidates();
          renderDetail();
          updateDraftBar();
        });
        choices.append(button);
      }
      item.append(choices);
    }
    list.append(item);
  }
}
function sourceMeta(container, sources) {
  for (const s of sources || []) {
    container.append(
      safeLink(s.url, host(s.url)),
      node("p", "source-meta", readableDate(s.observed_at)),
    );
    if (s.response_sha256) {
      const details = node("details");
      details.append(
        node("summary", "", "Source response hash"),
        node("pre", "", s.response_sha256),
      );
      container.append(details);
    }
  }
}
// One extracted claim with its quote, sources and review buttons. Decisions
// stay a draft until saved with a reason, like identity decisions.
function claimRow(claim) {
  const draft = state.claimDraft.get(claim.relation_id);
  const decision = draft || claim.review;
  const row = node(
    "section",
    "source-card claim-card" + (decision === "REJECT" ? " rejected" : ""),
  );
  row.dataset.relation = claim.relation_id;
  row.append(
    node("p", "claim-kind", claim.kind),
    node(
      "h4",
      "",
      [claim.role, claim.organization].filter(Boolean).join(" · ") ||
        "Source claim",
    ),
    node(
      "p",
      "source-meta",
      `${claim.temporal} · ${claimDecisions[decision] || decision}${draft ? " (draft)" : ""}`,
    ),
    node("blockquote", "", claim.quote),
  );
  if (claim.subject_quote)
    row.append(node("p", "source-meta", `Name in source: “${claim.subject_quote}”`));
  sourceMeta(row, claim.sources);
  const choices = node("div", "claim-decisions");
  choices.setAttribute("aria-label", "Claim decision");
  for (const [value, label] of [
    ["ACCEPT", "Quote supports it"],
    ["REJECT", "Not supported"],
    ["PENDING", "Not reviewed"],
  ]) {
    const button = node(
      "button",
      "decision-button" + (decision === value ? " chosen" : ""),
      label,
    );
    button.type = "button";
    button.dataset.decision = value;
    button.setAttribute("aria-pressed", String(decision === value));
    button.addEventListener("click", () => {
      if (value === claim.review) state.claimDraft.delete(claim.relation_id);
      else state.claimDraft.set(claim.relation_id, value);
      renderDetail();
    });
    choices.append(button);
  }
  row.append(choices);
  return row;
}
function renderClaims(content, card) {
  const rejected = card.rejected_claims || [];
  if (!card.claims?.length && !rejected.length) {
    content.append(
      node(
        "p",
        "empty-detail",
        "No employment or education claims were extracted from this source.",
      ),
    );
    return;
  }
  content.append(
    node(
      "p",
      "source-note",
      "These claims reflect source statements. Check that each quote supports the role, organization and period. Accepted claims fill the profile summary; they are not verified facts and do not change PES.",
    ),
  );
  const pending = state.claimDraft.size;
  if (pending) {
    const bar = node("div", "claim-draft-bar");
    const save = node("button", "button primary", "Save claim review");
    save.type = "button";
    save.id = "saveClaims";
    save.addEventListener("click", () => {
      $("claimForm").reset();
      $("claimDialog").showModal();
    });
    const discard = node("button", "text-button", "Discard");
    discard.type = "button";
    discard.addEventListener("click", () => {
      state.claimDraft.clear();
      renderDetail();
    });
    bar.append(
      node("strong", "", `${plural(pending, "claim decision")} ready to save`),
      discard,
      save,
    );
    content.append(bar);
  }
  for (const claim of card.claims || []) content.append(claimRow(claim));
  if (rejected.length) {
    const details = node("details", "rejected-claims");
    details.open = rejected.some((c) => state.claimDraft.has(c.relation_id));
    details.append(
      node("summary", "", `Rejected claims (${rejected.length})`),
      ...rejected.map(claimRow),
    );
    content.append(details);
  }
}
function renderDetail() {
  const content = clear($("evidenceContent"));
  const card = state.view?.cards.find((c) => c.candidate_id === state.selected);
  $("evidenceTitle").textContent =
    card?.name || card?.title || "No candidates yet";
  $("evidenceSubtitle").textContent = card
    ? platforms[platform(card.url)]
    : "Add a public clue to continue.";
  if (!card) {
    content.append(
      node(
        "p",
        "empty-detail",
        "The diagnostics below explain collection results without candidates.",
      ),
    );
    return;
  }
  if (state.detail === "claims") {
    renderClaims(content, card);
    return;
  }
  if (state.detail === "trail") {
    const steps = state.view.snapshot.search?.research || [];
    const related = steps.filter(
      (s) =>
        s.url === card.url ||
        s.from_url === card.linked_from ||
        s.url === card.linked_from,
    );
    if (!related.length) {
      content.append(
        node(
          "p",
          "empty-detail",
          "No additional research steps for this candidate. Check the Sources tab.",
        ),
      );
      return;
    }
    for (const step of related) {
      const row = node("section", "trail-step");
      row.append(
        node("strong", "", step.action.replaceAll("_", " ")),
        node("p", "", `${step.status} · ${step.requests} request`),
        node("p", "", step.reason),
      );
      if (step.from_url) row.append(node("p", "", "From: " + step.from_url));
      if (step.url) row.append(safeLink(step.url));
      content.append(row);
    }
    return;
  }
  content.append(
    node(
      "p",
      "source-note",
      card.linked_from
        ? "This link is a source clue. Common account ownership is unverified."
        : "Profile names and details are source statements, not identity confirmation.",
    ),
  );
  if (card.linked_from) {
    const origin = node("section", "source-card");
    origin.append(
      node("h4", "", "Discovery origin"),
      safeLink(card.linked_from),
      node(
        "p",
        "source-meta",
        card.discovery_basis || "Public connection awaiting review",
      ),
    );
    for (const proof of card.link_evidence || []) {
      sourceMeta(origin, proof.sources);
      const details = node("details");
      details.append(
        node("summary", "", "View the original link quotation"),
        node("pre", "", proof.quote),
        node("p", "source-meta", "Evidence: " + proof.evidence_id),
      );
      origin.append(details);
    }
    content.append(origin);
  }
  const profileRow = node("section", "source-card");
  profileRow.append(node("h4", "", "Candidate page"), safeLink(card.url));
  content.append(profileRow);
  const why = state.view.relevance?.[card.candidate_id];
  if (why && card.decision !== "CONFIRM") {
    const row = node("section", "source-card relevance-card");
    row.append(
      node(
        "h4",
        "",
        {
          likely: "Likely related",
          possible: "Possibly related",
          unlikely: "Weak match",
        }[why.level] || "Relevance",
      ),
    );
    const list = node("ul", "relevance-reasons");
    for (const reason of why.reasons || []) list.append(node("li", "", reason));
    row.append(
      list,
      node(
        "p",
        "source-meta",
        "This only orders the list by the clues the page repeats. It does not decide who the page belongs to.",
      ),
    );
    content.append(row);
  }
  if (!state.view.demo) content.append(deeperSearchCard(card));
  const first = ["page_email", "page_account"];
  const observations = (state.view.snapshot.evidence || [])
    .filter(
      (e) =>
        e.candidate_id === card.candidate_id &&
        ![
          "profile_links",
          "page_links",
          "indexed_url",
          "name",
          "username",
          "profile_display_name",
        ].includes(e.type),
    )
    .sort(
      (a, b) =>
        Number(first.includes(b.type)) - Number(first.includes(a.type)),
    );
  for (const e of observations.slice(0, 12)) {
    const row = node("section", "source-card");
    row.append(
      node(
        "h4",
        "",
        {
          page_title: "Page title",
          search_title: "Index title",
          page_description: "Page description",
          search_snippet: "Index snippet",
          page_text: "Source text",
          profile_description: "Profile bio",
          page_email: "Email next to the name on this page",
          page_account: "Account link next to the name on this page",
        }[e.type] || e.type,
      ),
    );
    if (e.type === "page_account") {
      row.append(
        safeLink(e.value),
        node(
          "p",
          "source-meta",
          "Seen beside the subject's name. Ownership is unverified; the account is added as its own candidate when it can be opened.",
        ),
      );
    } else if (e.type === "page_email") {
      row.append(
        node("blockquote", "", e.value),
        node(
          "p",
          "source-meta",
          "Seen beside the subject's name. It may be a personal, shared, or office address.",
        ),
      );
    } else if (e.type === "page_text") {
      const details = node("details");
      details.append(
        node("summary", "", "Read collected text"),
        node("pre", "", e.value),
      );
      row.append(details);
    } else row.append(node("blockquote", "", e.value));
    sourceMeta(row, e.sources);
    content.append(row);
  }
}
function deeperSearchCard(card) {
  const section = node("section", "source-card deeper-search");
  section.append(node("h4", "", "Search deeper"));
  const decision = state.draft.get(card.candidate_id) || card.decision;
  if (decision !== "CONFIRM") {
    section.append(
      node(
        "p",
        "source-meta",
        "Choose “Belongs to subject” to search again with this person's name and organization.",
      ),
    );
    return section;
  }
  const button = node(
    "button",
    "button quiet",
    "Search again with this person's details",
  );
  button.type = "button";
  button.disabled = Boolean(state.job);
  button.addEventListener("click", () => openDeeperSearch(card));
  section.append(
    node(
      "p",
      "source-meta",
      "Searches the name together with this person's organization, and follows this page and the accounts it links to. New results are added to this case, your decisions are kept, and new candidates wait for your review.",
    ),
    button,
  );
  return section;
}
function snapshotCandidate(card) {
  return (
    (state.view.snapshot.candidates || []).find(
      (c) => c.id === card.candidate_id,
    ) || {}
  );
}
function uniqueClues(values, limit = 6) {
  const seen = new Set();
  const out = [];
  for (const raw of values) {
    const value = (raw || "").replace(/\s+/g, " ").trim();
    const key = value.toLowerCase();
    if (!value || value.length > 150 || seen.has(key)) continue;
    seen.add(key);
    out.push(value);
  }
  return out.slice(0, limit);
}
// Splits page and index titles such as "Mira - Data Science Program -
// School of Computing Orbit University" into organization and unit clues. The operator
// still chooses what to search.
function titleClues(card, name) {
  const titles = [card.title];
  for (const e of state.view.snapshot.evidence || [])
    if (
      e.candidate_id === card.candidate_id &&
      (e.type === "page_title" || e.type === "search_title")
    )
      titles.push(e.value);
  const nameWords = (name || "").toLowerCase().split(/\s+/).filter(Boolean);
  const orgs = [];
  const units = [];
  const school =
    /\b(universit(y|as)|institut(e)?|college|politeknik|polytechnic|academy|akademi|sekolah tinggi)\b/i;
  const unit =
    /\b(program(me)?|prodi|department|departemen|faculty|fakultas|school of|jurusan|lab(oratory)?|cent(er|re)|lecturer|dosen|professor|researcher|head|ketua|kepala|engineer|manager|staff)\b/i;
  for (const title of titles) {
    for (const raw of (title || "").split(/\s[-–—|·:]\s|\s\|\s|\|/)) {
      const part = raw.replace(/\s+/g, " ").trim();
      const lower = part.toLowerCase();
      if (!part || part.length > 80 || /^https?:|www\.|\.\w{2,4}$/.test(lower))
        continue;
      if (nameWords.length && nameWords.every((w) => lower.includes(w)))
        continue;
      const short = part.match(/([A-Z][A-Za-z&.]+)\s+University\b/);
      if (short) orgs.push(short[0]);
      const local = part.match(
        /\bUniversitas\s+[A-Z][\w-]*(?:\s+[A-Z][\w-]*){0,2}/,
      );
      if (local) orgs.push(local[0]);
      if (school.test(part)) orgs.push(part);
      else if (unit.test(part)) units.push(part);
    }
  }
  return { orgs, units };
}
// Organizations stated on the chosen candidate, best first.
function organizationClues(card, name) {
  const c = snapshotCandidate(card);
  return uniqueClues([
    c.company,
    ...(c.company_claims || []).map((x) => x.value),
    ...(c.education_claims || []).map((x) => x.value),
    ...(card.claims || []).map((x) => x.organization),
    ...titleClues(card, name).orgs,
  ]);
}
function unitClues(card, name) {
  return uniqueClues([
    ...(card.claims || []).map((x) => x.role),
    ...titleClues(card, name).units,
  ]);
}
// Mirrors collector.SiteScope: an institution or personal site's registrable
// domain, never a social platform or a large shared host.
function siteScope(raw) {
  let h;
  try {
    h = new URL(raw).hostname.toLowerCase().replace(/^www\./, "");
  } catch {
    return "";
  }
  if (platform(raw) !== "web") return "";
  const labels = h.split(".");
  if (labels.length < 2) return "";
  let keep = 2;
  if (
    labels.length >= 3 &&
    labels.at(-1).length === 2 &&
    /^(ac|co|or|go|sch|net|web|my|mil|com|edu|gov|org|biz)$/.test(labels.at(-2))
  )
    keep = 3;
  const domain = labels.slice(-keep).join(".");
  const shared = [
    "google.com",
    "wikipedia.org",
    "researchgate.net",
    "academia.edu",
    "medium.com",
    "blogspot.com",
    "wordpress.com",
    "scribd.com",
    "slideshare.net",
    "ieee.org",
    "springer.com",
    "sciencedirect.com",
    "kompasiana.com",
  ];
  return shared.includes(domain) ? "" : domain;
}
function chips(container, values, input) {
  clear(container);
  for (const value of values) {
    const chip = node("button", value === input.value ? "chosen" : "", value);
    chip.type = "button";
    chip.addEventListener("click", () => {
      input.value = value;
      for (const other of container.children)
        other.classList.toggle("chosen", other === chip);
    });
    container.append(chip);
  }
}
function openDeeperSearch(card) {
  if (state.job) return;
  const session = state.view.snapshot.search || {};
  const title = state.view.title || "";
  const subject =
    session.name || (/^https?:|:|@/.test(title) ? "" : title);
  const organizations = organizationClues(card, subject);
  const units = unitClues(card, subject);
  state.pending = {
    deepen: {
      caseId: state.view.id,
      candidateId: card.candidate_id,
      url: card.url,
    },
  };
  $("deeperForm").reset();
  $("deeperSeed").textContent = card.name
    ? `${card.name} · ${host(card.url)}`
    : card.url;
  $("deeperName").value = subject;
  $("deeperCompany").value = session.company || organizations[0] || "";
  $("deeperUnit").value = units[0] || "";
  $("deeperSite").value = siteScope(card.url);
  $("deeperLocation").value =
    session.location || snapshotCandidate(card).location || "";
  chips($("deeperSuggestions"), organizations, $("deeperCompany"));
  chips($("deeperUnitSuggestions"), units, $("deeperUnit"));
  const unsaved = changed() > 0;
  $("deeperReasonRow").hidden = !unsaved;
  $("deeperReason").required = unsaved;
  $("deeperDialog").showModal();
}
async function startDeeperSearch() {
  const deeper = state.pending?.deepen;
  if (!deeper || state.job) return;
  let caseId = deeper.caseId;
  if (changed()) {
    const view = await api(
      `/api/cases/${encodeURIComponent(caseId)}/review`,
      {
        method: "POST",
        body: JSON.stringify({
          decisions: state.view.cards.map((c) => ({
            candidate_id: c.candidate_id,
            decision: state.draft.get(c.candidate_id) || c.decision,
          })),
          reason: $("deeperReason").value.trim(),
        }),
      },
    );
    caseId = deeper.caseId = view.id;
    state.original = new Map(state.draft);
    await openCase(caseId);
  }
  const name = $("deeperName").value.trim();
  const company = $("deeperCompany").value.trim();
  const job = await api(
    `/api/cases/${encodeURIComponent(caseId)}/deepen`,
    {
      method: "POST",
      body: JSON.stringify({
        candidate_id: deeper.candidateId,
        authorized: $("deeperAuthorized").checked,
        authorization: new FormData($("deeperForm")).get(
          "deeperAuthorization",
        ),
        name,
        company,
        unit: $("deeperUnit").value.trim(),
        site: $("deeperSite").value.trim().toLowerCase(),
        location: $("deeperLocation").value.trim(),
      }),
    },
  );
  $("deeperDialog").close();
  state.pending = null;
  state.draft = new Map(state.original);
  home();
  state.story.values[0] =
    [name, company].filter(Boolean).join(" · ") || deeper.url;
  watchJob(job);
}
function renderQuestion() {
  const question = (state.view?.questions || [])[0];
  $("nextQuestion").hidden = !question;
  if (!question) return;
  const labels = {
    IDENTITY_REVIEW: [
      "Next step",
      "Choose profiles you can link to the subject and save your reasons.",
    ],
    PUBLIC_PROFILE_CLUE: [
      "Another clue may help",
      "Try a more specific name, account, or public URL.",
    ],
    SOURCE_ACCESS: [
      "Source access is limited",
      "Use another public source or an authorized API. Access limits do not prove an account is absent.",
    ],
    EMPLOYER_SOURCE: [
      "Employment is undetermined",
      "A source explicitly stating employment may help.",
    ],
    PUBLIC_BIO_SOURCE: [
      "Add identity context",
      "A biography or linked personal website may distinguish candidates.",
    ],
    RELATION_REVIEW: [
      "Claims need review",
      "Open the Claims tab and accept or reject each quotation and time period.",
    ],
  };
  const [title, text] = labels[question.code] || ["Follow-up", question.prompt];
  clear($("nextQuestion")).append(
    node("strong", "", title),
    node("span", "", text),
  );
}
function renderDiagnostics() {
  const s = state.view.snapshot.search;
  $("requestCount").textContent = s
    ? `${s.requests_used} requests recorded`
    : "Imported snapshot";
  $("scopeText").textContent =
    s?.scope || "Scope follows the evidence in the imported snapshot.";
  const list = clear($("diagnosticEvents"));
  for (const e of s?.events || []) {
    const row = node("div", "diagnostic-event");
    row.append(
      node("span", "", e.operation),
      node("span", "", e.status),
      node("span", "", e.detail),
    );
    list.append(row);
  }
  if (!list.children.length)
    list.append(node("p", "muted", "No collection events in this snapshot."));
}
function svgNode(tag, attrs, text) {
  const n = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, v);
  if (text !== undefined) n.textContent = text;
  return n;
}
const GRAPH_CATEGORIES = [
  ["identity", "Identity"],
  ["contact", "Contact"],
  ["affiliation", "Work & study"],
  ["routine", "Places & events"],
  ["social", "Social"],
  ["other", "Other"],
];
const GRAPH_TYPES = {
  name: "Name",
  username: "Username",
  profile_display_name: "Display name",
  alias: "Alias",
  email: "Email",
  page_email: "Email on page",
  phone: "Phone",
  page_account: "Linked account",
  website: "Website",
  role: "Role",
  education: "Education",
  employment: "Employment",
  occupation: "Occupation",
  membership: "Team / membership",
  organization_label: "Organization",
  public_office: "Public office",
  location: "Location",
  location_label: "Location",
  event_label: "Event",
  public_event: "Event",
  hashtag: "Hashtag",
  mention: "Account mention",
  post: "Post",
  hobby: "Hobby / interest",
  workplace: "Workplace",
  professional_relationship: "Professional relationship",
  messaging_account: "Messaging account",
  community: "Online community",
  identifier: "ID number",
  birth_info: "Birth details",
};
const GRAPH_RULES = {
  "headline-role-at": "“Role at Organization” in a title or snippet",
  "organization-pattern": "Organization name pattern",
  "team-phrase": "“Team …” phrase",
  "event-phrase": "Event name near a competition or event word",
  "instagram-publisher": "Account that published the post",
  "at-mention": "@mention in text",
  hashtag: "Hashtag in text",
  "email-pattern": "Email address in text",
  "phone-pattern": "Phone number in text",
  "whatsapp-link": "WhatsApp link on the page",
  "school-pattern": "School name pattern (SD, SMP, SMA, SMK, High School …)",
  "labeled-field": "Labeled field such as “Location:” or “Hobby:”",
  "place-phrase": "Place after words such as “daerah”, “lives in”",
  "hobby-lexicon": "Hobby or interest word",
  "group-post": "The subject posted in this group",
  "group-activity": "The subject reacted to or commented on a post in this group",
  "number-next-to-name": "Number written next to the name (student or member ID)",
  "member-of": "“Member of …” phrase",
  "from-organization": "Institution written right after “from”, “dari”, “at” …",
};
const GRAPH_SCOPES = {
  profile: "Read from the subject's own profile or a confirmed page.",
  "near-name": "Read from text right next to the subject's name.",
  page: "Read elsewhere on a page that mentions the subject; describes the setting, not necessarily the subject.",
};
const GRAPH_FACT_LIMIT = 90;
const GRAPH_CATEGORY_LIMIT = 18;
function graphBase() {
  return $("includeUnconfirmed").checked
    ? state.view.graph
    : state.view.confirmed_graph;
}
// Facts after the derived-clue switch, before category filters.
function graphFacts(graph) {
  const derived = $("includeDerived").checked;
  return (graph.nodes || []).filter(
    (n) => n.kind === "fact" && (derived || n.status !== "DERIVED"),
  );
}
function factRank(a, b) {
  const shared = (b.accounts || []).length - (a.accounts || []).length;
  if (shared) return shared;
  const derived =
    (a.status === "DERIVED" ? 1 : 0) - (b.status === "DERIVED" ? 1 : 0);
  if (derived) return derived;
  return a.label.localeCompare(b.label);
}
function statusText(n) {
  if (n.status === "DERIVED") return "Clue read from text";
  if (n.status === "ACCEPTED") return "Claim accepted in review";
  if (n.status === "OBSERVED") return "Observed field";
  return "Unverified claim";
}
function renderGraphFilters(facts) {
  const box = clear($("graphFilters"));
  for (const [cat, label] of GRAPH_CATEGORIES) {
    const count = facts.filter((n) => n.category === cat).length;
    if (!count) continue;
    const on = !state.graphHidden.has(cat);
    const b = node("button", "graph-chip" + (on ? " on" : ""));
    b.type = "button";
    b.setAttribute("aria-pressed", String(on));
    b.append(
      node("i", "cat-dot cat-" + cat),
      node("span", "", label),
      node("b", "", String(count)),
    );
    b.addEventListener("click", () => {
      if (on) state.graphHidden.add(cat);
      else state.graphHidden.delete(cat);
      renderGraph();
    });
    box.append(b);
  }
}
function renderGraph() {
  if (!state.view) return;
  const graph = graphBase();
  const canvas = clear($("graphCanvas"));
  const nodes = graph.nodes || [];
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const accounts = nodes.filter((n) => n.kind === "account").slice(0, 24);
  const allFacts = graphFacts(graph);
  renderGraphSummary(graph, allFacts);
  renderGraphFilters(allFacts);
  if (state.graphSelected && !byId.has(state.graphSelected))
    state.graphSelected = null;
  if (!accounts.length) {
    canvas.append(
      node(
        "p",
        "empty-detail",
        "No accounts match this view. Confirm identities or include unconfirmed candidates.",
      ),
    );
    renderGraphDetail(graph, byId);
    return;
  }
  // Rows: a header per category, then its facts, best first.
  const rows = [];
  let shown = 0;
  for (const [cat, label] of GRAPH_CATEGORIES) {
    if (state.graphHidden.has(cat)) continue;
    const group = allFacts.filter((n) => n.category === cat).sort(factRank);
    if (!group.length) continue;
    const room = Math.max(
      0,
      Math.min(GRAPH_CATEGORY_LIMIT, GRAPH_FACT_LIMIT - shown),
    );
    const visible = group.slice(0, room);
    shown += visible.length;
    rows.push({ header: label, cat, total: group.length });
    for (const n of visible) rows.push({ fact: n });
    if (group.length > visible.length)
      rows.push({ more: group.length - visible.length, cat });
  }
  const rowY = [];
  let y = 30;
  for (const r of rows) {
    y += r.header ? 34 : r.more ? 26 : 38;
    rowY.push(y);
  }
  const height = Math.max(340, y + 40, accounts.length * 64 + 60);
  const W = 800,
    SX = 80,
    AX = 290,
    FX = 560;
  const svg = svgNode("svg", {
    viewBox: `0 0 ${W} ${height}`,
    role: "img",
    "aria-label": "Map of accounts and the facts and clues they expose",
    class: state.graphSelected ? "has-selection" : "",
  });
  const pos = new Map();
  const root = nodes.find((n) => n.kind === "subject");
  if (root) pos.set(root.id, { x: SX, y: height / 2 });
  accounts.forEach((n, i) =>
    pos.set(n.id, { x: AX, y: ((i + 1) * height) / (accounts.length + 1) }),
  );
  rows.forEach((r, i) => {
    if (r.fact) pos.set(r.fact.id, { x: FX, y: rowY[i] });
  });
  const sel = state.graphSelected;
  const linked = new Set(sel ? [sel] : []);
  for (const e of graph.edges || [])
    if (sel && (e.from === sel || e.to === sel)) {
      linked.add(e.from);
      linked.add(e.to);
    }
  const edgeLayer = svgNode("g", {});
  for (const e of graph.edges || []) {
    const a = pos.get(e.from),
      b = pos.get(e.to);
    if (!a || !b) continue;
    const fromNode = byId.get(e.from),
      toNode = byId.get(e.to);
    const pending =
      (fromNode?.kind === "account" && fromNode.identity_state !== "ACCEPTED") ||
      (toNode?.kind === "account" && toNode.identity_state !== "ACCEPTED");
    let d;
    if (fromNode?.kind === "fact" && toNode?.kind === "fact") {
      // A post revealing a caption clue: a loop on the right of the column.
      const x = FX + 118;
      d = `M${x} ${a.y} C${x + 55} ${a.y} ${x + 55} ${b.y} ${x} ${b.y}`;
    } else {
      const x1 = a.x + (fromNode?.kind === "subject" ? 75 : 92),
        x2 = b.x - (toNode?.kind === "fact" ? 118 : 92),
        mid = (x1 + x2) / 2;
      d = `M${x1} ${a.y} C${mid} ${a.y} ${mid} ${b.y} ${x2} ${b.y}`;
    }
    const active = sel && (e.from === sel || e.to === sel);
    edgeLayer.append(
      svgNode("path", {
        d,
        class:
          "graph-edge" +
          (e.kind === "suggests" ? " derived" : "") +
          (pending ? " pending" : "") +
          (active ? " active" : ""),
      }),
    );
  }
  svg.append(edgeLayer);
  const select = (id) => {
    state.graphSelected = state.graphSelected === id ? null : id;
    renderGraph();
    // When the panel sits under the map, bring the details into view.
    const panel = $("graphDetail");
    if (state.graphSelected && panel.offsetTop > $("graphCanvas").offsetTop)
      panel.scrollIntoView({ block: "nearest", behavior: "smooth" });
  };
  const box = (n, p, w, cls, labelCls, max) => {
    const g = svgNode("g", {
      class:
        "graph-node" +
        (sel === n.id ? " selected" : "") +
        (sel && !linked.has(n.id) ? " dim" : ""),
      tabindex: "0",
      role: "button",
      "aria-label": `${n.label}${n.category ? ", " + n.category : ""}${n.status ? ", " + statusText(n) : ""}`,
    });
    g.append(
      svgNode("rect", {
        x: p.x - w / 2,
        y: p.y - 15,
        width: w,
        height: 30,
        rx: n.kind === "account" ? 7 : 15,
        class: cls,
      }),
    );
    if (n.kind === "fact")
      g.append(
        svgNode("circle", {
          cx: p.x - w / 2 + 14,
          cy: p.y,
          r: 4.5,
          class: "cat-dot cat-" + n.category,
        }),
      );
    // Leave room for the "×2" shared badge.
    if ((n.accounts || []).length > 1) max -= 4;
    const text = n.label.length > max ? n.label.slice(0, max - 1) + "…" : n.label;
    g.append(
      svgNode(
        "text",
        {
          x: n.kind === "fact" ? p.x - w / 2 + 26 : p.x,
          y: p.y + 4,
          "text-anchor": n.kind === "fact" ? "start" : "middle",
          class: labelCls,
        },
        text,
      ),
    );
    if ((n.accounts || []).length > 1)
      g.append(
        svgNode(
          "text",
          { x: p.x + w / 2 - 10, y: p.y + 4, "text-anchor": "end", class: "graph-count" },
          "×" + n.accounts.length,
        ),
      );
    g.append(svgNode("title", {}, n.label));
    g.addEventListener("click", () => select(n.id));
    g.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter" || ev.key === " ") {
        ev.preventDefault();
        select(n.id);
      }
    });
    svg.append(g);
  };
  if (root) box(root, pos.get(root.id), 150, "graph-subject", "graph-root-label", 17);
  for (const n of accounts)
    box(
      n,
      pos.get(n.id),
      184,
      "graph-account" + (n.identity_state !== "ACCEPTED" ? " pending" : ""),
      "graph-label",
      24,
    );
  rows.forEach((r, i) => {
    const yy = rowY[i];
    if (r.header) {
      svg.append(
        svgNode(
          "text",
          { x: FX - 118, y: yy + 4, class: "graph-group cat-text-" + r.cat },
          `${r.header.toUpperCase()} · ${r.total}`,
        ),
      );
    } else if (r.more) {
      svg.append(
        svgNode(
          "text",
          { x: FX - 92, y: yy + 2, class: "graph-more" },
          `+${r.more} more in the JSON export`,
        ),
      );
    } else {
      const n = r.fact;
      box(
        n,
        { x: FX, y: yy },
        236,
        "graph-fact" +
          (n.status === "DERIVED" ? " derived" : "") +
          (n.status !== "DERIVED" && n.status !== "OBSERVED" && n.status !== "ACCEPTED"
            ? " unverified"
            : "") +
          ((n.accounts || []).length > 1 ? " shared" : "") +
          (state.freshFacts.has(n.id) ? " fresh" : ""),
        "graph-label",
        30,
      );
    }
  });
  canvas.append(svg);
  renderGraphDetail(graph, byId);
}
function renderGraphDetail(graph, byId) {
  const panel = clear($("graphDetail"));
  const n = state.graphSelected && byId.get(state.graphSelected);
  if (!n) {
    panel.append(
      node("p", "graph-detail-kicker", "Details"),
      node(
        "p",
        "muted",
        "Select an account or a fact to see where it came from. Clues read from titles and snippets are leads for review, not verified facts.",
      ),
    );
    return;
  }
  const kicker =
    n.kind === "fact"
      ? `${(GRAPH_CATEGORIES.find((c) => c[0] === n.category) || [, "Other"])[1]} · ${GRAPH_TYPES[n.type] || n.type}`
      : n.kind === "account"
        ? "Account"
        : "Subject";
  panel.append(node("p", "graph-detail-kicker", kicker), node("h4", "", n.label));
  if (n.kind === "account") {
    panel.append(
      node(
        "p",
        "graph-badge" + (n.identity_state === "ACCEPTED" ? " ok" : ""),
        n.identity_state === "ACCEPTED" ? "Confirmed identity" : "Not confirmed",
      ),
    );
    const count = (graph.edges || []).filter((e) => e.from === n.id).length;
    panel.append(node("p", "muted", `${plural(count, "fact")} linked to this account.`));
    if (n.url) panel.append(safeLink(n.url, host(n.url) || n.url));
    return;
  }
  if (n.kind === "subject") {
    panel.append(
      node("p", "muted", `${plural(graphCounts(graph).accounts, "account")} in this view.`),
    );
    return;
  }
  panel.append(
    node("p", "graph-badge" + (n.status === "DERIVED" ? " derived" : " ok"), statusText(n)),
  );
  if (n.status === "DERIVED") {
    if (n.quote) panel.append(node("blockquote", "", n.quote));
    if (n.rule)
      panel.append(node("p", "source-meta", "Read by: " + (GRAPH_RULES[n.rule] || n.rule)));
    if (n.scope && GRAPH_SCOPES[n.scope])
      panel.append(node("p", "source-meta", GRAPH_SCOPES[n.scope]));
    panel.append(
      node(
        "p",
        "source-meta",
        "May describe another person or the page owner. Check the source before relying on it.",
      ),
    );
  }
  const owners = n.accounts || [];
  if (owners.length) {
    panel.append(node("p", "graph-detail-label", owners.length > 1 ? `Shared by ${owners.length} accounts` : "Exposed by"));
    const list = node("ul", "graph-detail-list");
    for (const id of owners.slice(0, 6)) {
      const owner = byId.get(id);
      const li = node("li");
      li.append(owner?.url ? safeLink(owner.url, owner.label) : node("span", "", owner?.label || id));
      list.append(li);
    }
    if (owners.length > 6) list.append(node("li", "muted", `+${owners.length - 6} more`));
    panel.append(list);
  }
  const sources = n.sources || [];
  if (sources.length) {
    panel.append(node("p", "graph-detail-label", "Sources"));
    const list = node("ul", "graph-detail-list");
    for (const s of sources.slice(0, 6)) {
      const li = node("li");
      const local = /^https?:\/\/(127\.0\.0\.1|localhost)(:|\/)/.test(s);
      li.append(safeLink(s, local ? "Search result (local SearXNG)" : host(s) || s));
      list.append(li);
    }
    if (sources.length > 6) list.append(node("li", "muted", `+${sources.length - 6} more`));
    panel.append(list);
  }
}
function graphCounts(graph) {
  const nodes = graph?.nodes || [];
  return {
    accounts: nodes.filter((n) => n.kind === "account").length,
    facts: nodes.filter((n) => n.kind === "fact"),
  };
}
function plural(n, word) {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}
function renderGraphSummary(graph, facts) {
  const summary = clear($("graphSummary"));
  const { accounts } = graphCounts(graph);
  const confirmedOnly = !$("includeUnconfirmed").checked;
  const derived = facts.filter((n) => n.status === "DERIVED").length;
  const shared = facts.filter((n) => (n.accounts || []).length > 1).length;
  summary.append(
    node(
      "strong",
      "",
      `${plural(accounts, confirmedOnly ? "confirmed account" : "account")} · ${plural(facts.length, "fact")}`,
    ),
    node(
      "span",
      "",
      (derived ? ` (${derived} read from titles and snippets)` : "") +
        (shared ? `, ${shared} shared by several accounts` : "") +
        (confirmedOnly
          ? ". Linked to the subject through your review."
          : ". Includes candidates that are not confirmed yet."),
    ),
  );
  const fresh = facts.filter((n) => state.freshFacts.has(n.id)).length;
  if (fresh)
    summary.append(
      node(
        "span",
        "",
        ` ${plural(fresh, "fact")} added by the last review ${fresh === 1 ? "is" : "are"} highlighted.`,
      ),
    );
}
function showTab(graph) {
  $("graphView").hidden = !graph;
  $("candidateView").hidden = graph;
  $("filterLabel").hidden = graph;
  $("candidatesTab").classList.toggle("active", !graph);
  $("graphTab").classList.toggle("active", graph);
  $("candidatesTab").setAttribute("aria-selected", String(!graph));
  $("graphTab").setAttribute("aria-selected", String(graph));
}
async function refreshHistoryCount() {
  try {
    const history = await api("/api/cases");
    $("historyCount").textContent = history.cases.length || "";
    return history;
  } catch {
    return { cases: [] };
  }
}
async function showHistory() {
  const history = await refreshHistoryCount();
  const list = clear($("historyList"));
  if (!history.cases.length)
    list.append(node("p", "empty-detail", "No saved snapshots yet."));
  for (const entry of history.cases) {
    const button = node("button", "history-row");
    const label = node("span");
    label.append(
      node("strong", "", entry.title),
      node(
        "small",
        "",
        `${entry.candidates} candidates · ${readableDate(entry.updated_at)}`,
      ),
    );
    button.append(
      label,
      node(
        "span",
        "status-pill",
        entry.status === "IMPORTED" ? "Impor" : "Snapshot",
      ),
    );
    button.addEventListener("click", async () => {
      try {
        await openCase(entry.id);
        $("historyDialog").close();
      } catch (e) {
        toast(e.message, true);
      }
    });
    list.append(button);
  }
  $("historyDialog").showModal();
}
function home() {
  if (
    changed() &&
    !window.confirm("You have unsaved decisions. Discard this draft?")
  )
    return;
  state.view = null;
  state.draft.clear();
  state.original.clear();
  $("workspace").hidden = true;
  document.body.classList.remove("has-case");
  state.story = { step: 0, values: ["", "", ""] };
  showStoryStep();
  $("query").focus();
  showTab(false);
}
function watchJob(job) {
  state.job = job;
  $("query").readOnly = true;
  $("clearQuery").disabled = true;
  $("query").value = state.story.values[0];
  $("storyActions").hidden = true;
  $("storyNote").hidden = true;
  $("storyPrompt").textContent = "Searching public sources";
  $("jobPanel").hidden = false;
  $("searchSubmit").disabled = true;
  $("cancelJob").disabled = false;
  clearInterval(state.timer);
  const start = Date.parse(job.started_at) || Date.now();
  const tick = () => {
    $("jobElapsed").textContent =
      `${Math.max(0, Math.floor((Date.now() - start) / 1000))} seconds - waiting for sources`;
  };
  tick();
  state.timer = setInterval(tick, 1000);
  pollJob(job.id);
}
async function startSearch() {
  const form = new FormData($("permissionForm"));
  const data = {
    ...state.pending,
    platform: $("queryPlatform").value,
    authorized: $("authorized").checked,
    authorization: form.get("authorization"),
  };
  const job = await api("/api/search", {
    method: "POST",
    body: JSON.stringify(data),
  });
  $("permissionDialog").close();
  watchJob(job);
}
async function pollJob(id) {
  let job;
  try {
    job = await api(`/api/jobs/${encodeURIComponent(id)}`);
  } catch (e) {
    if (e.status === 404) {
      clearInterval(state.timer);
      state.job = null;
      $("query").readOnly = false;
      $("storyActions").hidden = false;
      $("storyNote").hidden = false;
      $("jobPanel").hidden = true;
      $("searchSubmit").disabled = false;
      showStoryStep(false);
      toast(
        "The server session changed. Reload the page and check saved cases.",
        true,
      );
      return;
    }
    $("jobElapsed").textContent = "Connection lost. Retrying...";
    setTimeout(() => pollJob(id), 3000);
    return;
  }
  if (job.status === "running") {
    setTimeout(() => pollJob(id), 1000);
    return;
  }
  clearInterval(state.timer);
  state.job = null;
  $("query").readOnly = false;
  $("storyActions").hidden = false;
  $("storyNote").hidden = false;
  showStoryStep(false);
  $("jobPanel").hidden = true;
  $("searchSubmit").disabled = false;
  try {
    if (job.case_id) {
      await openCase(job.case_id);
      if (job.merge && job.merge.new_candidates) {
        $("candidateFilter").value = "PENDING";
        renderCandidates();
      }
      toast(
        job.status === "cancelled"
          ? "Search cancelled. Available diagnostics were saved."
          : job.merge
            ? `Deeper search added ${plural(job.merge.new_candidates, "new candidate")} and ${plural(job.merge.new_evidence, "new observation")} to this case. Your earlier decisions are kept.`
            : job.note || "Results are ready to review.",
        Boolean(job.note) && !job.merge,
      );
    } else if (job.status === "cancelled") toast("Search cancelled.");
    else
      toast(job.error || "Search failed. Check your clues and sources.", true);
  } catch (e) {
    toast(e.message, true);
  }
}

$("query").addEventListener("input", queryKind);
$("hintsToggle").addEventListener("click", () => {
  const open = $("hintsPanel").hidden;
  $("hintsPanel").hidden = !open;
  $("hintsToggle").setAttribute("aria-expanded", String(open));
});
const storySteps = [
  {
    prompt: "Name, email, username, or profile URL",
    placeholder: "",
    note: "",
    limit: 4096,
  },
  {
    prompt: "Company or organization (optional)",
    placeholder: "",
    note: "",
    limit: 150,
  },
  {
    prompt: "City or region (optional)",
    placeholder: "",
    note: "",
    limit: 150,
  },
];
let previousStoryStep = 0;
function emitScene(type, detail) {
  window.dispatchEvent(new CustomEvent(type, { detail }));
}
function showStoryStep(focus = true) {
  const step = state.story.step;
  const config = storySteps[step];
  $("storyPrompt").textContent = config.prompt;
  $("storyNote").textContent = config.note;
  $("storyProgress").textContent = `0${step + 1} / 03`;
  $("storyProgress").setAttribute("aria-label", `Step ${step + 1} of 3`);
  $("storyBack").hidden = step === 0;
  $("query").value = state.story.values[step];
  $("query").placeholder = config.placeholder;
  $("query").setAttribute("aria-label", config.prompt);
  $("query").maxLength = config.limit;
  $("query").required = step === 0;
  $("query").type = step === 0 ? "search" : "text";
  $("storyNext").textContent =
    step && !$("query").value.trim()
      ? "Skip"
      : step === 2
        ? "Review search"
        : "Continue";
  $("intro").classList.remove("story-enter");
  void $("intro").offsetWidth;
  $("intro").classList.add("story-enter");
  const zone = $("queryForm");
  zone.classList.remove("input-forward", "input-backward");
  if (focus) {
    void zone.offsetWidth;
    zone.classList.add(
      step < previousStoryStep ? "input-backward" : "input-forward",
    );
  }
  $("ambientScene").setAttribute("data-step", String(step));
  emitScene("pmiyc:journey", { step });
  previousStoryStep = step;
  updateStoryAction();
  queryKind();
  if (focus) $("query").focus({ preventScroll: true });
}
function updateStoryAction() {
  const step = state.story.step;
  const hasValue = Boolean($("query").value.trim());
  $("clearQuery").hidden = !$("query").value.length;
  $("clearQuery").disabled = Boolean(state.job);
  $("searchSubmit").setAttribute(
    "aria-label",
    step === 0
      ? "Continue"
      : !hasValue
        ? "Skip this clue"
        : step === 2
          ? "Review search"
          : "Continue",
  );
  $("searchSubmit").disabled =
    Boolean(state.job) || !state.token || (step === 0 && !hasValue);
}
function advanceStory() {
  if (state.job) return;
  if (state.view) {
    const query = $("query").value;
    home();
    if (state.view) return;
    $("query").value = query;
  }
  const input = $("query");
  if (!input.reportValidity()) return;
  state.story.values[state.story.step] = input.value.trim();
  if (state.story.step < 2) {
    state.story.step++;
    showStoryStep();
    return;
  }
  try {
    state.pending = collectInput();
    $("permissionForm").reset();
    queryKind();
    $("reviewPrimary").textContent = state.pending.query;
    $("reviewCompany").textContent = state.pending.company;
    $("reviewLocation").textContent = state.pending.location;
    $("reviewCompanyRow").hidden = !state.pending.company;
    $("reviewLocationRow").hidden = !state.pending.location;
    $("permissionDialog").showModal();
  } catch (e) {
    toast(e.message, true);
  }
}
$("queryForm").addEventListener("submit", (event) => {
  event.preventDefault();
  advanceStory();
});
$("storyNext").addEventListener("click", advanceStory);
function retreatStory() {
  if (state.job || state.story.step === 0) return;
  state.story.values[state.story.step] = $("query").value.trim();
  state.story.step = Math.max(0, state.story.step - 1);
  showStoryStep();
}
$("storyBack").addEventListener("click", retreatStory);
$("query").addEventListener("keydown", (event) => {
  if (event.key === "Enter" && (event.repeat || event.isComposing))
    event.preventDefault();
  if (event.key === "Escape" && state.story.step > 0) {
    event.preventDefault();
    retreatStory();
  }
});
$("query").addEventListener("input", () => {
  emitScene("pmiyc:activity", { typing: true });
  updateStoryAction();
  const step = state.story.step;
  $("storyNext").textContent =
    step && !$("query").value.trim()
      ? "Skip"
      : step === 2
        ? "Review search"
        : "Continue";
});
$("clearQuery").addEventListener("click", () => {
  if (state.job) return;
  $("query").value = "";
  state.story.values[state.story.step] = "";
  queryKind();
  updateStoryAction();
  emitScene("pmiyc:activity", { typing: true });
  $("query").focus({ preventScroll: true });
});
$("query").addEventListener("focus", () =>
  emitScene("pmiyc:activity", { focused: true }),
);
$("query").addEventListener("blur", () =>
  emitScene("pmiyc:activity", { focused: false }),
);
showStoryStep(false);
$("permissionForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = event.submitter;
  button.disabled = true;
  try {
    await startSearch();
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
$("deeperForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button =
    event.submitter || event.target.querySelector("[type=submit]");
  button.disabled = true;
  try {
    await startDeeperSearch();
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
$("cancelJob").addEventListener("click", async () => {
  if (!state.job) return;
  $("cancelJob").disabled = true;
  try {
    await api(`/api/jobs/${state.job.id}/cancel`, {
      method: "POST",
      body: "{}",
    });
    $("jobElapsed").textContent = "Stopping active requests…";
  } catch (e) {
    toast(e.message, true);
  }
});
$("demoButton").addEventListener("click", async () => {
  try {
    await openCase("demo");
    showTab(false);
  } catch (e) {
    toast(e.message, true);
  }
});
$("homeButton").addEventListener("click", home);
$("searchNav").addEventListener("click", home);
$("historyButton").addEventListener("click", () =>
  showHistory().catch((e) => toast(e.message, true)),
);
$("candidateFilter").addEventListener("change", renderCandidates);
for (const button of document.querySelectorAll("[data-detail]"))
  button.addEventListener("click", () => {
    state.detail = button.dataset.detail;
    for (const other of document.querySelectorAll("[data-detail]")) {
      other.classList.toggle("active", other === button);
      other.setAttribute("aria-selected", String(other === button));
    }
    renderDetail();
  });
$("candidatesTab").addEventListener("click", () => showTab(false));
$("graphTab").addEventListener("click", () => {
  showTab(true);
  renderGraph();
});
$("includeUnconfirmed").addEventListener("change", renderGraph);
$("includeDerived").addEventListener("change", renderGraph);
$("saveReview").addEventListener("click", () => {
  $("reviewForm").reset();
  $("reviewDialog").showModal();
});
$("reviewForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = event.submitter;
  button.disabled = true;
  try {
    const data = {
      decisions: state.view.cards.map((c) => ({
        candidate_id: c.candidate_id,
        decision: state.draft.get(c.candidate_id) || c.decision,
      })),
      reason: $("reviewReason").value.trim(),
    };
    const view = await api(`/api/cases/${state.view.id}/review`, {
      method: "POST",
      body: JSON.stringify(data),
    });
    const before = new Set(
      graphCounts(state.view.confirmed_graph).facts.map((n) => n.id),
    );
    $("reviewDialog").close();
    state.original = new Map(state.draft);
    await openCase(view.id);
    const after = graphCounts(view.confirmed_graph);
    state.freshFacts = new Set(
      after.facts.map((n) => n.id).filter((id) => !before.has(id)),
    );
    $("includeUnconfirmed").checked = !after.accounts;
    showTab(true);
    renderGraph();
    toast(
      after.accounts
        ? `Review saved. The map shows ${plural(after.accounts, "confirmed account")} and ${plural(after.facts.length, "fact")}${state.freshFacts.size ? `, ${state.freshFacts.size} new` : ""}.`
        : "Review saved. No account is confirmed yet, so the map shows all candidates.",
    );
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
$("saveFacts").addEventListener("click", () => $("factDialog").showModal());
$("factForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = event.submitter;
  button.disabled = true;
  try {
    const count = state.factDraft.size;
    const view = await api(`/api/cases/${state.view.id}/facts`, {
      method: "POST",
      body: JSON.stringify({
        decisions: [...state.factDraft.values()],
        reason: $("factReason").value.trim(),
      }),
    });
    $("factDialog").close();
    state.factDraft.clear();
    await openCase(view.id);
    toast(`Answers saved as a new snapshot (${plural(count, "detail")} updated).`);
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
$("claimForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = event.submitter;
  button.disabled = true;
  try {
    const selected = state.selected;
    const count = state.claimDraft.size;
    const view = await api(`/api/cases/${state.view.id}/relations`, {
      method: "POST",
      body: JSON.stringify({
        decisions: [...state.claimDraft].map(([relation_id, decision]) => ({
          relation_id,
          decision,
        })),
        reason: $("claimReason").value.trim(),
      }),
    });
    $("claimDialog").close();
    state.claimDraft.clear();
    await openCase(view.id);
    if (view.cards.some((c) => c.candidate_id === selected)) {
      state.selected = selected;
      renderCandidates();
      renderDetail();
    }
    toast(
      `Claim review saved as a new snapshot (${plural(count, "claim")} updated).`,
    );
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
for (const button of document.querySelectorAll("[data-close]"))
  button.addEventListener("click", () => $(button.dataset.close).close());
$("importButton").addEventListener("click", () => $("importFile").click());
$("importFile").addEventListener("change", async (event) => {
  const file = event.target.files[0];
  if (!file) return;
  try {
    if (file.size > 16 * 1024 * 1024)
      throw Error("Snapshots must be no larger than 16 MiB.");
    const text = await file.text();
    JSON.parse(text);
    const view = await api("/api/import", { method: "POST", body: text });
    await openCase(view.id);
    toast("Imported snapshotted. No URLs were accessed.");
  } catch (e) {
    toast(e.message, true);
  } finally {
    event.target.value = "";
  }
});
window.addEventListener("beforeunload", (event) => {
  if (changed()) {
    event.preventDefault();
    event.returnValue = "";
  }
});
async function init() {
  try {
    const boot = await api("/api/bootstrap");
    state.token = boot.token;
    updateStoryAction();
    $("localState").classList.toggle("offline", !boot.search_ready);
    $("localState").lastChild.textContent = boot.search_ready
      ? "SearXNG ready · local"
      : "Local workspace";
    $("localState").title = boot.search_ready
      ? "Local search engine available"
      : "SearXNG not detected; fallback sources still require network access.";
    $("requestBudget").textContent = `Up to ${boot.request_budget} requests`;
    $("searchDeadline").textContent = `Up to ${boot.timeout_seconds} seconds`;
    await refreshHistoryCount();
    if (boot.active_job) watchJob(boot.active_job);
  } catch (e) {
    $("searchSubmit").disabled = true;
    toast("Local server not ready. " + e.message, true);
  }
}
init();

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
  // Output list filter for "Check these details": all, needs, counted or held.
  factFilter: "all",
  factCategory: "All",
  comparePlan: false,
  job: null,
  pending: null,
  story: { step: 0, values: ["", "", ""] },
  freshFacts: new Set(),
  graphHidden: new Set(),
  graphSelected: null,
  // Map groups the reader expanded past the first screenful, and the ones they
  // folded away.
  mapLimit: {},
  mapClosed: new Set(),
  output: null,
  restoring: false,
  // Candidate list: which relevance groups are open and how many rows each shows.
  groupOpen: {},
  outputMenu: "overview",
  groupLimit: {},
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
// The full report of the open case. It reads the saved snapshot and any
// examples already written, so it opens at once.
function reportURL() {
  return `/api/cases/${encodeURIComponent(state.view.id)}/report`;
}
// The local model's example for one scam message, folded under its card.
function narrativeBlock(n) {
  const box = node("details", "brief-narrative");
  box.append(node("summary", "", "How it could look"));
  const part = (label, text) => {
    if (!text) return;
    box.append(node("strong", "brief-narrative-label", label), node("p", "", text));
  };
  if (n.summary) box.append(node("p", "", n.summary));
  part("How an operator reads this", n.operator_view);
  part("How it could look (an illustration, not a real message)", n.personalized_example);
  if (n.playbook?.length) {
    box.append(node("strong", "brief-narrative-label", "How the attempt would be run, in order"));
    const ol = node("ol", "plain");
    for (const step of n.playbook) ol.append(node("li", "", step));
    box.append(ol);
  }
  part("Why it could fool you", n.why_believable);
  part("How likely it is to work", n.likelihood);
  if (n.mitigations?.length) {
    box.append(node("strong", "brief-narrative-label", "How to spot it"));
    const list = node("ul", "plain");
    for (const m of n.mitigations) list.append(node("li", "", m));
    box.append(list);
  }
  return box;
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
// The panels themselves live in Output; the metric shows the level and why a
// score is missing.
function renderPES() {
  // The server always sends a report; a view without one has nothing to score.
  if (!state.view || !state.view.report) return;
  const r = state.view.report;
  const percent = (v) => `${Math.round(v * 100)}%`;
  const accepted = Object.values(r.identity_states || {}).filter(
    (s) => s === "ACCEPTED",
  ).length;
  const b = state.view.briefing || {};
  $("pesValue").textContent = b.scored ? b.level : "—";
  $("pesValue").className = b.scored ? `level-${b.level_key}` : "";
  // score_text carries the scale: "6.9 out of 10" for PES 1.0, "71 out of
  // 100" for a snapshot scored under the experimental formula.
  const scoreText = b.score_text || `${b.score} out of 100`;
  let note = b.scored
    ? `Score ${scoreText} · ${b.vector ? "draft, uncalibrated" : "experimental"}`
    : "";
  const unread = r.excluded_coverage
    ? r.excluded_coverage.total - r.excluded_coverage.completed
    : 0;
  if (b.scored && unread)
    note = `Score ${scoreText} · ${unread} of ${r.excluded_coverage.total} pages couldn't be read, so it may be low`;
  if (b.scored && r.coverage < r.minimum_coverage)
    note = `Score ${scoreText} · only ${percent(r.coverage)} of searches finished, so it may be low`;
  if (changed()) note = "Save your review to update this";
  else if (r.pes == null && !accepted) note = "Confirm your pages first";
  else if (r.pes == null && r.coverage < r.minimum_coverage)
    note = `Only ${percent(r.coverage)} of searches finished (needs ${percent(r.minimum_coverage)}); search again later`;
  else if (r.pes == null) note = "No personal details found yet";
  $("pesNote").textContent = [note, state.view.score_history].filter(Boolean).join(" · ");
  $("pesNote").title = b.scored && b.vector ? b.vector : "";
  // The full HTML report reads the saved snapshot, like these panels.
  $("fullReportLink").href = reportURL();
  renderBriefing();
  renderPESBreakdown();
  renderScenarios();
  renderRemediation();
  renderOutputChrome();
}
// The briefing is written by the server from the saved snapshot in plain
// words; the technical panels below it keep the score's internals.
function renderBriefing() {
  const b = state.view?.briefing;
  const hide = !b?.headline || changed() > 0;
  $("outSummary").hidden = hide;
  $("technicalDetails").hidden =
    !state.view?.report?.attributions || changed() > 0;
  if (hide) {
    for (const id of ["briefFindingsBlock", "postsBlock", "briefMessagesBlock", "briefStepsBlock"])
      $(id).hidden = true;
    return;
  }
  $("briefVerdict").className =
    `brief-verdict${b.scored ? ` level-${b.level_key}` : ""}`;
  const level = clear($("briefLevel"));
  if (b.scored)
    level.append(
      node("span", `badge level-${b.level_key}`, `${b.level} exposure`),
      node("span", "muted", ` score ${b.score_text || `${b.score} out of 100`}`),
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
    go.addEventListener("click", () => showOutputMenu("details", "factsBlock"));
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
    head.append(node("strong", "", f.title));
    if (f.impact) head.append(node("span", `badge impact-${f.impact_key}`, `${f.impact} effect`));
    li.append(
      head,
      node("p", "brief-values", f.values),
      node("p", "", f.why),
      node("small", "muted", f.where),
    );
    findings.append(li);
  }
  $("briefFindingsBlock").hidden = !findings.children.length;

  const messages = clear($("briefMessages"));
  for (const m of (state.output?.scenarios_generated ? b.messages : []) || []) {
    const li = node("li", m.possible ? "possible" : "");
    // The status sits above the title so a narrow card never squeezes the
    // title into one word per line.
    const head = node("div", "brief-card-head");
    head.append(
      node("span", "brief-status", m.status),
      node("strong", "", m.title),
    );
    li.append(
      head,
      node("small", "muted", m.description),
      node("p", "", m.why),
    );
    if (m.narrative) li.append(narrativeBlock(m.narrative));
    messages.append(li);
  }
  $("briefMessagesBlock").hidden = !messages.children.length;

  const steps = clear($("briefSteps"));
  const additional = clear($("extraSteps"));
  for (const s of b.steps || []) {
    const li = node("li");
    const text = node("p");
    text.append(node("strong", "", s.text), s.reason ? ` ${s.reason}` : "");
    li.append(text);
    if (s.places?.length) {
      const places = node("ul", "brief-places chip-links");
      for (const p of s.places) {
        const item = node("li");
        item.append(
          p.url ? safeLink(p.url, p.name) : node("span", "", p.name),
          node("small", "muted", ` · ${p.kind}`),
        );
        places.append(item);
      }
      li.append(places);
    }
    (s.additional ? additional : steps).append(li);
  }
  $("extraAdvice").hidden = !additional.children.length;
  $("briefOutcome").textContent = (state.output?.scenarios_generated ? b.outcome : b.score_outcome || b.outcome) || "";
  $("briefOutcome").hidden = !$("briefOutcome").textContent;
  // Smaller first steps: the least to hide to reach each lower level.
  const stages = clear($("briefStages"));
  for (const s of b.stages || []) {
    const text = node("p");
    const details = `${s.details} ${s.details === 1 ? "detail" : "details"}`;
    text.append(node("strong", "", `Down to ${s.level} or lower:`), ` ${s.text} `, node("small", "muted", `· ${details} · score ${s.score}`));
    const li = node("li");
    li.append(text);
    stages.append(li);
  }
  $("briefStagesBlock").hidden = !stages.children.length;
  $("briefStepsBlock").hidden = !steps.children.length && !additional.children.length && $("briefOutcome").hidden && !stages.children.length;
  renderFacts();
  renderPosts();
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
  const fold = node("details", "detail-fold");
  fold.open = Boolean(draft) || f.status === "needs_confirmation";
  const head = node("summary", "detail-line");
  const sources = [...new Set((f.places || []).map((p) => p.url ? sourceLabel(p.url) : p.kind || p.name))];
  const status = { needs: "Needs review", counted: "Counted", held: "Not counted" }[factFilterKey(f)];
  head.append(node("span", "muted", f.label), node("strong", "", f.value),
    node("span", "detail-sources", sources.join(" · ")), node("small", "", draft ? "Draft" : status));
  const body = node("div", "detail-expanded");
  fold.append(head, body);
  li.append(fold);
  if (f.note) body.append(node("p", "", f.note));
  if (f.quote && f.quote !== f.value)
    body.append(node("small", "muted fact-quote", `“${f.quote}”`));
  if (f.places?.length) body.append(placeList(f.places, f.places.length));
  const match = f.status !== "not_mine" && graphFactMatch(state.view?.confirmed_graph, f);
  if (match) {
    const map = node("button", "text-button", "View in Map ↗");
    map.type = "button";
    map.addEventListener("click", () => {
      $("includeUnconfirmed").checked = false;
      $("includeDerived").checked = true;
      state.graphHidden.delete(match.category);
      state.graphSelected = match.id;
      state.comparePlan = false;
      showOutputMenu("map");
    });
    body.append(map);
  }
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
      renderFacts();
      persistWorkspace();
    });
    choices.append(button);
  }
  if (draft) choices.append(node("small", "muted", "draft"));
  body.append(choices);
  return li;
}
function renderPosts() {
  const posts = state.view?.posts;
  const groups = clear($("postsGroups"));
  $("postsBlock").hidden = !posts?.groups?.length;
  if (!posts?.groups?.length) return;
  $("postsStatus").textContent = posts.status || "";
  $("postsStatus").hidden = !posts.status;
  for (const g of posts.groups) {
    const group = node("details", "posts-group");
    group.open = true;
    const summary = node("summary");
    summary.append(
      node("span", "", g.title),
      node("span", "count-pill", String(g.items.length)),
    );
    const list = node("ul", "posts-list");
    for (const item of g.items) {
      const row = node("li", "posts-row");
      const head = node("div", "posts-row-head");
      head.append(node("strong", "", item.value));
      // A typed tie groups people by what the posts state, not by the words
      // one caption used; the raw words stay as the chip's title.
      if (item.kind) {
        const chip = node("span", "tag", item.kind);
        if (item.relation && item.relation.toLowerCase() !== item.kind)
          chip.title = `the posts called this person “${item.relation}”`;
        head.append(chip);
        if (item.relation && item.relation.toLowerCase() !== item.kind)
          head.append(node("span", "tag", item.relation));
      } else if (item.relation) {
        head.append(node("span", "tag", item.relation));
      }
      head.append(
        node("span", "posts-n", item.posts > 1 ? `${item.posts} posts` : "1 post"),
      );
      row.append(head);
      if (item.use) row.append(node("p", "", item.use));
      if (item.quote) {
        const source = node("p", "fact-quote");
        source.append(node("span", "", `“${item.quote}” · `));
        const span =
          item.first_date && item.last_date && item.first_date !== item.last_date
            ? `posts from ${item.first_date} to ${item.last_date}`
            : item.date
              ? `post of ${item.date}`
              : "post";
        const link = node("a", "", span);
        link.href = item.url;
        link.target = "_blank";
        link.rel = "noopener noreferrer";
        source.append(link);
        if (item.date_status === "derived" && span !== "post") {
          const mark = node("span", "muted", " · derived");
          mark.title =
            "The day was read from the post's shortcode, not stated by the platform.";
          source.append(mark);
        }
        row.append(source);
      }
      list.append(row);
    }
    group.append(summary, list);
    groups.append(group);
  }
  $("postsUnused").hidden = !posts.unused;
  $("postsUnused").textContent = posts.unused
    ? `${posts.unused} other details from the posts were judged too vague to help a scammer; they are kept in the snapshot.`
    : "";
}

// Detail filters group the statuses from report/facts.go the way a reader
// asks about them: what needs an answer, what counts, what is left out.
const FACT_FILTERS = [
  ["all", "All"],
  ["needs", "Needs your answer"],
  ["counted", "Counted"],
  ["held", "Not counted"],
];
const DETAIL_GROUPS = {
  "Identity": ["name", "username", "profile_display_name", "alias", "identifier", "birth_info", "birth_place"],
  "Work & study": ["workplace", "role", "employment", "occupation", "public_office", "education", "organization_label"],
  "Interests & events": ["hobby", "community", "membership", "public_event", "event_label", "hashtag"],
  "Contact": ["email", "page_email", "phone", "website", "messaging_account", "direct_message"],
  "Places": ["location", "location_label", "place_visited"],
  "Relationships": ["professional_relationship", "personal_relationship"],
};
function detailGroup(f) {
  return Object.keys(DETAIL_GROUPS).find((g) => DETAIL_GROUPS[g].includes(f.category)) || "Other";
}
function detailCategories(facts) {
  const counts = new Map();
  for (const f of facts) {
    const key = detailGroup(f);
    counts.set(key, (counts.get(key) || 0) + 1);
  }
  const tabs = clear($("factCategories"));
  for (const key of ["All", ...Object.keys(DETAIL_GROUPS), "Other"]) {
    if (key !== "All" && !counts.has(key)) continue;
    const active = key === state.factCategory;
    const button = node("button", "filter-chip" + (active ? " chosen" : ""), key);
    button.type = "button";
    button.setAttribute("aria-pressed", String(active));
    button.append(node("span", "count-pill", String(key === "All" ? facts.length : counts.get(key))));
    button.addEventListener("click", () => {
      state.factCategory = key;
      renderFacts();
    });
    tabs.append(button);
  }
}

function factFilterKey(f) {
  if (f.status === "needs_confirmation") return "needs";
  return f.status === "counted" || f.status === "mine" ? "counted" : "held";
}
function factMatches(f, query) {
  if (!query) return true;
  return [f.value, f.label, f.note, f.quote, ...(f.places || []).flatMap((p) => [p.name, p.url, p.kind])]
    .filter(Boolean)
    .join(" ")
    .toLowerCase()
    .includes(query);
}
function renderFacts() {
  const all = state.view?.facts || [];
  detailCategories(all);
  const facts = state.factCategory === "All" ? all : all.filter((f) => detailGroup(f) === state.factCategory);
  const query = ($("factQuery").value || "").trim().toLowerCase();
  const filter = state.factFilter;
  const chips = clear($("factFilters"));
  chips.hidden = filter === "all" && new Set(facts.map(factFilterKey)).size < 2;
  for (const [key, label] of FACT_FILTERS) {
    const n = key === "all" ? facts.length : facts.filter((f) => factFilterKey(f) === key).length;
    if (key !== "all" && !n && key !== filter) continue;
    const chip = node("button", `filter-chip${filter === key ? " chosen" : ""}`);
    chip.type = "button";
    chip.setAttribute("aria-pressed", String(filter === key));
    chip.append(node("span", "", label), node("span", "count-pill", String(n)));
    chip.addEventListener("click", () => {
      state.factFilter = key;
      renderFacts();
    });
    chips.append(chip);
  }
  const shown = facts.filter(
    (f) => (filter === "all" || factFilterKey(f) === filter) && factMatches(f, query),
  );
  const ask = clear($("factAsk"));
  const rest = clear($("factRest"));
  // The other details are grouped by kind, in the order the server ranks
  // them, so a long list reads as a few short ones.
  const groups = new Map();
  for (const f of shown) {
    if (f.status === "needs_confirmation") {
      ask.append(factRow(f));
      continue;
    }
    const kind = detailGroup(f);
    if (!groups.has(kind)) groups.set(kind, []);
    groups.get(kind).push(f);
  }
  for (const kind of [...Object.keys(DETAIL_GROUPS), "Other"]) {
    const items = groups.get(kind);
    if (!items) continue;
    const group = node("details", "fact-group");
    group.open = true;
    const title = node("summary", "fact-group-title");
    title.append(node("span", "", kind), node("span", "count-pill", String(items.length)));
    const list = node("ul", "fact-list");
    for (const f of items) list.append(factRow(f));
    group.append(title, list);
    rest.append(group);
  }
  $("factEmpty").hidden = !all.length || shown.length > 0;
  $("factsBlock").hidden = !all.length;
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
  $("outScoreParts").hidden = $("pesBreakdown").hidden;
  if (!a) return;
  // PES 1.0 runs 0-10, so shares need two decimals to stay readable.
  const digits = state.view.report.vector ? 2 : 1;
  const points = (v) =>
    `${v > 0 ? "+" : v < 0 ? "−" : ""}${Math.abs(v).toLocaleString("en-US", { maximumFractionDigits: digits, minimumFractionDigits: digits })}`;
  const fill = (list, items, label, detail) => {
    clear(list);
    const largest = Math.max(...items.map((i) => Math.abs(i.shapley)), 0.0001);
    for (const item of items.slice(0, PES_ROWS)) {
      const row = node("li", item.shapley < 0 ? "negative" : "");
      const text = node("div", "pes-row-text");
      text.append(
        node("strong", "", label(item)),
        node("small", "muted", detail(item)),
      );
      const bar = node("span", "pes-bar");
      bar.style.setProperty(
        "--share",
        `${(Math.abs(item.shapley) / largest) * 100}%`,
      );
      row.append(text, bar, node("span", "pes-points", points(item.shapley)));
      row.title = `Contribution ${item.shapley} score points · evidence ${item.evidence_ids.join(", ")}`;
      list.append(row);
    }
    if (items.length > PES_ROWS)
      list.append(
        node("li", "pes-more muted", `+${items.length - PES_ROWS} more`),
      );
  };
  fill(
    $("pesFacts"),
    a.facts,
    (f) => f.value,
    (f) =>
      f.source === "account"
        ? "confirmed account · reach and linkage"
        : `${GRAPH_TYPES[f.category] || f.category} · ${f.source === "derived" ? "clue" : "observed"} · ${accountName(f.candidate_id)}`,
  );
  fill(
    $("pesAccounts"),
    a.accounts,
    (x) => accountName(x.id),
    (x) => `${x.evidence_ids.length} evidence items`,
  );
  const report = state.view.report;
  const total = report.vector
    ? `Total exposure score ${Number(report.pes).toFixed(1)} of 10 (${report.vector})`
    : `Total exposure score ${Number(report.pes).toLocaleString("en-US", { maximumFractionDigits: 2 })}`;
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
  personal_trust_request: "Message from someone close",
  marketplace_request: "Marketplace deal",
  courier_parcel: "Courier or parcel problem",
  job_recruiter: "Job vacancy or recruiter",
  account_security: "Account security or OTP",
  it_helpdesk: "IT helpdesk",
  reunion_alumni: "Alumni reunion",
};
const SCENARIO_HINTS = {
  work_related_request:
    "A message that poses as a colleague, client or employer.",
  community_event: "An invitation tied to a hobby, community or event.",
  campus_request:
    "A message that poses as the campus, a lecturer or classmates.",
  personal_trust_request:
    "A message that poses as a close friend or family member.",
  marketplace_request:
    "A buyer or seller with a fake order, transfer proof or pickup.",
  courier_parcel: "A courier holding a parcel that needs a fee.",
  job_recruiter: "A recruiter with a vacancy or interview offer.",
  account_security: "A platform or bank asking for a code or verification.",
  it_helpdesk: "Workplace IT asking for a password or a remote install.",
  reunion_alumni: "The alumni office or an old classmate from your school.",
};
const scenarioName = (id) => SCENARIO_NAMES[id] || id.replaceAll("_", " ");
// Scenario mapping: each pretext class needs a set of fact categories; the
// report says which ones the confirmed accounts already reveal.
function renderScenarios() {
  const r = state.view?.report;
  const list = r?.scenarios || [];
  const accepted = Object.values(r?.identity_states || {}).includes("ACCEPTED");
  $("scenarios").hidden = !state.output?.scenarios_generated || !list.length || !accepted || changed() > 0;
  if ($("scenarios").hidden) return;
  const threshold = r.remediation?.scenario_threshold ?? 0.5;
  const ordered = [...list].sort(
    (a, b) => b.support - a.support || a.id.localeCompare(b.id),
  );
  const open = ordered.filter((s) => s.support >= threshold).length;
  $("scenariosNote").textContent =
    `${open} of ${list.length} open · attack stories are generated only for open themes · open means ${Math.round(threshold * 100)}% or more of the prerequisites are public`;
  const target = $("scenarioList");
  clear(target);
  for (const s of ordered) {
    const isOpen = s.support >= threshold;
    const li = node("li", isOpen ? "open" : "");
    const head = node("div", "scenario-head");
    head.append(
      node("strong", "", scenarioName(s.id)),
      node(
        "span",
        "scenario-state",
        `${isOpen ? "Open" : "Closed"} · ${Math.round(s.support * 100)}%`,
      ),
    );
    const needs = node("ul", "scenario-needs");
    for (const c of s.met || []) {
      const chip = node(
        "li",
        "met",
        `✓ ${GRAPH_TYPES[c] || c.replaceAll("_", " ")}`,
      );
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
      hooks.push(
        `${value} (${GRAPH_TYPES[f.category] || f.category.replaceAll("_", " ")})`,
      );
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
    li.title = s.evidence_ids.length
      ? `Evidence: ${s.evidence_ids.join(", ")}`
      : "No supporting evidence";
    target.append(li);
  }
}
function renderRemediation() {
  const m = state.view?.report?.remediation;
  $("remediation").hidden = !m || changed() > 0;
  if (!m) return;
  const scenario = scenarioName;
  const category = (c) => GRAPH_TYPES[c] || c.replaceAll("_", " ");
  const score = (v) =>
    Number(v).toLocaleString("en-US", {
      maximumFractionDigits: 1,
      minimumFractionDigits: 1,
    });
  const threshold = `${Math.round(m.scenario_threshold * 100)}%`;
  $("remediationMethod").textContent =
    m.method === "exact"
      ? "Cheapest combinations found"
      : "Too many categories to calculate exactly";
  $("remediationOpen").hidden = !state.output?.scenarios_generated;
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
      node(
        "span",
        "remediation-score",
        `PES ${score(m.pes_before)} → ${score(o.pes_after)}`,
      ),
    );
    if (o.vector_after) head.title = `After: ${o.vector_after}`;
    // The same value on several pages is hidden on each of them; list it
    // once with the places it appears.
    const groups = new Map();
    for (const a of o.actions) {
      const key = `${a.category}|${a.value.toLowerCase()}`;
      if (!groups.has(key))
        groups.set(key, { value: a.value, category: a.category, places: [] });
      groups.get(key).places.push(a);
    }
    const facts = node("ul", "remediation-facts");
    for (const g of groups.values()) {
      const li = node("li");
      const where = g.places.map((p) => accountName(p.candidate_id)).join("; ");
      li.append(
        node("span", "", g.value),
        node(
          "small",
          "muted",
          ` · ${g.places.length > 1 ? `${g.places.length} places: ` : ""}${where}`,
        ),
      );
      li.title = g.places
        .map(
          (p) =>
            `${category(p.category)} · ${p.source === "derived" ? "clue" : "observed"} · cost ${p.cost} · evidence ${p.evidence_ids.join(", ")}`,
        )
        .join(" | ");
      facts.append(li);
    }
    const after = Object.entries(o.scenario_support_after)
      .map(([id, s]) => `${scenario(id)} ${Math.round(s * 100)}%`)
      .join(" · ");
    row.append(
      head,
      facts,
      node(
        "small",
        "muted",
        `${groups.size} facts in ${o.actions.length} places · cost ${score(o.cost)} · after: ${after}`,
      ),
    );
    list.append(row);
  });
}
function updateDraftBar() {
  renderPES();
  const count = changed();
  $("draftSummary").textContent = count
    ? `${count} unsaved changes`
    : "Saved";
  $("saveReview").disabled = !count || !!state.job;
  const saved = state.view?.cards.filter((c) => c.decision === "CONFIRM") || [];
  const mine = state.view?.cards.filter((c) => candidateDecision(c) === "CONFIRM") || [];
  $("deepSearch").textContent = state.job ? "Searching…" : `Deep Search (${saved.length})`;
  // The sample's Deep Search replays prepared results without the network.
  $("deepSearch").disabled = !saved.length || !!state.job;
  $("reviewDeep").textContent = state.job ? "Searching…" : mine.length ? `Deep Search (${mine.length})` : "Deep Search";
  $("reviewDeep").disabled = !!state.job;
  $("openReport").setAttribute("aria-disabled", String(!saved.length || !!count));
  persistWorkspace();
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
  // The company/location hints panel mirrors the optional story steps. Let the
  // hints overwrite the step values when the operator typed into the panel, so
  // the displayed field is the one used.
  const company = $("company").value.trim() || state.story.values[1];
  const location = $("location").value.trim() || state.story.values[2];
  const site = $("site").value.trim();
  return {
    query,
    platform: $("queryPlatform").value,
    company,
    location,
    site,
    organizations,
    discover_accounts: $("discoverAccounts").checked,
  };
}

async function showInlineReport(show) {
  if (!state.view) return;
  if (show && (changed() || state.claimDraft.size)) {
    toast("Save your review before viewing the report.");
    return;
  }
  $("inlineReport").hidden = !show;
  $("caseWorkbench").hidden = show;
  $("openReport").hidden = !show;
  // Deep Search sits beside the case title on the results, in plain view.
  $("caseDeeper").hidden = !show;
  if (show) {
    const id = state.view.id;
    $("consolidatedOutput").textContent = "Loading output…";
    const result = await api(`/api/cases/${encodeURIComponent(id)}/output`);
    if (state.view?.id !== id) return;
    state.output = result;
    state.outputMenu = "overview";
    renderOutput(result);
    // The map is drawn when its menu opens, so its layout fits the page.
    window.scrollTo?.({ top: 0 });
  }
  persistWorkspace();
}
$("openReport").addEventListener("click", (event) => {
  event.preventDefault();
  if (!state.view?.cards.some((c) => c.decision === "CONFIRM")) return toast("Save at least one candidate first.");
  showInlineReport($("inlineReport").hidden).catch((e) => toast(e.message, true));
});

async function openCase(id) {
  if (
    (changed() || state.claimDraft.size || state.factDraft.size) &&
    !window.confirm("You have unsaved decisions. Discard this draft?")
  )
    return;
  const view = await api(`/api/cases/${encodeURIComponent(id)}`);
  state.claimDraft = new Map();
  state.factDraft = new Map();
  // A saved review reopens the same search, so its open groups stay open.
  if (state.view?.title !== view.title) {
    state.groupOpen = {};
    state.groupLimit = {};
  }
  state.view = view;
  state.output = null;
  clear($("generatedScenarios")).hidden = true;
  $("generateScenarios").hidden = true;
  state.factFilter = "all";
  state.factCategory = "All";
  state.comparePlan = false;
  $("factQuery").value = "";
  $("evidenceQuery").value = "";
  state.freshFacts = new Set();
  state.graphSelected = null;
  // With no confirmed account the confirmed-only map is empty, so start
  // from all candidates; once identities are confirmed, start from those.
  $("includeUnconfirmed").checked = !graphCounts(view.confirmed_graph).accounts;
  state.draft = new Map(view.cards.map((c) => [c.candidate_id, c.decision]));
  state.original = new Map(state.draft);
  state.selected =
    (
      view.cards.find((c) => c.decision === "CONFIRM") ||
      view.cards.find(
        (c) => view.relevance?.[c.candidate_id]?.level === "likely",
      ) ||
      view.cards[0] ||
      {}
    ).candidate_id || "";
  state.story = { step: 0, values: [view.title, "", ""] };
  showStoryStep(false);
  document.body.classList.add("has-case");
  $("ambientScene").setAttribute("data-step", "3");
  emitScene("pmiyc:journey", { step: 3 });
  $("workspace").hidden = false;
  $("demoBanner").hidden = !view.demo;
  const confirmed = view.cards.find((c) => c.decision === "CONFIRM" && c.name);
  const clue =
    view.snapshot.search?.company || view.snapshot.search?.organizations?.[0];
  $("caseTitle").textContent =
    confirmed?.name || [view.title, clue].filter(Boolean).join(" / ");
  const snapshot = view.snapshot;
  const updated = new Date(snapshot.search?.updated_at || NaN);
  $("caseSubtitle").textContent = Number.isNaN(updated.getTime())
    ? ""
    : readableDate(updated);
  $("openReport").href = "#output";
  $("candidateCount").textContent = view.cards.length;
  const sources = new Set(
    (snapshot.evidence || []).flatMap((e) =>
      (e.sources || []).map((s) => host(s.url)),
    ),
  );
  $("sourceCount").textContent = sources.size;
  $("caseCounts").textContent = view.cards.length
    ? `${plural(view.cards.length, "page")} found on ${plural(sources.size, "website")}`
    : "";
  $("confirmedCount").textContent = view.cards.filter(
    (c) => c.decision === "CONFIRM",
  ).length;
  renderPES();
  $("candidateFilter").value = "all";
  $("resultQuery").value = "";
  renderCandidates();
  renderDetail();
  updateDraftBar();
  showInlineReport(false);
  await refreshHistoryCount();
  persistWorkspace();
  return true;
}
function matchesResult(card, query, view) {
  const terms = query.normalize("NFKC").toLocaleLowerCase().trim().split(/\s+/).filter(Boolean);
  if (!terms.length) return true;
  const evidence = (view.snapshot?.evidence || []).filter((e) => e.candidate_id === card.candidate_id);
  const values = (value) => {
    if (typeof value === "string") return [value];
    if (Array.isArray(value)) return value.flatMap(values);
    if (value && typeof value === "object") return Object.values(value).flatMap(values);
    return [];
  };
  const text = values([card.name, card.title, card.url, platforms[platform(card.url)], card.names, card.claims, card.social_posts, evidence]).join(" ").normalize("NFKC").toLocaleLowerCase();
  return terms.every((term) => text.includes(term));
}
// Candidates are grouped by how many search clues their own text repeats.
// The grouping only orders the review; every row still needs a decision.
const CANDIDATE_GROUPS = [
  { key: "likely", label: "Similar matches", hint: "Matched your clues or a confirmed account", bulk: "me" },
  { key: "possible", label: "More to review", hint: "Other pages from your search" },
  { key: "hidden", label: "Ruled out", hint: "Pages you marked as Not me" },
];
const CANDIDATE_BATCH = 60;
const CANDIDATE_CHIPS = [
  ["all", "All"],
  ["PENDING", "Not checked"],
  ["CONFIRM", "Mine"],
  ["hidden", "Ruled out"],
];
// Only a page the operator marked Not me folds away. A save records every
// unchecked page as UNSURE, which means "no answer yet", not "not chosen", so
// those pages stay in their group and remain reachable later. The saved
// decision decides, not the draft, so a row never jumps away on click.
const SET_ASIDE = new Set(["REJECT"]);
function setAside(card) {
  return SET_ASIDE.has(card.decision);
}
function candidateDecision(card) {
  return state.draft.get(card.candidate_id) || card.decision;
}
// A row still needs a decision when it was never looked at (PENDING) or was
// saved without an answer (UNSURE). Both count as not checked.
function undecided(card) {
  const decision = candidateDecision(card);
  return decision === "PENDING" || decision === "UNSURE";
}
function candidateGroup(card) {
  if (setAside(card)) return "hidden";
  const level = state.view.relevance?.[card.candidate_id]?.level;
  return level === "likely" ? "likely" : "possible";
}
function candidateLabel(card) {
  return card.name || card.title || host(card.url);
}
// Each site's own mark, drawn small, so a row says where it lives at a
// glance. Shapes are [tag, attributes]; "f" fills, the rest are outlines.
const PLATFORM_ICONS = {
  instagram: [["rect", { x: 3.5, y: 3.5, width: 17, height: 17, rx: 5 }], ["circle", { cx: 12, cy: 12, r: 3.8 }], ["circle", { cx: 16.9, cy: 7.1, r: 1.1, class: "f" }]],
  github: [["path", { class: "f", transform: "translate(2 2) scale(1.25)", d: "M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z" }]],
  linkedin: [["rect", { x: 3.5, y: 3.5, width: 17, height: 17, rx: 3 }], ["path", { d: "M8.2 10.5V16.5M11.8 16.5V10.5M11.8 13.2c0-1.7 1-2.7 2.4-2.7s2.2.9 2.2 2.7v3.3" }], ["circle", { cx: 8.2, cy: 7.6, r: 1, class: "f" }]],
  x: [["path", { d: "M5 4.5h3.6L19 19.5h-3.6zM18.6 4.5l-5.4 6.2M10.8 13.3l-5.4 6.2" }]],
  facebook: [["circle", { cx: 12, cy: 12, r: 8.5 }], ["path", { d: "M14.6 8.4h-1.4c-1.1 0-1.9.8-1.9 1.9V20.5M9.2 13.2h5" }]],
  youtube: [["rect", { x: 2.8, y: 5.8, width: 18.4, height: 12.4, rx: 4 }], ["path", { class: "f", d: "M10.3 9.3v5.4l4.6-2.7z" }]],
  tiktok: [["path", { d: "M13.6 3.8v10.9a3.3 3.3 0 1 1-3.3-3.3M13.6 3.8c.4 2.4 1.9 3.9 4.6 4.1" }]],
  reddit: [["ellipse", { cx: 12, cy: 14, rx: 7.5, ry: 5.5 }], ["path", { d: "M12 8.5l1.1-4.3 3.4.9M9.6 16.4c1.5.9 3.3.9 4.8 0" }], ["circle", { cx: 17.6, cy: 5.3, r: 1.3 }], ["circle", { cx: 9.4, cy: 13.4, r: 0.9, class: "f" }], ["circle", { cx: 14.6, cy: 13.4, r: 0.9, class: "f" }]],
  pinterest: [["circle", { cx: 12, cy: 12, r: 8.5 }], ["path", { d: "M10.9 20.3l2-8.3M9.4 13.6c-.9-2.9 1.1-5.4 3.6-5.4 2.3 0 3.6 1.6 3.6 3.6 0 2.3-1.3 4.2-3.2 4.2-.9 0-1.6-.6-1.4-1.6" }]],
  threads: [["path", { d: "M15.7 11.3c-.4-2-1.8-3-3.6-3-2.3 0-3.6 1.6-3.6 3.7s1.3 3.6 3.4 3.6c2.2 0 3.6-1.5 3.6-4.3 0-3.4-2.1-6-5.6-6S4 8 4 12s2.6 7.5 7.9 7.5c2.6 0 4.6-.9 5.8-2.6" }]],
  bluesky: [["path", { class: "f", d: "M12 11.2C10.4 8 6.9 5 4.9 5 3.6 5 3 6 3 7.2c0 1 .5 4.1 1.1 4.8 1 1.1 2.6 1.3 3.9 1.1-2.6.5-3.4 2-2.1 3.4 2.4 2.5 4.6-.5 6.1-3.7 1.5 3.2 3.7 6.2 6.1 3.7 1.3-1.4.5-2.9-2.1-3.4 1.3.2 2.9 0 3.9-1.1.6-.7 1.1-3.8 1.1-4.8C21 6 20.4 5 19.1 5c-2 0-5.5 3-7.1 6.2z" }]],
  devto: [["rect", { x: 2.8, y: 5.8, width: 18.4, height: 12.4, rx: 2.5 }], ["path", { d: "M6.6 9.5v5h1.2c1 0 1.6-.7 1.6-1.6v-1.8c0-.9-.6-1.6-1.6-1.6zM13.4 9.5h-2.2v5h2.2M11.2 12h1.9M14.6 9.5l1.4 5 1.4-5" }]],
  web: [["circle", { cx: 12, cy: 12, r: 8.5 }], ["ellipse", { cx: 12, cy: 12, rx: 3.6, ry: 8.5 }], ["path", { d: "M3.5 12h17" }]],
};
function platformIcon(p) {
  const icon = svgNode("svg", { viewBox: "0 0 24 24", "aria-hidden": "true", focusable: "false" });
  for (const [tag, attrs] of PLATFORM_ICONS[p] || PLATFORM_ICONS.web) icon.append(svgNode(tag, attrs));
  return icon;
}
function platformBadge(p, className = "avatar") {
  const badge = node("span", `${className} ${p}`);
  badge.title = platforms[p] || p;
  badge.append(platformIcon(p));
  return badge;
}
// One line of the candidate's own public text, so a row can be judged
// without opening it.
function candidateSnippet(card) {
  const own = (state.view.snapshot?.evidence || []).filter(
    (e) => e.candidate_id === card.candidate_id && e.status !== "REJECTED" && typeof e.value === "string",
  );
  const pick = ["page_description", "bio", "profile_bio", "headline", "page_title"]
    .map((type) => own.find((e) => e.type === type && e.value.trim()))
    .find(Boolean);
  return (pick?.value || card.title || "").replace(/\s+/g, " ").trim().slice(0, 220);
}
// Me and Not me toggle: a second click returns the row to Not checked.
function decideCandidate(id, decision) {
  if (state.job) return;
  const card = state.view?.cards.find((c) => c.candidate_id === id);
  if (!card) return;
  state.draft.set(id, candidateDecision(card) === decision ? "PENDING" : decision);
  renderCandidates();
  renderDetail();
  updateDraftBar();
}
function decisionButton(className, label, pressed, onClick, describe) {
  const button = node("button", className + (pressed ? " pressed" : ""), label);
  button.type = "button";
  button.disabled = !!state.job;
  button.setAttribute("aria-pressed", String(pressed));
  button.setAttribute("aria-label", describe);
  button.addEventListener("click", onClick);
  return button;
}
function candidateRow(card) {
  const p = platform(card.url);
  const decision = candidateDecision(card);
  const label = candidateLabel(card);
  const row = node(
    "li",
    "candidate-row" +
      (card.candidate_id === state.selected ? " selected" : "") +
      (decision === "REJECT" ? " rejected" : "") +
      (decision === "CONFIRM" ? " confirmed" : ""),
  );
  const open = node("button", "candidate-open");
  open.type = "button";
  open.setAttribute("aria-pressed", String(card.candidate_id === state.selected));
  open.setAttribute("aria-label", `Show why ${label} on ${platforms[p] || host(card.url)} might be you`);
  const summary = node("span", "candidate-summary");
  const top = node("span", "candidate-line");
  top.append(
    node("strong", "", label),
    node("span", "account-label", host(card.url)),
  );
  if (decision !== state.original.get(card.candidate_id))
    top.append(node("span", "draft-mark", "not saved yet"));
  const detail = node("span", "candidate-detail");
  const reasons = state.view.relevance?.[card.candidate_id]?.reasons || [];
  const clues = card.linked_from ? ["Linked from " + host(card.linked_from), ...reasons] : reasons;
  for (const reason of clues.slice(0, 2)) detail.append(node("span", "reason-chip", reason));
  const snippet = candidateSnippet(card);
  if (snippet) detail.append(node("span", "candidate-snippet", snippet));
  summary.append(top, detail);
  open.append(platformBadge(p), summary);
  open.addEventListener("click", () => {
    state.selected = card.candidate_id;
    renderCandidates();
    renderDetail();
  });
  const actions = node("div", "row-actions");
  actions.setAttribute("role", "group");
  actions.setAttribute("aria-label", "Is this you?");
  actions.append(
    decisionButton("decide-me", "Me", decision === "CONFIRM", () => decideCandidate(card.candidate_id, "CONFIRM"), `${label} is me`),
    decisionButton("decide-not", "Not me", decision === "REJECT", () => decideCandidate(card.candidate_id, "REJECT"), `${label} is not me`),
  );
  row.append(open, actions);
  return row;
}
function renderCandidateGroup(list, group, cards, searching) {
  const section = node("section", "candidate-group");
  section.setAttribute("aria-label", group.label);
  const hasMine = cards.some((c) => candidateDecision(c) === "CONFIRM" || c.candidate_id === state.selected);
  const open = state.groupOpen[group.key] ?? (searching || hasMine || group.key !== "hidden");
  const head = node("div", "group-head");
  const toggle = node("button", "group-toggle");
  toggle.type = "button";
  toggle.setAttribute("aria-expanded", String(open));
  const title = node("span", "group-title");
  title.append(node("strong", "", group.label), node("span", "group-count", ` (${cards.length})`));
  const chevron = node("span", "group-chevron");
  chevron.setAttribute("aria-hidden", "true");
  toggle.append(chevron, title, node("span", "group-hint", group.hint));
  toggle.addEventListener("click", () => {
    state.groupOpen[group.key] = !open;
    renderCandidates();
  });
  head.append(toggle);
  const pending = cards.filter(undecided);
  if (group.bulk && pending.length > 1) {
    const bulk = node(
      "button",
      "group-bulk",
      `Mark all ${pending.length} as me`,
    );
    bulk.type = "button";
    bulk.disabled = !!state.job;
    bulk.addEventListener("click", () => {
      for (const c of pending) state.draft.set(c.candidate_id, "CONFIRM");
      renderCandidates();
      renderDetail();
      updateDraftBar();
    });
    head.append(bulk);
  }
  section.append(head);
  if (open) {
    // Long result lists are drawn in batches so hundreds of pages stay fast.
    const limit = state.groupLimit[group.key] || CANDIDATE_BATCH;
    const rows = node("ul", "group-rows");
    for (const card of cards.slice(0, limit)) rows.append(candidateRow(card));
    section.append(rows);
    if (cards.length > limit) {
      const more = node("button", "group-more", `Show ${Math.min(CANDIDATE_BATCH, cards.length - limit)} more`);
      more.type = "button";
      more.addEventListener("click", () => {
        state.groupLimit[group.key] = limit + CANDIDATE_BATCH;
        renderCandidates();
      });
      section.append(more);
    }
  }
  list.append(section);
}
function candidateFilterMatch(card, filter) {
  if (filter === "all") return true;
  if (filter === "hidden") return candidateGroup(card) === "hidden";
  if (filter === "likely") return state.view.relevance?.[card.candidate_id]?.level === "likely";
  // "Not checked" covers both a row never looked at and one saved without an
  // answer, so a saved review does not make unanswered pages look done.
  if (filter === "PENDING") return undecided(card);
  return candidateDecision(card) === filter;
}
function renderCandidateChips() {
  const box = clear($("candidateChips"));
  const filter = $("candidateFilter").value;
  for (const [value, label] of CANDIDATE_CHIPS) {
    const shown = shownCards();
    const count = value === "all"
      ? shown.length
      : shown.filter((c) => candidateFilterMatch(c, value)).length;
    const chip = node("button", "candidate-chip" + (filter === value ? " active" : ""));
    chip.type = "button";
    chip.setAttribute("aria-pressed", String(filter === value));
    chip.append(node("span", "", label), node("span", "chip-count", String(count)));
    chip.addEventListener("click", () => {
      $("candidateFilter").value = value;
      renderCandidates();
    });
    box.append(chip);
  }
}
function renderReviewGuide() {
  const cards = state.view.cards;
  const worth = shownCards().filter((c) => !setAside(c));
  const checked = worth.filter((c) => !undecided(c)).length;
  $("reviewGuide").hidden = !worth.length;
  $("reviewProgressText").textContent = `${checked} / ${worth.length} reviewed`;
  $("reviewProgressBar").value = worth.length ? Math.round((checked / worth.length) * 100) : 0;
  const mine = cards.filter((c) => candidateDecision(c) === "CONFIRM").length;
  $("reviewMine").textContent = mine;
  $("reviewNot").textContent = cards.filter((c) => candidateDecision(c) === "REJECT").length;
  $("reviewContinue").disabled = false;
  $("reviewContinue").title = state.job ? "Read the results of the pages you saved while this search runs" : "";
}
// The panel explains the selected row; the row itself holds Me / Not me.
function renderDetailReasons() {
  const card = state.view?.cards.find((c) => c.candidate_id === state.selected);
  const reasons = clear($("evidenceReasons"));
  const list = card
    ? [...(card.linked_from ? ["Linked from " + host(card.linked_from)] : []), ...(state.view.relevance?.[card.candidate_id]?.reasons || [])]
    : [];
  for (const reason of list) reasons.append(node("li", "", reason));
  reasons.hidden = !list.length;
}
// The account a LinkedIn address belongs to: "mira-example" for
// linkedin.com/in/mira-example and for its posts, which keep the same handle
// in /posts/mira-example_.... A post by your own account is not a namesake.
function linkedInHandle(value) {
  try {
    const parts = new URL(value).pathname.split("/").filter(Boolean);
    if (parts[0] === "in" && parts[1]) return parts[1].toLowerCase();
    if (parts[0] === "posts" && parts[1]) return parts[1].split("_")[0].toLowerCase();
  } catch {}
  return "";
}
// Once one LinkedIn profile is marked as yours, other LinkedIn profiles are
// namesakes and stay out of the list. Your own posts and pages by that same
// account stay in. Chips and groups count the same rows.
function shownCards() {
  const mine = new Set(state.view.cards
    .filter((card) => platform(card.url) === "linkedin" && candidateDecision(card) === "CONFIRM")
    .map((card) => linkedInHandle(card.url))
    .filter(Boolean));
  if (!mine.size) return state.view.cards;
  return state.view.cards.filter((card) =>
    platform(card.url) !== "linkedin" ||
    candidateDecision(card) === "CONFIRM" ||
    mine.has(linkedInHandle(card.url)));
}
function renderCandidates() {
  if (!state.view) return;
  const list = clear($("candidateList"));
  const filter = $("candidateFilter").value;
  const relevance = state.view.relevance || {};
  const query = $("resultQuery").value;
  // Saved decisions, not drafts, set the order, so rows do not jump on click.
  const order = (c) => (c.decision === "CONFIRM" ? 0 : 1);
  const cards = shownCards()
    .filter((c) => candidateFilterMatch(c, filter))
    .filter((c) => matchesResult(c, query, state.view))
    .map((c, i) => [c, i])
    .sort((a, b) => order(a[0]) - order(b[0]) || a[1] - b[1])
    .map(([c]) => c);
  $("noCandidates").hidden = !!cards.length;
  $("clearResultQuery").hidden = !query;
  $("resultCount").textContent = `${cards.length} of ${shownCards().length} candidates`;
  $("candidateEmptyTitle").textContent = state.view.cards.length ? "No matching results" : "No candidates to review yet";
  $("candidateEmptyText").textContent = state.view.cards.length ? "Try another keyword or change the review filter." : "Check source diagnostics or try another public clue.";
  if (!cards.some((c) => c.candidate_id === state.selected)) {
    state.selected = cards[0]?.candidate_id || null;
    renderDetail();
  }
  const searching = !!query.trim() || filter !== "all";
  for (const group of CANDIDATE_GROUPS) {
    const inGroup = cards.filter((c) => candidateGroup(c) === group.key);
    if (inGroup.length) renderCandidateGroup(list, group, inGroup, searching);
  }
  renderCandidateChips();
  renderReviewGuide();
  renderDetailReasons();
  persistWorkspace();
}
function sourceMeta(container, sources, candidateURL) {
  for (const s of sources || []) {
    let sourceURL = s.url;
    try {
      const parsed = new URL(sourceURL);
      if (["127.0.0.1", "localhost", "[::1]"].includes(parsed.hostname) && candidateURL) sourceURL = candidateURL;
    } catch {}
    container.append(
      safeLink(sourceURL, host(sourceURL)),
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
    row.append(
      node("p", "source-meta", `Name in source: “${claim.subject_quote}”`),
    );
  sourceMeta(row, claim.sources);
  if (!state.claimDraft.size) return row;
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
      persistWorkspace();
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
      "What this page says about work or study, quoted as written. Use it to judge whether the page is yours; you check which details are really yours in your results.",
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
        node("p", "", step.status),
        node("p", "", step.reason),
      );
      if (step.from_url) row.append(node("p", "", "From: " + step.from_url));
      if (step.url) row.append(safeLink(step.url));
      content.append(row);
    }
    return;
  }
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
      (a, b) => Number(first.includes(b.type)) - Number(first.includes(a.type)),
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
          search_snippet: "Content snippet",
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
    sourceMeta(row, e.sources, card.url);
    content.append(row);
  }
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
  const defaults = state.view.deeper_clues?.[card.candidate_id] || {};
  const subject = Object.hasOwn(defaults, "name")
    ? defaults.name
    : card.name && !card.name.startsWith("@")
      ? card.name
      : session.name || (/^https?:|:|@/.test(title) ? "" : title);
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
  $("deeperNameLabel").textContent =
    defaults.name_origin === "candidate"
      ? "Name from selected profile"
      : defaults.name_origin === "posts"
        ? "Name from your own posts"
        : "Name clue";
  $("deeperUsername").value = defaults.username
    ? `${defaults.platform}:@${defaults.username}`
    : "No profile handle found";
  $("deeperCompany").value =
    defaults.company || organizations[0] || session.company || "";
  $("deeperUnit").value = units[0] || "";
  $("deeperSite").value = defaults.site || siteScope(card.url);
  $("deeperLocation").value =
    defaults.location ||
    snapshotCandidate(card).location ||
    session.location ||
    "";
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
    const view = await api(`/api/cases/${encodeURIComponent(caseId)}/review`, {
      method: "POST",
      body: JSON.stringify({
        decisions: reviewDecisions(),
        reason: $("deeperReason").value.trim() || "Pages chosen by the person assessed before Deep Search.",
      }),
    });
    caseId = deeper.caseId = view.id;
    state.original = new Map(state.draft);
    await openCase(caseId);
  }
  const name = $("deeperName").value.trim();
  const company = $("deeperCompany").value.trim();
  const job = await api(`/api/cases/${encodeURIComponent(caseId)}/deepen`, {
    method: "POST",
    body: JSON.stringify({
      candidate_ids: deeper.candidateIds || savedCandidates().map((c) => c.candidate_id),
      other_information: $("deeperReason").value.trim(),
      authorized: $("deeperAuthorized").checked,
      authorization: new FormData($("deeperForm")).get("deeperAuthorization"),
      name,
      company,
      unit: $("deeperUnit").value.trim(),
      site: $("deeperSite").value.trim().toLowerCase(),
      location: $("deeperLocation").value.trim(),
    }),
  });
  $("deeperDialog").close();
  state.pending = null;
  state.draft = new Map(state.original);
  state.story.values[0] =
    [name, company].filter(Boolean).join(" · ") || deeper.url;
  watchJob(job, "Deep Search in progress");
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
  place_visited: "Place in a post",
  event_label: "Event",
  public_event: "Event",
  hashtag: "Hashtag",
  mention: "Account mention",
  post: "Post",
  hobby: "Hobby / interest",
  workplace: "Workplace",
  professional_relationship: "Professional relationship",
  messaging_account: "Messaging account",
  direct_message: "Direct messages",
  community: "Online community",
  identifier: "ID number",
  birth_info: "Birth details",
  family: "Family",
  partner: "Partner",
  friend: "Friend",
  colleague: "Colleague",
  other: "Other tie",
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
  "group-activity":
    "The subject reacted to or commented on a post in this group",
  "number-next-to-name":
    "Number written next to the name (student or member ID)",
  "member-of": "“Member of …” phrase",
  "from-organization": "Institution written right after “from”, “dari”, “at” …",
  "caption-person": "A person named in the subject's own caption",
};
const GRAPH_SCOPES = {
  profile: "Read from the subject's own profile or a confirmed page.",
  "near-name": "Read from text right next to the subject's name.",
  page: "Read elsewhere on a page that mentions the subject; describes the setting, not necessarily the subject.",
};
function graphBase() {
  return !state.comparePlan && $("includeUnconfirmed").checked
    ? state.view.graph
    : state.view.confirmed_graph;
}
// Facts after the derived-clue switch, before category filters. People named
// in the captions are entities and belong in the same column.
function graphFacts(graph) {
  const derived = state.comparePlan || $("includeDerived").checked;
  return (graph.nodes || []).filter(
    (n) =>
      (n.kind === "fact" || n.kind === "person") &&
      (derived || n.status !== "DERIVED"),
  );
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
// A merged fact may have multiple owners. Match only unambiguous actions
// and mark the specific account link, never all sources of the same value.
function graphFactMatch(graph, fact, owner) {
  const aliases = { public_event: "event_label", workplace: "organization_label", email: "page_email", location: "location_label" };
  const matches = (graph?.nodes || []).filter((n) =>
    n.kind === "fact" && n.label.toLowerCase() === fact.value.toLowerCase() &&
    (n.type === fact.category || n.type === aliases[fact.category]) &&
    (!owner || (n.accounts?.includes(owner) &&
      fact.evidence_ids?.some((id) => n.evidence_ids?.includes(id)))));
  return matches.length === 1 ? matches[0] : null;
}
function projectedLinks(graph, option) {
  if (!option?.actions?.length) return null;
  const links = new Map();
  for (const a of option.actions) {
    const owner = "account:" + a.candidate_id;
    const fact = graphFactMatch(graph, a, owner);
    if (!fact || !graph.edges?.some(e => e.from === owner && e.to === fact.id)) return null;
    if (!links.has(fact.id)) links.set(fact.id, new Set());
    links.get(fact.id).add(owner);
  }
  return links;
}

// The map is a grouped list, not a node-link diagram: one row per detail,
// grouped by the kind of exposure it is, with the pages it was found on and
// the points it contributes to the score. A caption is a source, so posts fold
// into one group instead of competing with the details they produced.
const MAP_GROUP_LIMIT = 8;
const MAP_STATUS_RANK = { OBSERVED: 0, ACCEPTED: 0, UNVERIFIED: 1, DERIVED: 2 };

// Shapley values name each scored fact by value and evidence ID; a map row
// takes the strongest match so "+0.42 pts" is that detail's own contribution.
function graphShapley() {
  const byEvidence = new Map(),
    byValue = new Map();
  for (const f of state.view?.report?.attributions?.facts || []) {
    const v = Number(f.shapley);
    if (!Number.isFinite(v) || v <= 0) continue;
    const key = `${f.category}|${(f.value || "").trim().toLowerCase()}`;
    if (v > (byValue.get(key) || 0)) byValue.set(key, v);
    for (const id of f.evidence_ids || [])
      if (v > (byEvidence.get(id) || 0)) byEvidence.set(id, v);
  }
  return { byEvidence, byValue };
}
function mapPoints(n, points) {
  let best =
    points.byValue.get(`${n.category}|${(n.label || "").trim().toLowerCase()}`) ||
    0;
  for (const id of n.evidence_ids || []) {
    const v = points.byEvidence.get(id) || 0;
    if (v > best) best = v;
  }
  return best;
}
function mapSiteLabel(n) {
  return n?.url ? host(n.url) : n?.label || "Unknown page";
}
// "reveals" edges run from a post to a detail read out of its caption. A
// detail a page also exposes stays with the page; only post-only rows are
// labelled as read from a caption.
function mapOrigins(graph) {
  const reveals = new Set(),
    exposed = new Set();
  for (const e of graph.edges || []) {
    if (e.kind === "reveals") reveals.add(e.to);
    else if (e.kind === "exposes" || e.kind === "suggests") exposed.add(e.to);
  }
  return (n) => (reveals.has(n.id) && !exposed.has(n.id) ? "post" : "page");
}
function graphGroups(facts, graph, points) {
  const origin = mapOrigins(graph);
  const groups = new Map();
  for (const n of facts) {
    const from = origin(n);
    const key = `${n.category || "other"}|${from}`;
    if (!groups.has(key))
      groups.set(key, {
        key,
        category: n.category || "other",
        origin: from,
        items: [],
      });
    groups.get(key).items.push(n);
  }
  const rank = (c) => {
    const i = GRAPH_CATEGORIES.findIndex(([k]) => k === c);
    return i < 0 ? GRAPH_CATEGORIES.length : i;
  };
  // What the score counts leads; unverified readings and clues follow.
  const sortKey = (n) => [
    -(mapPoints(n, points) || 0),
    MAP_STATUS_RANK[n.status] ?? 1,
    (n.label || "").toLowerCase(),
  ];
  const cmp = (a, b) => a[0] - b[0] || a[1] - b[1] || a[2].localeCompare(b[2]);
  for (const g of groups.values())
    g.items.sort((a, b) => cmp(sortKey(a), sortKey(b)));
  return [...groups.values()].sort(
    (a, b) =>
      (a.origin === "post") - (b.origin === "post") ||
      rank(a.category) - rank(b.category) ||
      b.items.length - a.items.length,
  );
}
function selectMapNode(id) {
  state.graphSelected = id;
  renderGraph();
  const button = $("graphCanvas").querySelector?.('[aria-pressed="true"]');
  button?.focus?.({ preventScroll: true });
}
function mapFactRow(n, ctx) {
  const { byId, points, plan, selected } = ctx;
  const button = node("button", "map-fact");
  button.type = "button";
  button.setAttribute("aria-pressed", String(n.id === selected));
  button.append(node("span", "map-fact-name", n.label));
  const owners = (n.accounts || []).map((id) => byId.get(id)).filter(Boolean);
  const meta = node("span", "map-fact-meta");
  meta.append(
    node(
      "span",
      "map-owners",
      owners.length
        ? owners.map(mapSiteLabel).join(" · ")
        : "No page in this view",
    ),
  );
  const affected = plan?.get(n.id);
  if (affected)
    meta.append(
      node(
        "span",
        "map-flag projected",
        affected.size === owners.length
          ? `Hide from ${plural(affected.size, "page")}`
          : `Hide from ${affected.size} of ${owners.length} pages`,
      ),
    );
  if (n.kind === "person")
    meta.append(node("span", "map-flag", GRAPH_TYPES[n.type] || "person"));
  else if (n.status === "DERIVED")
    meta.append(node("span", "map-flag clue", "clue from text"));
  else if (n.status === "UNVERIFIED")
    meta.append(node("span", "map-flag", "unverified"));
  if (state.freshFacts.has(n.id)) meta.append(node("span", "map-flag", "New"));
  const pts = mapPoints(n, points);
  if (pts >= 0.005)
    meta.append(node("span", "map-points", `+${pts.toFixed(2)} pts`));
  button.append(meta);
  button.title = [n.label, statusText(n)].filter(Boolean).join(" — ");
  button.addEventListener("click", () => selectMapNode(n.id));
  return button;
}
function mapGroup(group, ctx) {
  const fold = node("details", "map-group");
  fold.open = !state.mapClosed.has(group.key);
  fold.addEventListener("toggle", () => {
    if (fold.open) state.mapClosed.delete(group.key);
    else state.mapClosed.add(group.key);
  });
  const head = node("summary", "map-group-head");
  const title = node("span", "map-group-title");
  const category =
    (GRAPH_CATEGORIES.find(([c]) => c === group.category) || [, "Other"])[1] ||
    "Other";
  title.append(
    node("i", "cat-dot cat-" + group.category),
    node(
      "span",
      "",
      category + (group.origin === "post" ? " · read from your posts" : ""),
    ),
  );
  head.append(
    title,
    node("span", "map-group-count", plural(group.items.length, "detail")),
  );
  const list = node("ul", "map-list");
  const limit = state.mapLimit[group.key]
    ? group.items.length
    : MAP_GROUP_LIMIT;
  for (const n of group.items.slice(0, limit)) {
    const li = node("li");
    li.append(mapFactRow(n, ctx));
    list.append(li);
  }
  fold.append(head, list);
  if (group.items.length > limit) {
    const more = node(
      "button",
      "map-more",
      `Show ${group.items.length - limit} more`,
    );
    more.type = "button";
    more.addEventListener("click", () => {
      state.mapLimit[group.key] = true;
      renderGraph();
    });
    fold.append(more);
  }
  return fold;
}
// A post is where several details were read, not another disclosure. It stays
// folded: the caption is one line and the details it produced already sit in
// their own groups above it.
function mapPostGroup(posts, ctx) {
  const fold = node("details", "map-group map-posts");
  fold.open = state.mapClosed.has("posts") ? false : !!state.mapLimit.posts;
  fold.addEventListener("toggle", () => {
    if (fold.open) state.mapClosed.delete("posts");
    else state.mapClosed.add("posts");
  });
  const head = node("summary", "map-group-head");
  head.append(
    node("span", "map-group-title", `Posts read (${posts.length})`),
    node("span", "map-group-count", "source, not a detail"),
  );
  const list = node("ul", "map-list");
  const limit = state.mapLimit.posts ? posts.length : MAP_GROUP_LIMIT;
  for (const p of posts.slice(0, limit)) {
    const owner = ctx.byId.get((p.accounts || [])[0]);
    const button = node("button", "map-post");
    button.type = "button";
    button.setAttribute("aria-pressed", String(p.id === ctx.selected));
    button.append(
      node("span", "map-post-caption", p.label),
      node("span", "map-fact-meta", mapSiteLabel(owner)),
    );
    button.addEventListener("click", () => selectMapNode(p.id));
    const li = node("li");
    li.append(button);
    list.append(li);
  }
  fold.append(head, list);
  if (posts.length > limit) {
    const more = node(
      "button",
      "map-more",
      `Show ${posts.length - limit} more`,
    );
    more.type = "button";
    more.addEventListener("click", () => {
      state.mapLimit.posts = true;
      renderGraph();
    });
    fold.append(more);
  }
  return fold;
}

function renderGraph() {
  if (!state.view) return;
  const graph = graphBase() || { nodes: [], edges: [] };
  const canvas = clear($("graphCanvas"));
  const nodes = graph.nodes || [];
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const option = state.view.report?.remediation?.options?.[0];
  const plan = projectedLinks(state.view.confirmed_graph, option);
  const compare = !!plan && state.comparePlan;
  $("mapMode").hidden = !plan;
  $("mapCurrent").setAttribute("aria-pressed", String(!compare));
  $("mapCompare").setAttribute("aria-pressed", String(compare));
  $("mapTools").hidden = compare;
  // Captions are sources: they never join the detail groups, and the rows the
  // score never counts are counted separately in the summary.
  const posts = nodes.filter((n) => n.kind === "fact" && n.type === "post");
  const all = graphFacts(graph).filter((n) => n.type !== "post");
  renderGraphFilters(all);
  const facts = all.filter((n) => compare || !state.graphHidden.has(n.category));
  const points = graphShapley();
  renderGraphSummary(graph, facts, posts);
  const note = $("mapNote");
  note.textContent = compare
    ? `Projected PES ${state.view.report.remediation.pes_before} → ${option.pes_after}. “Hide” marks proposed removals. The snapshot stays unchanged.`
    : option?.actions?.length && !plan
      ? "Some actions could not be linked to specific evidence. Comparison unavailable."
      : "Select a detail to see where it was found. “pts” is the part of the score that detail accounts for.";
  const accounts = nodes.filter((n) => n.kind === "account");
  if (!accounts.length) {
    canvas.append(
      node(
        "p",
        "empty-detail",
        "No pages yet. Review pages or include unconfirmed candidates.",
      ),
    );
    renderGraphDetail(graph, byId, points);
    return;
  }
  const visible = new Set([...facts, ...posts].map((n) => n.id));
  if (
    state.graphSelected &&
    !visible.has(state.graphSelected) &&
    !accounts.some((a) => a.id === state.graphSelected)
  )
    state.graphSelected = null;
  // The first view leads with the detail that carries the most points, so the
  // panel explains the score instead of an arbitrary row.
  const top = facts
    .slice()
    .sort((a, b) => mapPoints(b, points) - mapPoints(a, points))[0];
  state.graphSelected = state.graphSelected || top?.id || accounts[0].id;
  const pages = node("div", "map-pages");
  for (const a of accounts) {
    const count = facts.filter((n) => (n.accounts || []).includes(a.id)).length;
    const chip = node("button", "map-page");
    chip.type = "button";
    chip.setAttribute("aria-pressed", String(a.id === state.graphSelected));
    chip.append(node("span", "", mapSiteLabel(a)), node("b", "", String(count)));
    chip.title = a.label;
    chip.addEventListener("click", () => selectMapNode(a.id));
    pages.append(chip);
  }
  canvas.append(pages);
  if (!facts.length && !posts.length) {
    canvas.append(node("p", "empty-detail", "No details match these filters."));
    renderGraphDetail(graph, byId, points);
    return;
  }
  const groups = node("div", "map-groups");
  const ctx = { byId, points, plan, selected: state.graphSelected };
  for (const g of graphGroups(facts, graph, points))
    groups.append(mapGroup(g, ctx));
  if (posts.length) groups.append(mapPostGroup(posts, ctx));
  canvas.append(groups);
  renderGraphDetail(graph, byId, points);
  const affected = plan?.get(state.graphSelected);
  if (affected)
    $("graphDetail").append(
      node("p", "muted", `Proposed removal from ${plural(affected.size, "page")}.`),
    );
  if (option && !$("briefStepsBlock").hidden) {
    const go = node("button", "text-button", "See the fix plan →");
    go.type = "button";
    go.addEventListener("click", () => showOutputMenu("fix"));
    $("graphDetail").append(go);
  }
  persistWorkspace();
}
$("mapCurrent").addEventListener("click", () => {
  state.comparePlan = false;
  renderGraph();
});
$("mapCompare").addEventListener("click", () => {
  state.comparePlan = true;
  renderGraph();
});
function renderGraphDetail(graph, byId, points) {
  const panel = clear($("graphDetail"));
  const n = state.graphSelected && byId.get(state.graphSelected);
  if (!n) {
    panel.append(
      node("p", "graph-detail-kicker", "Details"),
      node(
        "p",
        "muted",
        "Select a page or a detail to see where it came from. Clues read from titles and snippets are leads for review, not verified facts.",
      ),
    );
    return;
  }
  const kicker =
    n.type === "post"
      ? "Post · a caption you published"
      : n.kind === "fact"
        ? `${(GRAPH_CATEGORIES.find((c) => c[0] === n.category) || [, "Other"])[1]} · ${GRAPH_TYPES[n.type] || n.type}`
        : n.kind === "person"
          ? `People close to you · ${GRAPH_TYPES[n.type] || "person"}`
          : n.kind === "account"
            ? "Page"
            : "Subject";
  panel.append(
    node("p", "graph-detail-kicker", kicker),
    node("h4", "", n.label),
  );
  if (n.type === "post") {
    panel.append(
      node("p", "graph-badge", "A source, not a detail"),
      node(
        "p",
        "muted",
        "A caption is where several details were read. Those details sit in their own groups in the map.",
      ),
    );
    if (n.url) panel.append(safeLink(n.url, host(n.url) || n.url));
    return;
  }
  if (n.kind === "account") {
    panel.append(
      node(
        "p",
        "graph-badge" + (n.identity_state === "ACCEPTED" ? " ok" : ""),
        n.identity_state === "ACCEPTED"
          ? "Confirmed identity"
          : "Not confirmed",
      ),
    );
    if (n.url) panel.append(safeLink(n.url, host(n.url) || n.url));
    const facts = (graph.nodes || []).filter(
      (x) =>
        (x.kind === "fact" || x.kind === "person") &&
        x.type !== "post" &&
        (x.accounts || []).includes(n.id),
    );
    const posts = (graph.nodes || []).filter(
      (x) => x.type === "post" && (x.accounts || []).includes(n.id),
    ).length;
    panel.append(
      node(
        "p",
        "muted",
        posts
          ? `${plural(facts.length, "detail")} and ${plural(posts, "post")} read on this page.`
          : `${plural(facts.length, "detail")} on this page.`,
      ),
    );
    if (facts.length) {
      panel.append(node("p", "graph-detail-label", "Details on this page"));
      const list = node("ul", "graph-detail-list map-jumps");
      for (const f of facts.slice(0, 8)) {
        const li = node("li");
        const jump = node("button", "text-button", f.label);
        jump.type = "button";
        jump.addEventListener("click", () => selectMapNode(f.id));
        li.append(jump);
        list.append(li);
      }
      if (facts.length > 8)
        list.append(
          node("li", "muted", `+${facts.length - 8} more, grouped in the map`),
        );
      panel.append(list);
    }
    return;
  }
  if (n.kind === "subject") {
    panel.append(
      node(
        "p",
        "muted",
        `${plural(graphCounts(graph).accounts, "page")} in this view.`,
      ),
    );
    return;
  }
  if (n.kind === "person") {
    panel.append(
      node("p", "graph-badge ok", "Read from the subject's own captions"),
    );
    if (n.aliases?.length)
      panel.append(
        node("p", "source-meta", "Also written: " + n.aliases.join(", ")),
      );
    if (n.first_date)
      panel.append(
        node(
          "p",
          "source-meta",
          n.last_date && n.last_date !== n.first_date
            ? `Named from ${n.first_date} to ${n.last_date}.`
            : `Named on ${n.first_date}.`,
        ),
      );
  } else {
    panel.append(
      node(
        "p",
        "graph-badge" + (n.status === "DERIVED" ? " derived" : " ok"),
        statusText(n),
      ),
    );
    if (n.status === "DERIVED") {
      if (n.quote) panel.append(node("blockquote", "", n.quote));
      if (n.rule)
        panel.append(
          node("p", "source-meta", "Read by: " + (GRAPH_RULES[n.rule] || n.rule)),
        );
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
    if (n.status === "UNVERIFIED" && mapOrigins(graph)(n) === "post")
      panel.append(
        node(
          "p",
          "source-meta",
          "Read from the caption of a post, not stated as a profile field.",
        ),
      );
  }
  const pts = points ? mapPoints(n, points) : 0;
  if (pts >= 0.005)
    panel.append(
      node(
        "p",
        "source-meta",
        `Adds +${pts.toFixed(2)} points to the exposure score.`,
      ),
    );
  const owners = n.accounts || [];
  if (owners.length) {
    panel.append(
      node(
        "p",
        "graph-detail-label",
        owners.length > 1 ? `Shared by ${owners.length} pages` : "Found on",
      ),
    );
    const list = node("ul", "graph-detail-list map-jumps");
    for (const id of owners.slice(0, 6)) {
      const owner = byId.get(id);
      const li = node("li");
      const jump = node(
        "button",
        "text-button",
        owner ? mapSiteLabel(owner) : id,
      );
      jump.type = "button";
      jump.title = owner?.label || id;
      jump.addEventListener("click", () => selectMapNode(id));
      li.append(jump);
      list.append(li);
    }
    if (owners.length > 6)
      list.append(node("li", "muted", `+${owners.length - 6} more`));
    panel.append(list);
  }
  const sources = n.sources || [];
  if (sources.length) {
    panel.append(node("p", "graph-detail-label", "Sources"));
    const list = node("ul", "graph-detail-list");
    for (const s of sources.slice(0, 6)) {
      const li = node("li");
      const local = /^https?:\/\/(127\.0\.0\.1|localhost)(:|\/)/.test(s);
      li.append(
        safeLink(s, local ? "Search result (local SearXNG)" : host(s) || s),
      );
      list.append(li);
    }
    if (sources.length > 6)
      list.append(node("li", "muted", `+${sources.length - 6} more`));
    panel.append(list);
  }
}
function graphCounts(graph) {
  const nodes = graph?.nodes || [];
  return {
    accounts: nodes.filter((n) => n.kind === "account").length,
    facts: nodes.filter((n) => n.kind === "fact"),
    people: nodes.filter((n) => n.kind === "person").length,
  };
}
function plural(n, word) {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}
function renderGraphSummary(graph, facts, posts = []) {
  const summary = clear($("graphSummary"));
  const { accounts } = graphCounts(graph);
  const confirmedOnly = state.comparePlan || !$("includeUnconfirmed").checked;
  const origin = mapOrigins(graph);
  const factCount = facts.filter((n) => n.kind === "fact").length;
  const people = facts.filter((n) => n.kind === "person").length;
  const fromPost = facts.filter(
    (n) => n.kind === "fact" && origin(n) === "post",
  ).length;
  const derived = facts.filter(
    (n) =>
      n.kind === "fact" && n.status === "DERIVED" && origin(n) !== "post",
  ).length;
  const shared = facts.filter((n) => (n.accounts || []).length > 1).length;
  summary.append(
    node(
      "strong",
      "",
      [
        plural(accounts, confirmedOnly ? "confirmed page" : "page"),
        plural(factCount, "detail"),
        people ? plural(people, "person") : "",
        posts.length ? `${plural(posts.length, "post")} read` : "",
      ]
        .filter(Boolean)
        .join(" · "),
    ),
  );
  const notes = [];
  if (fromPost) notes.push(`${fromPost} read from your posts`);
  if (derived) notes.push(`${derived} read from titles and snippets`);
  if (shared) notes.push(`${shared} shared by several pages`);
  summary.append(
    node(
      "span",
      "",
      (notes.length ? ` (${notes.join(", ")})` : "") +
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
        ` ${plural(fresh, "detail")} added by the last review ${fresh === 1 ? "is" : "are"} highlighted.`,
      ),
    );
}
// The confirm screen has one view: the list. The exposure map lives in the
// results, next to the score it explains.
function showTab() {
  $("resultsSearch").hidden = false;
  $("candidateView").hidden = false;
  $("reviewGuide").hidden = !state.view?.cards.length;
  $("reviewFooter").hidden = false;
  persistWorkspace();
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
  showTab();
}
let jobClock;
function elapsedTime(ms) {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  return [Math.floor(seconds / 60), seconds % 60].map(n => String(n).padStart(2, "0")).join(":");
}
function updateJobProgress(now = Date.now()) {
  const job = state.job;
  if (!job) return;
  const age = now - job.lastReply;
  const stage = job.stage?.trim();
  const label = stage ? stage[0].toUpperCase() + stage.slice(1) : job.label;
  const status = job.loading ? "Loading results…"
    : job.retrying ? "Connection lost. Retrying…"
    : age >= 5000 ? "Waiting for the server…"
    : $("cancelJob").disabled ? "Stopping active requests…" : label;
  if ($("jobStatus").textContent !== status) $("jobStatus").textContent = status;
  const reply = job.loading ? "Search finished"
    : job.retrying || age >= 5000 ? "Last response " + elapsedTime(age) + " ago"
    : "Server responding";
  $("jobElapsed").textContent = elapsedTime(now - job.started) + " elapsed · " + reply;
}
function watchJob(job, label = "Searching public sources") {
  if (state.job?.id === job.id) return;
  clearInterval(jobClock);
  const now = Date.now();
  state.job = { ...job, label, started: Date.parse(job.started_at) || now, lastReply: now };
  document.body.classList.add("searching");
  $("query").readOnly = true;
  $("clearQuery").disabled = true;
  $("query").value = state.story.values[0];
  $("storyActions").hidden = true;
  $("storyNote").hidden = true;
  $("jobPanel").hidden = false;
  $("searchSubmit").disabled = true;
  $("cancelJob").disabled = false;
  updateJobProgress();
  jobClock = setInterval(updateJobProgress, 1000);
  $("jobPanel").scrollIntoView?.({block: "nearest"});
  pollJob(job.id);
  if (state.view) { renderCandidates(); renderDetail(); }
  updateDraftBar();
  persistWorkspace();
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
function releaseJob() {
  clearInterval(jobClock);
  document.body.classList.remove("searching");
  state.job = null;
  $("query").readOnly = false;
  $("storyActions").hidden = false;
  $("storyNote").hidden = false;
  $("jobPanel").hidden = true;
  showStoryStep(false);
  if (state.view) {
    $("ambientScene").setAttribute("data-step", "3");
    emitScene("pmiyc:journey", { step: 3 });
    renderCandidates();
    renderDetail();
  }
  updateDraftBar();
}
async function pollJob(id) {
  if (state.job?.id !== id) return;
  let job;
  try {
    job = await api(`/api/jobs/${encodeURIComponent(id)}`, { signal: globalThis.AbortSignal?.timeout?.(8000) });
  } catch (e) {
    if (state.job?.id !== id) return;
    if (e.status === 404) {
      releaseJob();
      toast(
        "This search is no longer available. You can start a new round.",
        true,
      );
      return;
    }
    state.job.retrying = true;
    updateJobProgress();
    setTimeout(() => pollJob(id), 3000);
    return;
  }
  if (state.job?.id !== id) return;
  if (job.status === "running") {
    Object.assign(state.job, { stage: job.stage, lastReply: Date.now(), retrying: false });
    updateJobProgress();
    setTimeout(() => pollJob(id), 1000);
    return;
  }
  try {
    if (job.case_id) {
      state.job.loading = true;
      $("cancelJob").disabled = true;
      updateJobProgress();
      if (!(await openCase(job.case_id))) return;
      if (job.merge?.new_candidates) {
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
  } finally {
    if (state.job?.id === id) releaseJob();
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
    state.story = { step: 0, values: [query.trim(), "", ""] };
    showStoryStep();
    persistWorkspace();
    return;
  }
  const input = $("query");
  if (!input.reportValidity()) return;
  state.story.values[state.story.step] = input.value.trim();
  // Keep the optional hints panel in step with the story steps so either
  // entry point shows the same company and location. Only a typed step value
  // overwrites the panel, so skipping a step does not erase a clue entered in
  // the panel.
  if (state.story.step === 1 && state.story.values[1])
    $("company").value = state.story.values[1];
  if (state.story.step === 2 && state.story.values[2])
    $("location").value = state.story.values[2];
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
    $("reviewSite").textContent = state.pending.site || "";
    $("reviewSiteRow").hidden = !state.pending.site;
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
  const label = button.textContent;
  button.textContent = "Starting search…";
  try {
    await startSearch();
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.textContent = label;
    button.disabled = false;
  }
});
$("deeperForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = event.submitter || event.target.querySelector("[type=submit]");
  button.disabled = true;
  const label = button.textContent;
  button.textContent = "Starting Deep Search…";
  try {
    await startDeeperSearch();
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.textContent = label;
    button.disabled = false;
  }
});
$("cancelJob").addEventListener("click", async () => {
  if (!state.job) return;
  const id = state.job.id;
  $("cancelJob").disabled = true;
  updateJobProgress();
  try {
    await api(`/api/jobs/${id}/cancel`, {
      signal: globalThis.AbortSignal?.timeout?.(8000),
      method: "POST",
      body: "{}",
    });
  } catch (e) {
    if (state.job?.id !== id || state.job.loading) return;
    $("cancelJob").disabled = false;
    updateJobProgress();
    toast(e.message, true);
  }
});
$("demoButton").addEventListener("click", async () => {
  try {
    await openCase("demo");
    showTab();
  } catch (e) {
    toast(e.message, true);
  }
});
async function restartSearch(event) {
  if (event.currentTarget === $("restartSearch") && (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey)) return;
  event.preventDefault();
  if ((changed() || state.claimDraft.size || state.factDraft.size) &&
      !window.confirm("Discard unsaved review changes and start a new search?")) return;
  if (state.job) {
    try {
      await api(`/api/jobs/${encodeURIComponent(state.job.id)}/cancel`, {method:"POST", body:"{}"});
    } catch (e) {
      if (e.status !== 404) return toast(e.message, true);
    }
  }
  sessionStorage.setItem("pmiyc.restartName", state.story.values[0] || "");
  window.location.assign($("restartSearch").href);
}
for (const id of ["restartSearch", "homeButton", "searchNav"]) {
  $(id).addEventListener("click", restartSearch);
}
$("historyButton").addEventListener("click", () =>
  showHistory().catch((e) => toast(e.message, true)),
);
$("candidateFilter").addEventListener("change", renderCandidates);
$("resultQuery").addEventListener("input", renderCandidates);
$("clearResultQuery").addEventListener("click", () => {
  $("resultQuery").value = "";
  renderCandidates();
  $("resultQuery").focus();
});
for (const button of document.querySelectorAll("[data-detail]"))
  button.addEventListener("click", () => {
    state.detail = button.dataset.detail;
    for (const other of document.querySelectorAll("[data-detail]")) {
      other.classList.toggle("active", other === button);
      other.setAttribute("aria-selected", String(other === button));
    }
    renderDetail();
  });
$("includeUnconfirmed").addEventListener("change", renderGraph);
$("includeDerived").addEventListener("change", renderGraph);
$("saveReview").addEventListener("click", () => saveCollection().catch((e) => toast(e.message, true)));
// Continuing saves any unsaved choices first, then opens the results.
// While a search runs, the results of the saved pages stay open to read.
$("reviewContinue").addEventListener("click", async () => {
  if (!state.view) return;
  if (state.job) {
    if (!savedCandidates().length) return toast("Your results open once this search finishes.");
    return showInlineReport(true).catch((e) => toast(e.message, true));
  }
  if (!state.view.cards.some((c) => candidateDecision(c) === "CONFIRM"))
    return toast("Mark at least one page as yours first.");
  $("reviewContinue").disabled = true;
  try {
    await saveCollection();
    await showInlineReport(true);
  } catch (e) {
    toast(e.message, true);
  } finally {
    $("reviewContinue").disabled = false;
  }
});
// Deep Search saves the pages chosen so far, then asks what to search for.
// The results keep the same button beside the case title.
async function deepSearchFromHere(button) {
  if (!state.view || state.job) return;
  if (!state.view.cards.some((c) => candidateDecision(c) === "CONFIRM"))
    return toast("Mark at least one page as yours first.");
  button.disabled = true;
  try {
    const inResults = !$("inlineReport").hidden;
    const menu = state.outputMenu;
    if (state.factDraft.size) await saveFactAnswers();
    if (needsSave()) await saveCollection();
    if (inResults && $("inlineReport").hidden) {
      await showInlineReport(true);
      showOutputMenu(menu);
    }
    openCollectionSearch();
  } catch (e) {
    toast(e.message, true);
  } finally {
    updateDraftBar();
  }
}
// An account the search missed joins the case as one of the subject's pages,
// so the score counts it and Deep Search reads it. Unsaved choices on other
// rows are kept.
function accountGuess(value) {
  const raw = value.trim();
  if (!raw) return "web";
  try {
    return platform(raw.includes("://") ? raw : "https://" + raw);
  } catch {
    return "web";
  }
}
function updateAccountIcon() {
  const box = clear($("addAccountIcon"));
  const p = accountGuess($("addAccountUrl").value);
  box.className = `avatar ${p}`;
  box.append(platformIcon(p));
}
$("addAccountUrl").addEventListener("input", updateAccountIcon);
$("addAccountForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const value = $("addAccountUrl").value.trim();
  if (!state.view || !value) return;
  if (state.job) return toast("Add it when this search finishes.");
  const button = $("addAccountButton");
  button.disabled = true;
  try {
    const view = await api(`/api/cases/${encodeURIComponent(state.view.id)}/accounts`, {
      method: "POST",
      body: JSON.stringify({ url: value }),
    });
    const drafts = new Map(state.draft);
    state.draft = new Map(state.original);
    await openCase(view.id);
    for (const [id, decision] of drafts)
      if (id !== view.added && state.view.cards.some((c) => c.candidate_id === id)) state.draft.set(id, decision);
    state.selected = view.added || state.selected;
    $("addAccountUrl").value = "";
    updateAccountIcon();
    renderCandidates();
    renderDetail();
    updateDraftBar();
    toast("Added to your pages. Deep Search will read it too.");
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
$("deepSearch").addEventListener("click", () => deepSearchFromHere($("deepSearch")));
$("reviewDeep").addEventListener("click", () => deepSearchFromHere($("reviewDeep")));
$("generateScenarios").addEventListener("click", async () => {
  const button = $("generateScenarios");
  button.disabled = true;
  try {
    const id = state.view.id;
    const result = await api(`/api/cases/${encodeURIComponent(id)}/scenarios`, { method: "POST", body: "{}" });
    if (state.view?.id !== id) return;
    state.output = result;
    renderOutput(result);
    persistWorkspace();
  } catch (e) {
    toast(e.message, true);
  } finally {
    button.disabled = false;
  }
});
// The local model writes every example in one request; the cards fill in
// when it is done, and the other menus stay usable meanwhile.
$("writeExamples").addEventListener("click", async () => {
  const button = $("writeExamples");
  const id = state.view.id;
  button.disabled = true;
  button.textContent = "Writing examples… this can take several minutes";
  setScenarioNote("The local model is writing an example for each scam that fits. You can open other menus while it works.");
  try {
    const written = await api(`/api/cases/${encodeURIComponent(id)}/narratives`, { method: "POST", body: "{}" });
    if (state.view?.id !== id) return;
    for (const m of state.view.briefing?.messages || []) {
      const n = written.narratives?.[m.id];
      if (n && m.possible) m.narrative = n;
    }
    renderBriefing();
    renderScenarioPanel(written.written
      ? `Examples written by a local model (${written.model}) from the details in this report. They are illustrations, not real messages, and may contain mistakes.`
      : "The local model wrote no example that passed its checks. The scenarios above still stand.");
  } catch (e) {
    setScenarioNote("Examples could not be written: " + e.message);
  } finally {
    button.disabled = false;
    button.textContent = "Write example messages (local model)";
  }
});
function setScenarioNote(text) {
  const box = clear($("generatedScenarios"));
  box.hidden = false;
  box.append(node("p", "muted", text));
}
$("saveFacts").addEventListener("click", () => $("factDialog").showModal());
async function saveFactAnswers(reason = "Checked by the person assessed.") {
  if (!state.view || !state.factDraft.size) return;
  const view = await api(`/api/cases/${state.view.id}/facts`, {
    method: "POST",
    body: JSON.stringify({ decisions: [...state.factDraft.values()], reason }),
  });
  state.factDraft.clear();
  await openCase(view.id);
}
$("factForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = event.submitter;
  button.disabled = true;
  try {
    const count = state.factDraft.size;
    await saveFactAnswers($("factReason").value.trim());
    $("factDialog").close();
    await showInlineReport(true);
    showOutputMenu("details");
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
  const persisted = persistWorkspace();
  if (changed() && !persisted) {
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
    if (new URL(window.location.href).searchParams.has("new")) {
      state.story = { step: 0, values: [sessionStorage.getItem("pmiyc.restartName") || "", "", ""] };
      sessionStorage.removeItem("pmiyc.restartName");
      showStoryStep();
      if (persistWorkspace()) window.history.replaceState(null, "", window.location.pathname);
      await refreshHistoryCount();
      return;
    }
    const history = await refreshHistoryCount();
    const restored = await restoreWorkspace();
    if (!restored && !boot.active_job && history.cases?.length) await openCase(history.cases[0].id);
    if (boot.active_job && state.job?.id !== boot.active_job.id) watchJob(boot.active_job);
  } catch (e) {
    $("searchSubmit").disabled = true;
    toast("Local server not ready. " + e.message, true);
  }
}
function savedCandidates() {
  return state.view?.cards.filter((c) => c.decision === "CONFIRM") || [];
}
// What a save records: a page left unchecked is stored as UNSURE, an
// abstention that never counts. It stays listed as not checked, so it can be
// decided in a later round instead of disappearing.
function reviewDecisions() {
  return state.view.cards.map((c) => {
    const decision = state.draft.get(c.candidate_id) || c.decision;
    return { candidate_id: c.candidate_id, decision: decision === "PENDING" ? "UNSURE" : decision };
  });
}
function needsSave() {
  return !!state.view && (changed() > 0 || state.view.cards.some((c) => (state.draft.get(c.candidate_id) || c.decision) === "PENDING"));
}
async function saveCollection() {
  if (!state.view || !needsSave()) return;
  $("saveReview").disabled = true;
  try {
    const view = await api(`/api/cases/${encodeURIComponent(state.view.id)}/review`, {
      method: "POST",
      body: JSON.stringify({decisions: reviewDecisions(), reason:"Pages chosen by the person assessed; pages left unchecked are recorded as unsure."}),
    });
    state.original = new Map(state.draft);
    await openCase(view.id);
    showTab();
    toast(`${savedCandidates().length} candidates saved.`);
  } finally { updateDraftBar(); }
}
function openCollectionSearch() {
  const saved = savedCandidates();
  if (!saved.length || changed() || state.job) return;
  const ordered = [...saved].sort((a,b) => (state.view.deeper_clues?.[b.candidate_id]?.name || "").split(/\s+/).length - (state.view.deeper_clues?.[a.candidate_id]?.name || "").split(/\s+/).length);
  openDeeperSearch(ordered[0]);
  state.pending.deepen.candidateIds = saved.map((c) => c.candidate_id);
  $("deeperSeed").textContent = saved.map((c) => c.name || state.view.deeper_clues?.[c.candidate_id]?.name || host(c.url)).join(" · ");
  $("deeperUsername").value = saved.map((c) => state.view.deeper_clues?.[c.candidate_id]).filter((c) => c?.username).map((c) => `${c.platform}:@${c.username}`).join(", ") || "No profile handle found";
  $("deeperSite").value = "";
  $("deeperReasonRow").hidden = false;
  $("deeperReason").required = false;
}
function persistWorkspace() {
  if (state.restoring) return true;
  try {
    localStorage.setItem("pmiyc.workspace.v1", JSON.stringify({
      caseId:state.view?.id || null, selected:state.selected, draft:[...state.draft], claims:[...state.claimDraft], facts:[...state.factDraft.values()],
      query:$("resultQuery").value, filter:$("candidateFilter").value,
      graphHidden:[...state.graphHidden], graphSelected:state.graphSelected,
      unconfirmed:$("includeUnconfirmed").checked, derived:$("includeDerived").checked, discover:$("discoverAccounts").checked,
      output:state.view ? !$("inlineReport").hidden : false, jobId:state.job?.id || null, story:state.story,
    }));
    return true;
  } catch { return false; }
}
async function restoreWorkspace() {
  let saved;
  try { saved = JSON.parse(localStorage.getItem("pmiyc.workspace.v1") || "null"); } catch { return; }
  if (!saved) return false;
  state.restoring = true;
  try {
    const restoreCase = async (id) => {
      try { return await openCase(id); }
      catch (e) { if (e.status !== 404) throw e; return false; }
    };
    if (saved.caseId && await restoreCase(saved.caseId)) {
      const ids = new Set(state.view.cards.map((c) => c.candidate_id));
      for (const [id, decision] of saved.draft || []) if (ids.has(id) && Object.hasOwn(decisions, decision)) state.draft.set(id, decision);
      const relations = new Set((state.view.snapshot.relations || []).map((r) => r.id));
      for (const [id, decision] of saved.claims || []) if (relations.has(id) && ["ACCEPT","REJECT","PENDING"].includes(decision)) state.claimDraft.set(id,decision);
      const factKeys = new Set((state.view.facts || []).map(factKey));
      for (const answer of saved.facts || []) if (factKeys.has(factKey(answer)) && ["MINE","NOT_MINE","PENDING"].includes(answer.decision)) state.factDraft.set(factKey(answer),answer);
      if (ids.has(saved.selected)) state.selected = saved.selected;
      $("resultQuery").value = saved.query || "";
      $("candidateFilter").value = saved.filter || "all";
      state.graphHidden = new Set(saved.graphHidden || []);
      state.graphSelected = saved.graphSelected || null;
      $("includeUnconfirmed").checked = saved.unconfirmed ?? true;
      $("includeDerived").checked = saved.derived ?? true;
      $("discoverAccounts").checked = saved.discover ?? true;
      renderCandidates(); renderDetail(); updateDraftBar(); showTab();
      if (saved.output && !changed()) await showInlineReport(true);
    } else if (!saved.caseId && saved.story?.values?.length === 3) {
      state.story = saved.story;
      showStoryStep();
    }
    if (saved.jobId) {
      let job;
      try {
        job = await api(`/api/jobs/${encodeURIComponent(saved.jobId)}`);
      } catch (e) {
        if (e.status !== 404) throw e;
      }
      if (job?.status === "running") watchJob(job);
      else if (job?.case_id && job.case_id !== state.view?.id) await restoreCase(job.case_id);
    }
  } finally { state.restoring = false; }
  persistWorkspace();
  return true;
}
// Evidence in Output: every saved profile and every detail read from it.
// Long kinds (hashtags, mentions, posts) are grouped and folded, never cut:
// "Show all" draws the rest, and the evidence filter searches every item.
const EVIDENCE_PREVIEW = 12;
const CHIP_PREVIEW = 48;
const CHIP_TYPES = new Set(["hashtag", "mention"]);
const BULK_TYPES = new Set(["hashtag", "mention", "post"]);
function categoryName(c) {
  const known = GRAPH_CATEGORIES.find(([key]) => key === c);
  if (known) return known[1];
  return c ? c[0].toUpperCase() + c.slice(1).replaceAll("_", " ") : "Other";
}
const typeName = (t) => GRAPH_TYPES[t] || (t ? t.replaceAll("_", " ") : "Detail");
// A readable name for a source link: the local search engine's address is
// 127.0.0.1, which says nothing to the reader.
function sourceLabel(value) {
  let u;
  try {
    u = new URL(value);
  } catch {
    return host(value);
  }
  const h = u.hostname.replace(/^www\./, "");
  const local = ["127.0.0.1", "localhost", "[::1]"].includes(u.hostname);
  if (local && u.pathname.startsWith("/search")) return "Local search (SearXNG)";
  if (h === "duckduckgo.com" || h.endsWith(".duckduckgo.com")) return "DuckDuckGo search";
  if ((h === "bing.com" || h.endsWith(".bing.com")) && u.pathname.startsWith("/search"))
    return "Bing search";
  if (h === "instagram.com" && /^\/(p|reel)\//.test(u.pathname)) return "Instagram post";
  return h;
}
// Source links, numbered when several share a name ("Instagram post 1, 2").
function sourceLinks(urls) {
  const refs = node("div", "ev-sources");
  const labels = (urls || []).map(sourceLabel);
  const seen = new Map();
  (urls || []).forEach((url, i) => {
    const repeated = labels.filter((l) => l === labels[i]).length > 1;
    const n = (seen.get(labels[i]) || 0) + 1;
    seen.set(labels[i], n);
    refs.append(safeLink(url, repeated ? `${labels[i]} ${n}` : labels[i]));
  });
  return refs;
}
function groupInferred(items) {
  const groups = new Map();
  for (const f of items) {
    const category = f.category || "other";
    const type = f.type || "other";
    const key = `${category}|${type}`;
    if (!groups.has(key)) groups.set(key, { category, type, items: [] });
    groups.get(key).items.push(f);
  }
  const rank = (c) => {
    const i = GRAPH_CATEGORIES.findIndex(([key]) => key === c);
    return i < 0 ? GRAPH_CATEGORIES.length : i;
  };
  // Specific details (a school, a place) lead; bulk kinds follow.
  return [...groups.values()].sort(
    (a, b) =>
      BULK_TYPES.has(a.type) - BULK_TYPES.has(b.type) ||
      rank(a.category) - rank(b.category) ||
      b.items.length - a.items.length ||
      a.type.localeCompare(b.type),
  );
}
function evidenceMatches(f, query) {
  if (!query) return true;
  return [f.label, f.quote, f.category, categoryName(f.category), f.type, typeName(f.type), ...(f.sources || [])]
    .filter(Boolean)
    .join(" ")
    .toLowerCase()
    .includes(query);
}
function evidenceRow(f, showType = true) {
  const row = node("li", "ev-row");
  const head = node("div", "ev-row-head");
  head.append(node("i", `cat-dot cat-${f.category || "other"}`), node("strong", "", f.label));
  if (showType)
    head.append(node("span", "tag", `${categoryName(f.category)} · ${typeName(f.type)}`));
  row.append(head);
  const notes = [];
  if ((f.accounts || []).length > 1) notes.push(`Shared across ${f.accounts.length} saved profiles`);
  if (f.status === "ACCEPTED") notes.push("Claim accepted in review");
  if (notes.length) row.append(node("p", "ev-status", notes.join(" · ")));
  if (f.quote) row.append(node("blockquote", "ev-quote", f.quote));
  if ((f.sources || []).length) row.append(sourceLinks(f.sources));
  return row;
}
// Hashtags and mentions read best as a cloud; selecting one shows its full
// row (quote and every source) under the cloud.
function chipCloud(group, items, limit) {
  const wrap = node("div", "ev-chips-wrap");
  const cloud = node("ul", "ev-chips");
  const detail = node("ul", "ev-list ev-chip-detail");
  detail.hidden = true;
  const prefix = group.type === "hashtag" ? "#" : group.type === "mention" ? "@" : "";
  let chosen = null;
  for (const f of items.slice(0, limit)) {
    const item = node("li");
    const chip = node("button", "ev-chip");
    chip.type = "button";
    chip.setAttribute("aria-expanded", "false");
    const label = String(f.label || "");
    chip.append(node("span", "", label.startsWith(prefix) ? label : prefix + label));
    const count = (f.sources || []).length;
    if (count > 1) {
      chip.append(node("span", "chip-count", `×${count}`));
      chip.title = `Appears in ${count} posts`;
    }
    chip.addEventListener("click", () => {
      const again = chosen === chip;
      if (chosen) {
        chosen.setAttribute("aria-expanded", "false");
        chosen.classList.remove("chosen");
      }
      chosen = again ? null : chip;
      detail.hidden = again;
      if (again) return;
      chip.setAttribute("aria-expanded", "true");
      chip.classList.add("chosen");
      clear(detail).append(evidenceRow(f, false));
    });
    item.append(chip);
    cloud.append(item);
  }
  wrap.append(cloud, detail);
  return wrap;
}
function evidenceGroup(group, items, query) {
  const box = node("details", `ev-group type-${group.type}`);
  box.open = !!query || !BULK_TYPES.has(group.type);
  const summary = node("summary");
  summary.append(
    node("i", `cat-dot cat-${group.category}`),
    node("span", "ev-group-title", typeName(group.type)),
    node("span", "ev-group-cat", categoryName(group.category)),
    node("span", "count-pill", query ? `${items.length} of ${group.items.length}` : String(items.length)),
  );
  const body = node("div", "ev-group-body");
  const chips = CHIP_TYPES.has(group.type);
  const draw = (limit) => {
    clear(body);
    if (chips) body.append(chipCloud(group, items, limit));
    else {
      const list = node("ul", `ev-list${group.type === "post" ? " ev-list-compact" : ""}`);
      for (const f of items.slice(0, limit)) list.append(evidenceRow(f, false));
      body.append(list);
    }
    if (items.length > limit) {
      const more = node("button", "button quiet show-all", `Show all ${items.length}`);
      more.type = "button";
      more.addEventListener("click", () => draw(Infinity));
      body.append(more);
    }
  };
  draw(query ? Infinity : chips ? CHIP_PREVIEW : EVIDENCE_PREVIEW);
  box.append(summary, body);
  return box;
}
function evidenceBlock(title, count, hint) {
  const block = node("section", "ev-block");
  const head = node("h4", "ev-block-title");
  head.append(node("span", "", title));
  if (count !== undefined) head.append(node("span", "count-pill", String(count)));
  block.append(head);
  if (hint) block.append(node("p", "muted ev-hint", hint));
  return block;
}
function renderEvidence(out) {
  if (!out) return;
  const container = clear($("consolidatedOutput"));
  const query = ($("evidenceQuery").value || "").trim().toLowerCase();

  const overview = node("div", "evidence-overview");
  const confidence = node("section", "ev-card confidence-card");
  const score = Math.max(0, Math.min(100, Number(out.confidence.score) || 0));
  const meter = node("div", "meter");
  meter.style?.setProperty("--share", `${score}%`);
  meter.setAttribute("role", "img");
  meter.setAttribute("aria-label", `Identity confidence ${out.confidence.score} out of 100`);
  confidence.append(
    node("h4", "", "Identity confidence"),
    node("strong", "confidence-value", `${out.confidence.level} · ${out.confidence.score}/100`),
    meter,
  );
  if (out.confidence.limitation) confidence.append(node("p", "muted small", out.confidence.limitation));
  const signals = node("ul", "confidence-signals");
  for (const s of out.confidence.basis || []) {
    const item = node("li");
    item.append(
      node("span", `signal-points${s.points < 0 ? " negative" : ""}`, `${s.points > 0 ? "+" : ""}${s.points}`),
      node("span", "", s.name),
    );
    signals.append(item);
  }
  if (signals.children.length) confidence.append(signals);

  const profiles = node("section", "ev-card");
  const profileHead = node("h4");
  profileHead.append(node("span", "", "Confirmed profiles"), node("span", "count-pill", String(out.profiles.length)));
  profiles.append(profileHead);
  const list = node("ul", "profile-list");
  for (const p of out.profiles) {
    const item = node("li");
    const link = safeLink(p.profile_url, p.display_name || p.label || host(p.profile_url));
    if (p.label && p.display_name) link.title = p.label;
    const kind = platforms[platform(p.profile_url)] || "Public website";
    const meta = [kind, p.role, host(p.profile_url)].filter((v, i, all) => v && all.indexOf(v) === i);
    item.append(link, node("small", "muted", meta.join(" · ")));
    list.append(item);
  }
  profiles.append(list);
  overview.append(confidence, profiles);
  container.append(overview);

  const total = out.observed.length + out.inferred.length;
  let matches = 0;
  const observed = out.observed.filter((f) => evidenceMatches(f, query));
  matches += observed.length;
  if (observed.length) {
    const block = evidenceBlock("Observed information", observed.length, "Source statements on confirmed profiles.");
    const rows = node("ul", "ev-list");
    for (const f of observed) rows.append(evidenceRow(f));
    block.append(rows);
    container.append(block);
  }
  const groups = groupInferred(out.inferred);
  const shown = groups
    .map((g) => ({ g, items: g.items.filter((f) => evidenceMatches(f, query)) }))
    .filter((x) => x.items.length);
  const inferredCount = shown.reduce((n, x) => n + x.items.length, 0);
  matches += inferredCount;
  if (shown.length) {
    const block = evidenceBlock(
      "Inferred information",
      inferredCount,
      `Unverified leads derived from source text, in ${groups.length} groups. Open a group to see every item.`,
    );
    for (const { g, items } of shown) block.append(evidenceGroup(g, items, query));
    container.append(block);
  }

  const exposures = out.exposures.filter((e) =>
    !query || [e.kind, e.detail, e.remediation].join(" ").toLowerCase().includes(query),
  );
  const block = evidenceBlock("Privacy & security exposure", exposures.length);
  if (!out.exposures.length)
    block.append(node("p", "muted", "No specific exposure identified in the collected evidence."));
  const cards = node("div", "exposure-cards");
  for (const e of exposures) {
    const card = node("article", "ev-card exposure-card");
    card.append(node("h5", "", e.kind), node("p", "", e.detail));
    if (e.remediation) {
      const fix = node("p", "exposure-fix");
      fix.append(node("strong", "", "Fix: "), node("span", "", e.remediation));
      card.append(fix);
    }
    const urls = [];
    for (const id of e.evidence_ids || []) {
      const evidence = state.view.snapshot.evidence?.find((x) => x.id === id);
      for (const s of evidence?.sources || []) if (!urls.includes(s.url)) urls.push(s.url);
    }
    if (urls.length) card.append(sourceLinks(urls));
    cards.append(card);
  }
  if (cards.children.length) block.append(cards);
  if (!query || exposures.length) container.append(block);

  $("evidenceMatches").textContent = query
    ? `${matches} of ${total} details match`
    : `${total} details`;
}
// Results are split into menus and one shows at a time, so the page never
// carries every section at once. Each menu lists its sections in order; a
// menu whose sections are all empty is left out.
// Overview shows a short profile; Your details holds every detail to check
// before the fix plan acts on them.
const OUTPUT_MENUS = [
  ["overview", "Overview", ["outSummary"]],
  ["details", "Your details", ["factsBlock", "outEvidence"]],
  ["fix", "Fix plan", ["briefStepsBlock"]],
  ["map", "Map", ["outMap"]],
  ["why", "Why", ["briefFindingsBlock", "outScoreParts", "postsBlock", "technicalDetails"]],
  ["scams", "Scam examples", ["outMessages"]],
];
function availableMenus() {
  return OUTPUT_MENUS.filter(([, , ids]) => ids.some((id) => !$(id).hidden));
}
function factsNeedingAnswer() {
  return (state.view?.facts || []).filter((f) => factFilterKey(f) === "needs").length;
}
// Small counts on the menu: what still needs an answer stands out.
function outputBadges() {
  const b = state.view?.briefing || {};
  const badges = {};
  const needs = factsNeedingAnswer();
  if (needs) badges.details = { n: needs, attention: true };
  if (state.output?.scenarios_generated) {
    const fit = (b.messages || []).filter((m) => m.possible).length;
    if (fit) badges.scams = { n: fit };
  }
  const mainSteps = (b.steps || []).filter((s) => !s.additional);
  if (mainSteps.length) badges.fix = { n: mainSteps.length };
  return badges;
}
function renderOutputNav() {
  const nav = $("outputNav");
  const hadFocus = nav.contains?.(document.activeElement);
  clear(nav);
  const list = node("ul", "output-nav-list");
  const menus = availableMenus();
  if (!menus.some(([key]) => key === state.outputMenu)) state.outputMenu = menus[0]?.[0] || "overview";
  const badges = outputBadges();
  const picker = node("select", "output-menu-picker");
  picker.setAttribute("aria-label", "Report section");
  picker.addEventListener("change", () => showOutputMenu(picker.value));
  for (const [key, label] of menus) {
    const button = node("button", "output-tab", label);
    button.type = "button";
    button.dataset.menu = key;
    if (key === state.outputMenu) button.setAttribute("aria-current", "page");
    const badge = badges[key];
    if (badge) button.append(node("span", `count-pill${badge.attention ? " attention" : ""}`, String(badge.n)));
    button.addEventListener("click", () => showOutputMenu(key));
    const item = node("li");
    item.append(button);
    list.append(item);
    const option = node("option", "", badge ? `${label} (${badge.n})` : label);
    option.value = key;
    picker.append(option);
  }
  picker.value = state.outputMenu;
  nav.append(list, picker);
  if (hadFocus) {
    const active = picker.offsetWidth ? picker : nav.querySelector('[aria-current="page"]');
    active?.focus({ preventScroll: true });
  }
  applyOutputMenu();
}
// Shows the chosen menu's sections, hides the rest, and offers the next
// menu at the bottom so the results can still be read in order.
function applyOutputMenu() {
  const menus = availableMenus();
  for (const [key, , ids] of OUTPUT_MENUS)
    for (const id of ids) $(id).classList.toggle("menu-off", key !== state.outputMenu);
  const at = menus.findIndex(([key]) => key === state.outputMenu);
  const next = menus[at + 1];
  const button = $("outputNext");
  button.hidden = !next;
  button.textContent = next ? `Next: ${next[1]} →` : "";
  button.dataset.menu = next ? next[0] : "";
}
function showOutputMenu(key, sectionId) {
  state.outputMenu = key;
  renderOutputNav();
  // The map is laid out while visible, so it fits the column it opens in.
  if (key === "map" && state.view?.graph) renderGraph();
  const active = $("outputNav").querySelector?.('[aria-current="page"]');
  if (active) {
    const bar = $("outputNav");
    if (active.offsetLeft < bar.scrollLeft || active.offsetLeft + active.offsetWidth > bar.scrollLeft + bar.clientWidth)
      bar.scrollLeft = active.offsetLeft - 10;
  }
  const target = sectionId ? $(sectionId) : $("inlineReport");
  if (sectionId || (target.getBoundingClientRect?.().top ?? 0) < 0) {
    target.scrollIntoView?.({ behavior: "smooth", block: "start" });
  }
}
$("outputNext").addEventListener("click", () => {
  if ($("outputNext").dataset.menu) showOutputMenu($("outputNext").dataset.menu);
});
$("goFixPlan").addEventListener("click", () => showOutputMenu("fix"));
$("whyScore").addEventListener("click", () => showOutputMenu("why"));
$("viewConnections").addEventListener("click", () => showOutputMenu("map"));

function renderScoreStrip() {
  const strip = clear($("outScoreStrip"));
  const { report, cards, facts } = state.view;
  const b = state.view.briefing || {};
  const confirmed = (cards || []).filter((c) => c.decision === "CONFIRM").length;
  const plan = report?.remediation;
  const option = plan?.options?.[0];
  const scored = b.scored && !changed();
  if (scored) {
    const value = node("div", "score-value");
    const scale = b.vector ? 10 : 100;
    const [number, denominator] = (b.score_text || `${b.score} out of ${scale}`).split(" out of ");
    value.append(node("strong", "", number), node("span", "", "/ " + denominator),
      node("b", "level-" + b.level_key, b.level));
    const meter = node("progress");
    meter.max = scale;
    meter.value = b.score;
    meter.setAttribute("aria-label", "Personal exposure score");
    strip.append(value, meter);
    if (plan) strip.append(node("p", "muted", plural(plan.open_scenarios?.length || 0, "open scenario")));
  } else {
    strip.append(node("p", "", $("pesNote").textContent || "Not scored yet"));
  }
  $("whyScore").hidden = !scored || !availableMenus().some(([key]) => key === "why");
  $("outputCounts").textContent = plural(confirmed, "confirmed page") + " · " + plural((facts || []).length, "detail");
  $("planSummary").hidden = !scored || !option?.actions?.length;
  if (!$("planSummary").hidden) {
    const labels = option.categories.map((c) => ({
      role: "job role", public_event: "event details", workplace: "workplace",
      email: "email address", hobby: "interests", education: "education details",
    }[c] || typeName(c).toLowerCase()));
    $("planTitle").textContent = "Hide your " + new Intl.ListFormat("en").format(labels) + ".";
    $("planImpact").textContent = `${plural(option.actions.length, "edit")} across ${plural(new Set(option.actions.map(a => a.candidate_id)).size, "page")} · Projected PES ${plan.pes_before} → ${option.pes_after} · Cost ${option.cost}`;
  }
}
// The overview's profile: who the pages say you are, in a few short rows.
// Only details you haven't rejected are used; contacts found away from your
// own profile wait for your answer, so they are left out here.
const GLANCE_ROWS = [
  ["Work", ["employment", "workplace", "occupation", "role", "public_office", "organization_label"]],
  ["Study", ["education"]],
  ["Lives in", ["location", "location_label"]],
  ["Places in posts", ["place_visited"]],
  ["Born", ["birth_info"]],
  ["Hobbies", ["hobby", "community"]],
  ["Groups", ["membership"]],
  ["Events", ["public_event", "event_label"]],
  ["People", ["personal_relationship", "professional_relationship"]],
  ["Contact", ["email", "phone", "messaging_account"]],
];
const GLANCE_LIMIT = 4;
const CAMPUS = /\b(universit\w*|institut\w*|college|politeknik|polytechnic|sekolah|school|fakultas|faculty|kampus|campus)\b/i;
function glanceValues(categories) {
  const seen = new Set();
  const out = [];
  // People are often written as @handles, which is exactly how they are named
  // on the page; other rows skip handles unless the value is a contact.
  const people = categories.includes("personal_relationship") || categories.includes("professional_relationship");
  for (const f of state.view?.facts || []) {
    if (!categories.includes(f.category) || ["not_mine", "needs_confirmation"].includes(f.status)) continue;
    const value = String(f.value || "").trim();
    const key = value.toLowerCase();
    if (!value || seen.has(key) || (!people && value.startsWith("@") && categories[0] !== "email")) continue;
    if (categories.includes("location") && CAMPUS.test(value)) continue;
    seen.add(key);
    out.push(value);
  }
  return out;
}
function glanceName() {
  const confirmed = (state.view?.cards || []).filter((c) => c.decision === "CONFIRM");
  const names = confirmed
    .map((c) => (c.name || "").trim())
    .filter((n) => n && !n.startsWith("@") && n.split(/\s+/).length >= 2 && n.split(/\s+/).length <= 5 && !/[|:!?]/.test(n));
  names.sort((a, b) => b.length - a.length);
  return names[0] || confirmed.find((c) => c.name && !c.name.startsWith("@"))?.name || state.view?.title || "";
}
function glanceLine(p) {
  const role = (p?.occupations || []).map((o) => o.role).find(Boolean);
  const work = (p?.employment || []).map((e) => e.organization).find(Boolean) || glanceValues(GLANCE_ROWS[0][1])[0];
  const study = (p?.education || []).map((e) => e.organization).find(Boolean) || glanceValues(["education"])[0];
  const place = glanceValues(["location", "location_label"])[0];
  const parts = [];
  // A student's role belongs with the school, not with a club on the same page.
  const student = /\b(student|mahasiswa|mahasiswi|undergraduate|pelajar|siswa|alumni|graduate)\b/i.test(role || "");
  if (role && student && study) parts.push(`${role} at ${study}`);
  else if (role && (work || study)) parts.push(`${role} at ${work || study}`);
  else if (role) parts.push(role);
  else if (work) parts.push(`Works at ${work}`);
  else if (study) parts.push(`Studies at ${study}`);
  if (role && work && study && !parts[0].includes(study)) parts.push(`studied at ${study}`);
  else if (role && student && work && !parts[0].includes(work)) parts.push(`active in ${work}`);
  if (place) parts.push(`based in ${place}`);
  if (!parts.length) return "";
  const text = parts.join(", ");
  return text[0].toUpperCase() + text.slice(1) + ".";
}
function renderOverviewCards() {
  const box = clear($("outOverviewCards"));
  const p = state.view?.profile || {};
  const card = node("li", "glance-card");
  const head = node("div", "glance-head");
  head.append(node("h3", "glance-title", "You, from your public pages"), node("h4", "glance-name", glanceName()));
  const line = glanceLine(p);
  if (line) head.append(node("p", "glance-line", line));
  card.append(head);
  const rows = node("dl", "glance-rows");
  for (const [label, categories] of GLANCE_ROWS) {
    let values = glanceValues(categories);
    if (label === "Work") values = [...new Set([...(p.occupations || []).map((o) => o.role).filter(Boolean), ...(p.employment || []).map((e) => e.organization).filter(Boolean), ...values])];
    if (label === "Study") values = [...new Set([...(p.education || []).map((e) => e.organization).filter(Boolean), ...values])];
    // One school written two ways ("BINUS University", "Binus University")
    // is listed once.
    values = values.filter((v, i) => values.findIndex((w) => w.toLowerCase() === v.toLowerCase()) === i);
    if (!values.length) continue;
    const row = node("div", "glance-row");
    const shown = values.slice(0, GLANCE_LIMIT).join(", ");
    const more = values.length > GLANCE_LIMIT ? ` and ${values.length - GLANCE_LIMIT} more` : "";
    row.append(node("dt", "", label), node("dd", "", shown + more));
    rows.append(row);
  }
  const accounts = (state.view?.cards || []).filter((c) => c.decision === "CONFIRM");
  if (accounts.length) {
    const row = node("div", "glance-row");
    const list = node("dd", "glance-accounts");
    // Profiles first; posts and pages that only mention you are counted.
    const profiles = accounts.filter((c) => !/\/(p|reel|reels|posts|status|groups|watch|stories|shorts|videos?)(\/|\?|$)/.test(c.url) && platform(c.url) !== "web");
    const seenHost = new Set();
    for (const c of profiles) {
      const key = c.url.toLowerCase().replace(/\/+$/, "");
      if (seenHost.has(key)) continue;
      seenHost.add(key);
      const link = safeLink(c.url);
      link.textContent = "";
      link.className = "glance-account";
      const p2 = platform(c.url);
      // A handle such as @haikal-satrio-49366b26b reads worse than the name.
      let handle = deeperHandle(c);
      if (!handle || /\d{4,}/.test(handle)) handle = (c.name && !/[|:]/.test(c.name) ? c.name : "") || handle || host(c.url);
      link.append(platformBadge(p2, "glance-icon"), node("span", "", handle));
      link.title = `${platforms[p2] || host(c.url)} · ${c.url}`;
      list.append(link);
    }
    const others = accounts.length - seenHost.size;
    if (others > 0) list.append(node("span", "muted glance-more", `+ ${others} ${others === 1 ? "post or page that mentions" : "posts or pages that mention"} you`));
    row.append(node("dt", "", "Accounts"), list);
    rows.append(row);
  }
  if (rows.children.length) card.append(rows);
  const go = node("button", "text-button glance-go", "Your details →");
  go.type = "button";
  go.addEventListener("click", () => showOutputMenu("details"));
  card.append(go);
  box.append(card);
  box.hidden = !rows.children.length && !line;
  $("goFixPlan").hidden = $("briefStepsBlock").hidden;
}
// The username a confirmed profile shows, from the server's clues for it.
function deeperHandle(card) {
  const clue = state.view?.deeper_clues?.[card.candidate_id];
  return clue?.username ? "@" + clue.username : "";
}
// Scenarios are made on request, in two steps: the quick ones come from the
// rules and show at once; then a local model, if one is set up, can write an
// example for each scam that fits, which takes minutes on a laptop.
function renderScenarioPanel(note) {
  const generated = !!state.output?.scenarios_generated;
  const stale = !!state.output?.scenarios_stale;
  const messages = state.view?.briefing?.messages || [];
  $("scenarioStart").hidden = generated && !stale;
  $("generateScenarios").textContent = stale ? "Update scenarios" : "Generate scenarios";
  $("scenarioStartText").textContent = stale
    ? "These scenarios were made by an earlier version of the app. Update them to match this snapshot."
    : "We match the details you confirmed against common kinds of personal scam message and show the ones they support, with warning signs. This takes a second and uses no AI.";
  const fit = messages.filter((m) => m.possible);
  const written = fit.some((m) => m.narrative);
  $("writeExamples").hidden = !generated || stale || !fit.length || written;
  if (!generated) {
    clear($("generatedScenarios")).hidden = true;
    return;
  }
  setScenarioNote(note || (written
    ? "Examples were written by a local model from the details in this report. They are illustrations, not real messages, and may contain mistakes."
    : fit.length
      ? "Want to see what such a message could say? A local model can write an example for each scam that fits. Nothing leaves this computer."
      : "None of these scam types fits your public details yet."));
}
function renderOutputChrome() {
  renderScoreStrip();
  renderOverviewCards();
  if (state.output) renderScenarioPanel();
  renderOutputNav();
}
function renderOutput(result) {
  renderPES();
  renderEvidence(result.output);
  renderFacts();
  $("generateScenarios").hidden = false;
  $("fullReportLink").href = reportURL();
  renderOutputChrome();
}
$("factQuery").addEventListener("input", renderFacts);
$("evidenceQuery").addEventListener("input", () => renderEvidence(state.output?.output));
// Each Output section can fold away; the table of contents opens it again.
$("inlineReport").addEventListener("click", (event) => {
  const button = event.target.closest?.(".out-toggle");
  if (!button) return;
  const section = button.closest(".out-section");
  const collapsed = section.classList.toggle("collapsed");
  button.setAttribute("aria-expanded", String(!collapsed));
  button.textContent = collapsed ? "Show" : "Hide";
});
init();

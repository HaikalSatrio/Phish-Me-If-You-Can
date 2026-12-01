"use strict";

const $ = (id) => document.getElementById(id);
const state = {
  token: "",
  view: null,
  selected: "",
  detail: "sources",
  draft: new Map(),
  original: new Map(),
  job: null,
  timer: null,
  pending: null,
  story: { step: 0, values: ["", "", ""] },
};
const decisions = {
  PENDING: "Not reviewed",
  CONFIRM: "Confirmed",
  REJECT: "Rejected",
  UNSURE: "Unsure",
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
function updateDraftBar() {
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
    changed() &&
    !window.confirm("You have unsaved decisions. Discard this draft?")
  )
    return;
  const view = await api(`/api/cases/${encodeURIComponent(id)}`);
  state.view = view;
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
  $("pesValue").textContent =
    view.report.pes == null
      ? "—"
      : Number(view.report.pes).toLocaleString("en-US", {
          maximumFractionDigits: 2,
        });
  $("pesNote").textContent =
    view.report.pes == null
      ? "Insufficient qualifying evidence"
      : "Experimental index, not a probability";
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
  const cards = state.view.cards.filter(
    (c) =>
      filter === "all" ||
      (state.draft.get(c.candidate_id) || c.decision) === filter,
  );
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
    if (!card.claims?.length) {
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
        "These claims reflect source statements. Review their context and time period.",
      ),
    );
    for (const claim of card.claims) {
      const row = node("section", "source-card");
      row.append(
        node("p", "claim-kind", claim.kind),
        node(
          "h4",
          "",
          [claim.role, claim.organization].filter(Boolean).join(" · ") ||
            "Source claim",
        ),
        node("p", "source-meta", `${claim.temporal} · ${claim.review}`),
        node("blockquote", "", claim.quote),
      );
      sourceMeta(row, claim.sources);
      content.append(row);
    }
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
  const observations = (state.view.snapshot.evidence || []).filter(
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
  );
  for (const e of observations.slice(0, 10)) {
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
        }[e.type] || e.type,
      ),
    );
    if (e.type === "page_text") {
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
      "Review each claim quotation and time period before using it.",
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
function renderGraph() {
  if (!state.view) return;
  const graph = $("includeUnconfirmed").checked
    ? state.view.graph
    : state.view.confirmed_graph;
  const canvas = clear($("graphCanvas"));
  const nodes = graph.nodes || [];
  const accounts = nodes.filter((n) => n.kind === "account").slice(0, 24);
  const facts = nodes.filter((n) => n.kind === "fact").slice(0, 64);
  if (!accounts.length) {
    canvas.append(
      node(
        "p",
        "empty-detail",
        "No accounts match this view. Confirm identities or include unconfirmed candidates.",
      ),
    );
    return;
  }
  const height = Math.max(
    330,
    accounts.length * 87 + 50,
    facts.length * 42 + 50,
  );
  const svg = svgNode("svg", {
    viewBox: `0 0 760 ${height}`,
    role: "img",
    "aria-label": "Map of accounts and source evidence",
  });
  const positions = new Map();
  const root = nodes.find((n) => n.kind === "subject");
  if (root) positions.set(root.id, { x: 105, y: height / 2 });
  accounts.forEach((n, i) =>
    positions.set(n.id, {
      x: 350,
      y: ((i + 1) * height) / (accounts.length + 1),
    }),
  );
  facts.forEach((n, i) =>
    positions.set(n.id, { x: 630, y: ((i + 1) * height) / (facts.length + 1) }),
  );
  for (const e of graph.edges || []) {
    const a = positions.get(e.from),
      b = positions.get(e.to);
    if (a && b)
      svg.append(
        svgNode("line", {
          x1: a.x + 65,
          y1: a.y,
          x2: b.x - 75,
          y2: b.y,
          class: "graph-edge",
        }),
      );
  }
  for (const n of nodes) {
    const p = positions.get(n.id);
    if (!p) continue;
    const subject = n.kind === "subject",
      account = n.kind === "account";
    const group = svgNode("g", {});
    group.append(
      svgNode("rect", {
        x: p.x - 82,
        y: p.y - 19,
        width: 164,
        height: 38,
        rx: account ? 8 : subject ? 12 : 18,
        class: subject
          ? "graph-subject"
          : account
            ? "graph-account" +
              (n.identity_state !== "ACCEPTED" ? " pending" : "")
            : "graph-fact",
      }),
    );
    group.append(
      svgNode(
        "text",
        {
          x: p.x,
          y: p.y + 4,
          "text-anchor": "middle",
          class: subject ? "graph-root-label" : "graph-label",
        },
        n.label.length > 25 ? n.label.slice(0, 23) + "…" : n.label,
      ),
    );
    group.append(
      svgNode(
        "title",
        {},
        n.label + (n.identity_state ? " · " + n.identity_state : ""),
      ),
    );
    svg.append(group);
  }
  canvas.append(svg);
  if (nodes.length > accounts.length + facts.length + 1)
    canvas.append(
      node(
        "p",
        "source-meta",
        "The visual map is limited for readability. The JSON snapshot contains all evidence.",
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
      toast(
        job.status === "cancelled"
          ? "Search cancelled. Available diagnostics were saved."
          : "Results are ready to review.",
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
    $("reviewDialog").close();
    state.original = new Map(state.draft);
    await openCase(view.id);
    toast("Review saved as a new snapshot.");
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

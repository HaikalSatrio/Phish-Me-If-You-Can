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
  PENDING: "Belum direview",
  CONFIRM: "Dikonfirmasi",
  REJECT: "Ditolak",
  UNSURE: "Belum yakin",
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
  web: "Situs publik",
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
  if (!value) return "Waktu tidak tersedia";
  const d = new Date(value);
  return Number.isNaN(d.getTime())
    ? value
    : d.toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" });
}
function host(value) {
  try {
    return new URL(value).hostname.replace(/^www\./, "");
  } catch {
    return value || "Sumber tidak tersedia";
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
    throw Error("Respons server tidak dapat dibaca.");
  }
  if (!response.ok) {
    const error = Error(data.error || `Permintaan gagal (${response.status}).`);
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
    ? `${count} keputusan siap disimpan`
    : "Keputusan identitas belum diubah";
  $("saveReview").disabled = !count;
}
function queryKind() {
  const q =
    state.story.step === 0 ? $("query").value.trim() : state.story.values[0];
  $("platformPanel").hidden = !q.startsWith("@");
  $("queryPlatform").required = q.startsWith("@");
  let label = "Sumber publik. Setiap hubungan dapat ditinjau.";
  if (/^https?:\/\//.test(q)) label = "Petunjuk: URL sumber publik";
  else if (q.startsWith("@"))
    label = "Petunjuk: username · pilih platform di bawah";
  else if (q.includes("@") && !q.includes(":"))
    label = "Petunjuk: email publik yang sama persis";
  else if (q.includes(":")) label = "Petunjuk: akun yang sudah diketahui";
  else if (q) label = "Petunjuk: nama untuk pencarian publik";
  $("queryKind").textContent = label;
}
function collectInput() {
  const query = state.story.values[0];

  const organizations = $("organizations")
    .value.split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
  if (organizations.length > 4)
    throw Error("Gunakan maksimal empat organisasi terkait.");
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
    !window.confirm("Ada keputusan yang belum disimpan. Tinggalkan draf ini?")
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
    `${view.demo ? "Data sintetis untuk review" : session ? "Hasil pengumpulan sumber publik" : "Snapshot yang diimpor"}${session?.updated_at ? " · " + readableDate(session.updated_at) : ""}`;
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
      : Number(view.report.pes).toLocaleString("id-ID", {
          maximumFractionDigits: 2,
        });
  $("pesNote").textContent =
    view.report.pes == null
      ? "Evidence belum memenuhi syarat"
      : "Indeks eksperimental, bukan probabilitas";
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
        node("span", "origin", "Ditautkan dari " + host(card.linked_from)),
      );
    else
      summary.append(
        node(
          "span",
          "origin",
          state.view.demo
            ? "Sumber pada fixture sintetis"
            : "Kandidat dari sumber publik",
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
        (decision !== state.original.get(card.candidate_id) ? " (draf)" : ""),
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
      choices.setAttribute("aria-label", "Keputusan identitas");
      for (const [value, label] of [
        ["CONFIRM", "Milik subjek"],
        ["REJECT", "Bukan subjek"],
        ["UNSURE", "Belum yakin"],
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
        node("summary", "", "Hash respons sumber"),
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
    card?.name || card?.title || "Belum ada kandidat";
  $("evidenceSubtitle").textContent = card
    ? platforms[platform(card.url)]
    : "Tambahkan petunjuk publik untuk melanjutkan.";
  if (!card) {
    content.append(
      node(
        "p",
        "empty-detail",
        "Diagnostik di bawah menjelaskan hasil pengumpulan yang belum menghasilkan kandidat.",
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
          "Belum ada hubungan pekerjaan atau pendidikan yang dapat diekstrak dari sumber kandidat ini.",
        ),
      );
      return;
    }
    content.append(
      node(
        "p",
        "source-note",
        "Klaim berikut mengikuti pernyataan sumber dan tetap perlu diperiksa konteks serta periodenya.",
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
            "Klaim sumber",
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
          "Tidak ada langkah riset tambahan untuk kandidat ini. Sumbernya dapat diperiksa pada tab Sumber.",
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
      if (step.from_url) row.append(node("p", "", "Dari: " + step.from_url));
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
        ? "Tautan ini adalah petunjuk dari sumber. Kepemilikan bersama antar-akun belum terverifikasi."
        : "Nama dan informasi profil adalah pernyataan dari sumber, bukan konfirmasi identitas.",
    ),
  );
  if (card.linked_from) {
    const origin = node("section", "source-card");
    origin.append(
      node("h4", "", "Asal penemuan"),
      safeLink(card.linked_from),
      node(
        "p",
        "source-meta",
        card.discovery_basis || "Hubungan publik yang perlu direview",
      ),
    );
    for (const proof of card.link_evidence || []) {
      sourceMeta(origin, proof.sources);
      const details = node("details");
      details.append(
        node("summary", "", "Lihat kutipan tautan asli"),
        node("pre", "", proof.quote),
        node("p", "source-meta", "Evidence: " + proof.evidence_id),
      );
      origin.append(details);
    }
    content.append(origin);
  }
  const profileRow = node("section", "source-card");
  profileRow.append(node("h4", "", "Halaman kandidat"), safeLink(card.url));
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
          page_title: "Judul halaman",
          search_title: "Judul indeks",
          page_description: "Deskripsi halaman",
          search_snippet: "Cuplikan indeks",
          page_text: "Teks sumber",
          profile_description: "Bio profil",
        }[e.type] || e.type,
      ),
    );
    if (e.type === "page_text") {
      const details = node("details");
      details.append(
        node("summary", "", "Baca teks yang dikumpulkan"),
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
      "Langkah berikutnya",
      "Pilih profil yang kamu dapat kaitkan dengan subjek, lalu simpan alasan keputusanmu.",
    ],
    PUBLIC_PROFILE_CLUE: [
      "Butuh petunjuk lain",
      "Gunakan nama, akun, atau URL publik yang lebih spesifik.",
    ],
    SOURCE_ACCESS: [
      "Sumber membatasi akses",
      "Gunakan sumber publik lain atau jalur API yang sesuai izin. Hambatan akses tidak membuktikan akun tidak ada.",
    ],
    EMPLOYER_SOURCE: [
      "Pekerjaan belum dapat ditentukan",
      "Sumber tambahan yang menyebut hubungan pekerjaan secara eksplisit dapat membantu.",
    ],
    PUBLIC_BIO_SOURCE: [
      "Tambahkan konteks identitas",
      "Biografi atau situs pribadi yang tertaut dapat membantu membedakan kandidat.",
    ],
    RELATION_REVIEW: [
      "Klaim perlu diperiksa",
      "Periksa kutipan dan periode pada setiap klaim sebelum menggunakannya.",
    ],
  };
  const [title, text] = labels[question.code] || [
    "Tindak lanjut",
    question.prompt,
  ];
  clear($("nextQuestion")).append(
    node("strong", "", title),
    node("span", "", text),
  );
}
function renderDiagnostics() {
  const s = state.view.snapshot.search;
  $("requestCount").textContent = s
    ? `${s.requests_used} request tercatat`
    : "Snapshot impor";
  $("scopeText").textContent =
    s?.scope || "Cakupan mengikuti evidence pada snapshot yang diimpor.";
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
    list.append(
      node("p", "muted", "Tidak ada event pengumpulan pada snapshot ini."),
    );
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
        "Belum ada akun yang memenuhi pilihan tampilan ini. Konfirmasikan identitas atau sertakan kandidat yang belum dikonfirmasi.",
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
    "aria-label": "Peta akun dan evidence sumber",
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
        "Peta visual dibatasi untuk keterbacaan. Snapshot JSON tetap memuat seluruh evidence.",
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
    list.append(
      node(
        "p",
        "empty-detail",
        "Belum ada snapshot tersimpan. Coba demo atau impor snapshot yang sudah kamu miliki.",
      ),
    );
  for (const entry of history.cases) {
    const button = node("button", "history-row");
    const label = node("span");
    label.append(
      node("strong", "", entry.title),
      node(
        "small",
        "",
        `${entry.candidates} kandidat · ${readableDate(entry.updated_at)}`,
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
    !window.confirm("Ada keputusan yang belum disimpan. Tinggalkan draf ini?")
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
  $("query").value = state.story.values[0];
  $("storyActions").hidden = true;
  $("storyNote").hidden = true;
  $("storyPrompt").textContent =
    "Menyusun jejak dari sumber publik. Tunggu sebentar.";
  $("jobPanel").hidden = false;
  $("searchSubmit").disabled = true;
  $("cancelJob").disabled = false;
  clearInterval(state.timer);
  const start = Date.parse(job.started_at) || Date.now();
  const tick = () => {
    $("jobElapsed").textContent =
      `${Math.max(0, Math.floor((Date.now() - start) / 1000))} detik - menunggu hasil sumber`;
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
        "Sesi server telah berubah. Muat ulang halaman dan periksa kasus tersimpan.",
        true,
      );
      return;
    }
    $("jobElapsed").textContent = "Koneksi terputus. Mencoba kembali...";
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
          ? "Pencarian dibatalkan. Diagnostik yang tersedia tetap disimpan."
          : "Hasil siap untuk ditinjau.",
      );
    } else if (job.status === "cancelled") toast("Pencarian dibatalkan.");
    else
      toast(
        job.error || "Pencarian tidak berhasil. Periksa petunjuk dan sumber.",
        true,
      );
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
    prompt: "Mulai dengan satu nama, email, username, atau tautan profil.",
    placeholder: "Ketik petunjuk pertamamu...",
    note: "Tekan Enter untuk melanjutkan.",
    limit: 4096,
  },
  {
    prompt: "Ada tempat kerja yang bisa membantu mempersempit pencarian?",
    placeholder: "Nama kantor, jika kamu tahu...",
    note: "Opsional. Lewati jika belum tahu.",
    limit: 150,
  },
  {
    prompt: "Satu petunjuk terakhir. Di kota atau wilayah mana?",
    placeholder: "Kota atau wilayah, jika kamu tahu...",
    note: "Opsional. Setelah ini, tinjau cakupan pencarianmu.",
    limit: 150,
  },
];
function showStoryStep(focus = true) {
  const step = state.story.step;
  const config = storySteps[step];
  $("storyPrompt").textContent = config.prompt;
  $("storyNote").textContent = config.note;
  $("storyProgress").textContent = `0${step + 1} / 03`;
  $("storyProgress").setAttribute("aria-label", `Langkah ${step + 1} dari 3`);
  $("storyBack").hidden = step === 0;
  $("query").value = state.story.values[step];
  $("query").placeholder = config.placeholder;
  $("query").setAttribute("aria-label", config.prompt);
  $("query").maxLength = config.limit;
  $("query").required = step === 0;
  $("query").type = step === 0 ? "search" : "text";
  $("storyNext").textContent =
    step && !$("query").value.trim()
      ? "Lewati"
      : step === 2
        ? "Tinjau pencarian"
        : "Lanjutkan";
  $("intro").classList.remove("story-enter");
  void $("intro").offsetWidth;
  $("intro").classList.add("story-enter");
  queryKind();
  if (focus) $("query").focus({ preventScroll: true });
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
    $("permissionQuery").textContent = [
      state.pending.query,
      state.pending.company,
      state.pending.location,
    ]
      .filter(Boolean)
      .join(" / ");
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
$("storyBack").addEventListener("click", () => {
  state.story.values[state.story.step] = $("query").value.trim();
  state.story.step = Math.max(0, state.story.step - 1);
  showStoryStep();
});
$("query").addEventListener("input", () => {
  const step = state.story.step;
  $("storyNext").textContent =
    step && !$("query").value.trim()
      ? "Lewati"
      : step === 2
        ? "Tinjau pencarian"
        : "Lanjutkan";
});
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
    $("jobElapsed").textContent =
      "Menghentikan permintaan yang masih berjalan…";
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
    toast("Review disimpan sebagai snapshot baru.");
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
      throw Error("Ukuran snapshot maksimal 16 MiB.");
    const text = await file.text();
    JSON.parse(text);
    const view = await api("/api/import", { method: "POST", body: text });
    await openCase(view.id);
    toast("Snapshot diimpor. Tidak ada URL yang diakses.");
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
    $("localState").classList.toggle("offline", !boot.search_ready);
    $("localState").lastChild.textContent = boot.search_ready
      ? "SearXNG siap · lokal"
      : "Workspace lokal";
    $("localState").title = boot.search_ready
      ? "Mesin pencarian lokal tersedia"
      : "SearXNG belum terdeteksi; sumber fallback tetap bergantung pada jaringan.";
    $("requestBudget").textContent = `Maks. ${boot.request_budget} request`;
    $("searchDeadline").textContent = `Maks. ${boot.timeout_seconds} detik`;
    await refreshHistoryCount();
    if (boot.active_job) watchJob(boot.active_job);
  } catch (e) {
    $("searchSubmit").disabled = true;
    toast("Server lokal belum siap. " + e.message, true);
  }
}
init();

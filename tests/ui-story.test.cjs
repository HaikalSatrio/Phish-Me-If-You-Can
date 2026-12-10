const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function setup(storage = new Map()) {
  const elements = new Map();
  const requests = [];
  const sceneEvents = [];
  const responses = new Map();
  let generated = 0;
  function element(id) {
    if (!elements.has(id)) {
      elements.set(id, {
        value: "",
        hidden: false,
        checked: false,
        required: false,
        classList: { add() {}, remove() {}, toggle() {} },
        events: {},
        attrs: {},
        textContent: "",
        children: [],
        dataset: {},
        append(...children) { this.children.push(...children); },
        addEventListener(name, fn) {
          (this.events[name] ||= []).push(fn);
        },
        setAttribute(name, value) {
          this.attrs[name] = value;
        },
        getAttribute(name) {
          return this.attrs[name] ?? null;
        },
        focus() {},
        replaceChildren() {
          this.children = [];
        },
        reset() {},
        showModal() {
          this.open = true;
        },
        reportValidity() {
          return !this.required || Boolean(this.value.trim());
        },
      });
    }
    return elements.get(id);
  }
  const context = vm.createContext({
    document: {
      body: element("body"),
      getElementById: element,
      querySelectorAll: () => [],
      createElement: () => element(`node-${++generated}`),
      createElementNS: () => element(`node-${++generated}`),
    },
    window: {
      addEventListener() {},
      confirm: () => true,
      dispatchEvent(event) {
        sceneEvents.push(event);
      },
    },
    CustomEvent: class {
      constructor(type, options) {
        this.type = type;
        this.detail = options.detail;
      }
    },
    fetch(url) {
      requests.push(url);
      if (responses.has(url)) return Promise.resolve({ok:true,json:async () => responses.get(url)});
      return new Promise(() => {});
    },
    localStorage: {setItem:(key,value) => storage.set(key,value),getItem:(key) => storage.get(key) || null},
    setTimeout,
    clearTimeout,
    setInterval,
    clearInterval,
    URL,
    console,
  });
  vm.runInContext(
    fs.readFileSync(path.join(__dirname, "../web/app.js"), "utf8"),
    context,
  );
  return {
    element,
    requests,
    sceneEvents,
    responses,
    storage,
    read: (expression) => vm.runInContext(expression, context),
    submit(value) {
      element("query").value = value;
      for (const fn of element("queryForm").events.submit)
        fn({ preventDefault() {} });
    },
    back() {
      for (const fn of element("storyBack").events.click) fn();
    },
  };
}

test("result filter searches source clues together without using the initial query", () => {
  const ui = setup();
  ui.read(`globalThis.filterCard = { candidate_id: "a", name: "Mira Putri", url: "https://github.com/mira-observed", claims: [{organization: "Orbit Labs"}] };
    globalThis.filterView = {snapshot: {search: {name: "old-input"}, evidence: [{candidate_id: "a", value: "Security engineering"}, {candidate_id: "b", value: "Unrelated secret"}]}};`);
  for (const query of ["MIRA github", "mira-observed", "orbit security", "  "]) {
    assert.equal(ui.read(`matchesResult(filterCard, ${JSON.stringify(query)}, filterView)`), true);
  }
  for (const query of ["old-input", "unrelated", "mira missing"]) {
    assert.equal(ui.read(`matchesResult(filterCard, ${JSON.stringify(query)}, filterView)`), false);
  }
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("node labels wrap within two lines and preserve full short names", () => {
  const ui = setup();
  assert.equal(ui.read('graphLabelLines("Mira Anindya Putri", 20).join(" ")'), "Mira Anindya Putri");
  assert.equal(ui.read('graphLabelLines("Mira Anindya Putri – Security Engineering", 20).length'), 2);
  assert.equal(ui.read('graphLabelLines("x".repeat(120), 39).every(line => Array.from(line).length <= 39)'), true);
});

test("filtering and clearing results preserves review drafts and shows the empty state", () => {
  const ui = setup();
  ui.read(`state.view = {cards: [{candidate_id:"a", name:"Mira Putri",url:"https://github.com/mira",decision:"PENDING"}],snapshot:{}};
    state.selected = "a"; state.detail = "claims"; state.draft.set("a", "CONFIRM");`);
  ui.element("candidateFilter").value = "CONFIRM";
  ui.element("resultQuery").value = "missing";
  for (const fn of ui.element("resultQuery").events.input) fn();
  assert.equal(ui.element("noCandidates").hidden, false);
  assert.equal(ui.element("resultCount").textContent, "0 of 1 candidates");
  assert.equal(ui.read('state.draft.get("a")'), "CONFIRM");
  for (const fn of ui.element("clearResultQuery").events.click) fn();
  assert.equal(ui.element("candidateList").children.length, 1);
  assert.equal(ui.element("resultCount").textContent, "1 of 1 candidates");
  assert.equal(ui.read("state.selected"), "a");
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("exposure map renders wide rectangular nodes and category edges", () => {
  const ui = setup();
  ui.element("includeUnconfirmed").checked = true;
  ui.read(`state.view = {graph: {nodes: [
    {id:"s",kind:"subject",label:"Mira Anindya Putri"},
    {id:"a",kind:"account",label:"github.com/mira",identity_state:"ACCEPTED"},
    {id:"f",kind:"fact",label:"Orbit University",category:"affiliation",status:"OBSERVED"}
  ],edges:[{from:"s",to:"a"},{from:"a",to:"f"}]}}; renderGraph();`);
  const svg = ui.element("graphCanvas").children[0];
  assert.match(svg.attrs.viewBox, /^0 0 1280 /);
  assert.ok(svg.children[0].children.some(path => path.attrs.class.includes("edge-affiliation")));
  const rectangles = svg.children.flatMap(group => group.children).filter(child => child.attrs.width);
  assert.deepEqual(rectangles.map(rect => rect.attrs.width), [180, 260, 360]);
  assert.ok(rectangles.every(rect => rect.attrs.height === 56));
});

test("first clue is required and no collection starts during onboarding", () => {
  const ui = setup();
  assert.equal(
    ui.element("storyPrompt").textContent,
    "Name, email, username, or profile URL",
  );
  assert.equal(ui.element("query").placeholder, "");
  ui.submit("");
  assert.equal(ui.read("state.story.step"), 0);
  assert.equal(ui.element("permissionDialog").open, undefined);
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("output stays inline and requests scenarios only when explicitly generated", async () => {
  const ui = setup();
  const endpoint = "/api/cases/aaaaaaaaaaaaaaaaaaaaaaaa/output";
  ui.responses.set(endpoint,{output:{profiles:[],confidence:{level:"Low",score:25,basis:[],limitation:"Heuristic"},observed:[],inferred:[],correlations:[],exposures:[]},scenarios_generated:false});
  ui.read('state.view = {id: "aaaaaaaaaaaaaaaaaaaaaaaa",cards:[{decision:"CONFIRM"}],snapshot:{}};');
  await ui.read("showInlineReport(true)");
  assert.equal(ui.element("inlineReport").hidden, false);
  assert.equal(ui.element("caseWorkbench").hidden, true);
  assert.equal(ui.element("reportFrame").attrs.src, undefined);
  assert.equal(ui.element("generatedScenarios").hidden,true);
  assert.equal(ui.element("openReport").textContent, "Back to results");
  for (const fn of ui.element("openReport").events.click)
    fn({ preventDefault() {} });
  assert.equal(ui.element("inlineReport").hidden, true);
  assert.equal(ui.element("caseWorkbench").hidden, false);
  assert.deepEqual(ui.requests, ["/api/bootstrap",endpoint]);
});

test("deeper dialog uses selected source defaults rather than the original query", () => {
  const ui = setup();
  ui.read(
    `state.view = {id: "case", title: "Mira", snapshot: {search: {name: "Mira"}, candidates: [], evidence: []}, deeper_clues: {selected: {name: "Mira Anindya Putri", name_origin: "candidate", username: "mira-observed", platform: "github", company: "Orbit Labs"}}}; openDeeperSearch({candidate_id: "selected", url: "https://github.com/mira-observed", name: "Mira", claims: []});`,
  );
  assert.equal(ui.element("deeperName").value, "Mira Anindya Putri");
  assert.equal(ui.element("deeperUsername").value, "github:@mira-observed");
  assert.equal(ui.element("deeperCompany").value, "Orbit Labs");
  assert.equal(
    ui.element("deeperNameLabel").textContent,
    "Name from selected profile",
  );
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("refresh restores selected candidates, drafts, and result filters", async () => {
  const ui = setup();
  const view = {id:"aaaaaaaaaaaaaaaaaaaaaaaa",title:"Mira",cards:[{candidate_id:"a",name:"Mira Example",url:"https://github.com/mira",decision:"PENDING"}],snapshot:{candidates:[],evidence:[],search:{}},graph:{nodes:[],edges:[]},confirmed_graph:{nodes:[],edges:[]},questions:[]};
  ui.read(`state.view = ${JSON.stringify(view)}; state.selected="a"; state.draft.set("a","CONFIRM"); state.original.set("a","PENDING");`);
  ui.element("resultQuery").value = "Mira";
  ui.element("candidateFilter").value = "all";
  ui.element("inlineReport").hidden = true;
  ui.read("persistWorkspace()");
  const restored = setup(ui.storage);
  restored.responses.set("/api/cases/"+view.id,view);
  restored.responses.set("/api/cases",{cases:[]});
  restored.read('state.detail="claims"');
  await restored.read("restoreWorkspace()");
  assert.equal(restored.read("state.view.id"),view.id);
  assert.equal(restored.read('state.draft.get("a")'),"CONFIRM");
  assert.equal(restored.read('state.original.get("a")'),"PENDING");
  assert.equal(restored.element("resultQuery").value,"Mira");
  assert.equal(restored.element("saveReview").disabled,false);
  assert.equal(restored.element("deepSearch").disabled,true);
  assert.equal(restored.element("candidateList").children.length,1);
});

test("the title starts a blank workspace even with a saved case and old job", async () => {
  const ui = setup(new Map([["pmiyc.workspace.v1", JSON.stringify({caseId:"old", jobId:"old-job"})]]));
  const href = "http://127.0.0.1:8787/?new";
  ui.element("restartSearch").href = href;
  ui.element("localState").lastChild = {};
  ui.responses.set("/api/jobs/old-job/cancel", {status:"cancelling"});
  ui.read(`window.location = {href:"http://127.0.0.1:8787/", pathname:"/", assign(url) { this.href = url; }};
    window.history = {replaceState() {}};
    state.job = {id:"old-job"};`);
  await ui.element("restartSearch").events.click[0]({preventDefault() {}});
  assert.equal(ui.read("window.location.href"), href);
  assert.ok(ui.requests.includes("/api/jobs/old-job/cancel"));

  const next = setup(ui.storage);
  next.element("localState").lastChild = {};
  next.read(`window.location = {href:${JSON.stringify(href)}, pathname:"/"};
    window.history = {replaceState() {}};`);
  next.responses.set("/api/bootstrap", {token:"local-token", active_job:{id:"old-job"}});
  next.responses.set("/api/cases", {cases:[{id:"old"}]});
  await next.read("init()");
  const stored = JSON.parse(next.storage.get("pmiyc.workspace.v1"));
  assert.equal(stored.caseId, null);
  assert.equal(stored.jobId, null);
  assert.deepEqual(stored.story, {step:0, values:["","",""]});
  assert.equal(next.element("query").value, "");
  assert.ok(!next.requests.includes("/api/cases/old"));
});

test("candidate plus toggles selection and batch deep search uses all saved candidates", () => {
  const ui = setup();
  ui.read(`state.view={id:"case",cards:[{candidate_id:"a",name:"Mira",url:"https://github.com/mira",decision:"PENDING"}],snapshot:{candidates:[],evidence:[],search:{}},deeper_clues:{a:{name:"Mira Example",username:"mira",platform:"github"}}};state.selected="a";state.detail="claims";state.draft.set("a","PENDING");state.original.set("a","PENDING");`);
  ui.element("candidateFilter").value = "all";
  ui.read("renderCandidates()");
  let button = ui.element("candidateList").children[0].children.at(-1);
  assert.equal(button.textContent,"+");
  button.events.click[0]();
  assert.equal(ui.read('state.draft.get("a")'),"CONFIRM");
  button = ui.element("candidateList").children[0].children.at(-1);
  button.events.click[0]();
  assert.equal(ui.read('state.draft.get("a")'),"PENDING");
  ui.read(`state.view.cards[0].decision="CONFIRM";state.view.cards.push({candidate_id:"b",name:"Mira Example",url:"https://portfolio.example/",decision:"CONFIRM"});state.draft=new Map(state.view.cards.map(c=>[c.candidate_id,c.decision]));state.original=new Map(state.draft);updateDraftBar();openCollectionSearch();`);
  assert.equal(ui.element("deepSearch").textContent,"Deep Search (2)");
  assert.equal(ui.read("state.pending.deepen.candidateIds.join(',')"),"a,b");
  assert.deepEqual(ui.requests,["/api/bootstrap"]);
});

test("Save persists deselection without generating output or scenarios", async () => {
  const ui = setup();
  const id="aaaaaaaaaaaaaaaaaaaaaaaa", nextId="bbbbbbbbbbbbbbbbbbbbbbbb";
  const view={id:nextId,title:"Mira",cards:[{candidate_id:"a",name:"Mira Example",url:"https://github.com/mira",decision:"PENDING"}],snapshot:{candidates:[],evidence:[],search:{}},graph:{nodes:[],edges:[]},confirmed_graph:{nodes:[],edges:[]},questions:[]};
  ui.responses.set(`/api/cases/${id}/review`,view);
  ui.responses.set(`/api/cases/${nextId}`,view);
  ui.responses.set("/api/cases",{cases:[]});
  ui.read(`state.view={...${JSON.stringify(view)},id:"${id}"};state.detail="claims";state.original.set("a","CONFIRM");state.draft.set("a","PENDING");`);
  await ui.read("saveCollection()");
  assert.equal(ui.read("state.view.id"),nextId);
  assert.equal(ui.read("savedCandidates().length"),0);
  assert.equal(ui.read("changed()"),0);
  assert.equal(ui.element("inlineReport").hidden,true);
  assert.equal(ui.requests.some(url=>url.endsWith("/output") || url.endsWith("/scenarios")),false);
});

test("scene follows input progression and typing without receiving user data", () => {
  const ui = setup();
  ui.submit("Mira Example");
  ui.submit("Orbit Labs");
  ui.back();
  const steps = ui.sceneEvents
    .filter((event) => event.type === "pmiyc:journey")
    .map((event) => event.detail.step);
  assert.deepEqual(steps, [0, 1, 2, 1]);
  for (const fn of ui.element("query").events.input) fn();
  assert.ok(
    ui.sceneEvents.some(
      (event) => event.type === "pmiyc:activity" && event.detail.typing,
    ),
  );
  assert.ok(!JSON.stringify(ui.sceneEvents).includes("Mira"));
  assert.ok(!JSON.stringify(ui.sceneEvents).includes("Orbit"));
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("Escape returns to the previous answer without visible navigation controls", () => {
  const ui = setup();
  ui.submit("Mira Example");
  ui.element("query").value = "Orbit Labs";
  let prevented = false;
  for (const fn of ui.element("query").events.keydown) {
    fn({
      key: "Escape",
      preventDefault() {
        prevented = true;
      },
    });
  }
  assert.equal(prevented, true);
  assert.equal(ui.read("state.story.step"), 0);
  assert.equal(ui.element("query").value, "Mira Example");
  ui.submit("Mira Demo");
  assert.equal(ui.element("query").value, "Orbit Labs");
});

test("each answer reaches its own field without replacing the primary clue", () => {
  const ui = setup();
  ui.submit("mira@example.org");
  assert.equal(ui.read("state.story.step"), 1);
  assert.equal(ui.element("query").required, false);
  ui.submit("Orbit Labs");
  ui.submit("Bandung");
  assert.equal(ui.read("state.pending.query"), "mira@example.org");
  assert.equal(ui.read("state.pending.company"), "Orbit Labs");
  assert.equal(ui.read("state.pending.location"), "Bandung");
  assert.equal(ui.element("permissionDialog").open, true);
  assert.equal(ui.element("reviewPrimary").textContent, "mira@example.org");
  assert.equal(ui.element("reviewCompany").textContent, "Orbit Labs");
  assert.equal(ui.element("reviewLocation").textContent, "Bandung");
  assert.equal(ui.element("reviewCompanyRow").hidden, false);
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("optional clues can be skipped and username platform remains required", () => {
  const ui = setup();
  ui.submit("@mira-demo");
  ui.submit("");
  ui.submit("");
  assert.equal(ui.read("state.pending.query"), "@mira-demo");
  assert.equal(ui.read("state.pending.company"), "");
  assert.equal(ui.read("state.pending.location"), "");
  assert.equal(ui.element("queryPlatform").required, true);
  assert.equal(ui.element("platformPanel").hidden, false);
  assert.equal(ui.element("reviewCompanyRow").hidden, true);
  assert.equal(ui.element("reviewLocationRow").hidden, true);
});

test("continue control reflects required input, optional clues, and server readiness", () => {
  const ui = setup();
  assert.equal(ui.element("searchSubmit").disabled, true);
  ui.read('state.token = "local-test-session"; updateStoryAction();');
  assert.equal(ui.element("searchSubmit").disabled, true);
  ui.element("query").value = "Mira Example";
  for (const fn of ui.element("query").events.input) fn();
  assert.equal(ui.element("searchSubmit").disabled, false);
  assert.equal(ui.element("searchSubmit").attrs["aria-label"], "Continue");
  ui.submit("Mira Example");
  assert.equal(ui.element("searchSubmit").disabled, false);
  assert.equal(
    ui.element("searchSubmit").attrs["aria-label"],
    "Skip this clue",
  );
  ui.submit("");
  ui.element("query").value = "London";
  for (const fn of ui.element("query").events.input) fn();
  assert.equal(ui.element("searchSubmit").attrs["aria-label"], "Review search");
});

test("circular clear control resets only the current answer without advancing", () => {
  const ui = setup();
  ui.read('state.token = "local-test-session";');
  ui.submit("Mira Example");
  ui.element("query").value = "Orbit Labs";
  for (const fn of ui.element("query").events.input) fn();
  assert.equal(ui.element("clearQuery").hidden, false);
  for (const fn of ui.element("clearQuery").events.click) fn();
  assert.equal(ui.element("query").value, "");
  assert.equal(ui.element("clearQuery").hidden, true);
  assert.equal(ui.read("state.story.step"), 1);
  assert.equal(ui.read("state.story.values[0]"), "Mira Example");
  assert.equal(
    ui.element("searchSubmit").attrs["aria-label"],
    "Skip this clue",
  );
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("going back preserves answers and editing a clue updates the review", () => {
  const ui = setup();
  ui.submit("Mira Example");
  ui.submit("Orbit Labs");
  ui.element("query").value = "Bandung";
  ui.back();
  assert.equal(ui.element("query").value, "Orbit Labs");
  ui.back();
  assert.equal(ui.element("query").value, "Mira Example");
  ui.submit("Mira Demo");
  assert.equal(ui.element("query").value, "Orbit Labs");
  ui.submit("Orbit Studio");
  assert.equal(ui.element("query").value, "Bandung");
  ui.submit("Jakarta");
  assert.equal(ui.read("state.pending.query"), "Mira Demo");
  assert.equal(ui.read("state.pending.company"), "Orbit Studio");
  assert.equal(ui.read("state.pending.location"), "Jakarta");
});

function savedPageReview() {
  return {
    id: "aaaaaaaaaaaaaaaaaaaaaaaa", title: "Example", demo: false,
    cards: [{ candidate_id: "seed", name: "Example", url: "https://portfolio.example/", decision: "CONFIRM" }],
    snapshot: { search: {}, candidates: [], evidence: [] }, questions: [],
    graph: { nodes: [], edges: [] }, confirmed_graph: { nodes: [], edges: [] },
  };
}

test("a failed or cancelled round releases the case for another review", async () => {
  for (const status of ["error", "cancelled"]) {
    const ui = setup();
    const view = savedPageReview();
    ui.responses.set("/api/jobs/round", {status});
    ui.read(`state.view = ${JSON.stringify(view)}; state.detail = "claims";
      state.draft.set("seed","CONFIRM"); state.original = new Map(state.draft);
      state.job = {id:"round"}; updateDraftBar();`);
    assert.equal(ui.element("deepSearch").disabled, true);
    await ui.read('pollJob("round")');
    assert.equal(ui.element("deepSearch").disabled, false);
    assert.equal(ui.read("state.view.id"), view.id);
    assert.equal(JSON.parse(ui.storage.get("pmiyc.workspace.v1")).jobId, null);
  }
});

test("restoring a missing job retains the case and clears its saved job ID", async () => {
  const view = savedPageReview();
  const ui = setup(new Map([["pmiyc.workspace.v1", JSON.stringify({caseId:view.id, jobId:"expired"})]]));
  ui.responses.set("/api/cases/" + view.id, view);
  ui.responses.set("/api/cases", {cases:[]});
  ui.read(`state.detail = "claims"; const normalFetch = fetch;
    fetch = (url, options) => url === "/api/jobs/expired"
      ? Promise.resolve({ok:false, status:404, json:async () => ({error:"Job not found"})})
      : normalFetch(url, options);`);
  assert.equal(await ui.read("restoreWorkspace()"), true);
  assert.equal(ui.read("state.view.id"), view.id);
  assert.equal(ui.element("deepSearch").disabled, false);
  assert.equal(JSON.parse(ui.storage.get("pmiyc.workspace.v1")).jobId, null);
});


test("an Output snapshot keeps both scenario panels gated until explicit generation", async () => {
  const ui = setup();
  const id = "case-a";
  const payload = {output:{profiles:[],confidence:{level:"Low",score:0},observed:[],inferred:[],exposures:[]},scenarios_generated:false};
  ui.responses.set("/api/cases/case-a/output", payload);
  ui.responses.set("/api/cases/case-a/scenarios", {...payload, scenarios_generated:true, scenarios:[]});
  ui.read(`state.view = {id:"case-a", cards:[], snapshot:{}, report:{
    identity_states:{a:"ACCEPTED"}, scenarios:[{id:"test",support:0,met:[],missing:[],evidence_ids:[]}]
  }, briefing:{headline:"Overview",messages:[{title:"Private example"}]}};`);
  await ui.read("showInlineReport(true)");
  assert.equal(ui.element("briefMessagesBlock").hidden, true);
  assert.equal(ui.element("scenarios").hidden, true);
  assert.equal(ui.element("generatedScenarios").hidden, true);
  await ui.element("generateScenarios").events.click[0]();
  assert.equal(ui.element("briefMessagesBlock").hidden, false);
  assert.equal(ui.element("scenarios").hidden, false);
  assert.equal(ui.element("generatedScenarios").hidden, false);
  assert.deepEqual(ui.requests, ["/api/bootstrap", "/api/cases/"+id+"/output", "/api/cases/"+id+"/scenarios"]);
});

test("generated scenarios point the full report at the local model, and stale ones can be updated", async () => {
  const ui = setup();
  const payload = {output:{profiles:[],confidence:{level:"Low",score:0},observed:[],inferred:[],exposures:[]},scenarios:[{title:"Old"}]};
  ui.responses.set("/api/cases/case-a/output", {...payload, scenarios_generated:true, scenarios_stale:true});
  ui.responses.set("/api/cases/case-a/scenarios", {...payload, scenarios_generated:true, scenarios_stale:false});
  ui.read(`state.view = {id:"case-a", cards:[], snapshot:{}, report:{identity_states:{}, scenarios:[]}, briefing:{}};`);
  await ui.read("showInlineReport(true)");
  assert.equal(ui.element("generateScenarios").hidden, false);
  assert.equal(ui.element("generateScenarios").textContent, "Update scenarios");
  assert.equal(ui.element("fullReportLink").href, "/api/cases/case-a/report?narrate=1");
  const links = ui.element("generatedScenarios").children.flatMap((c) => c.children || []).filter((c) => c.href);
  assert.deepEqual(links.map((l) => l.href), ["/api/cases/case-a/report?narrate=1"]);
  await ui.element("generateScenarios").events.click[0]();
  assert.equal(ui.element("generateScenarios").hidden, true);
  ui.read("state.output = null");
  assert.equal(ui.read("reportURL()"), "/api/cases/case-a/report");
});

test("failed case navigation keeps every review draft", async () => {
  const ui = setup();
  ui.read(`state.view = {id:"current"}; state.original.set("a","PENDING");
    state.draft.set("a","CONFIRM"); state.claimDraft.set("claim","ACCEPT");
    state.factDraft.set("email|example",{decision:"NOT_MINE"});
    fetch = async () => ({ok:false,status:503,json:async () => ({error:"Try again"})});`);
  await assert.rejects(ui.read('openCase("another")'), /Try again/);
  assert.equal(ui.read('state.view.id'), "current");
  assert.equal(ui.read('state.draft.get("a")'), "CONFIRM");
  assert.equal(ui.read('state.claimDraft.get("claim")'), "ACCEPT");
  assert.equal(ui.read('state.factDraft.get("email|example").decision'), "NOT_MINE");
});

test("refreshing with a deleted case opens a blank workspace and forgets its drafts", async () => {
  const storage = new Map([["pmiyc.workspace.v1", JSON.stringify({
    caseId:"missing", draft:[["a","CONFIRM"]], story:{step:2,values:["Previous person","",""]}
  })]]);
  const ui = setup(storage);
  ui.read('fetch = async () => ({ok:false,status:404,json:async () => ({error:"Snapshot not found"})})');
  assert.equal(await ui.read("restoreWorkspace()"), true);
  const saved = JSON.parse(storage.get("pmiyc.workspace.v1"));
  assert.equal(saved.caseId,null);
  assert.deepEqual(saved.draft,[]);
  assert.deepEqual(saved.story,{step:0,values:["","",""]});
});

test("Output evidence groups every inferred detail and names search sources", () => {
  const ui = setup();
  const groups = ui.read(`groupInferred([
    {category:"routine", type:"hashtag", label:"a"}, {category:"social", type:"post", label:"b"},
    {category:"routine", type:"hashtag", label:"c"}, {category:"affiliation", type:"education", label:"d"},
    {type:"other", label:"e"}
  ]).map(g => [g.type, g.items.length])`);
  assert.deepEqual(JSON.parse(JSON.stringify(groups)), [["education",1],["other",1],["hashtag",2],["post",1]]);
  assert.equal(ui.read('sourceLabel("http://127.0.0.1:8888/search?q=x")'), "Local search (SearXNG)");
  assert.equal(ui.read('sourceLabel("https://html.duckduckgo.com/html/?q=x")'), "DuckDuckGo search");
  assert.equal(ui.read('sourceLabel("https://www.instagram.com/p/abc/")'), "Instagram post");
  assert.equal(ui.read('sourceLabel("https://www.example.org/team")'), "example.org");
  const links = ui.read('sourceLinks(["https://www.instagram.com/p/a/","https://www.instagram.com/p/b/","https://example.org/"]).children.map(a => a.textContent)');
  assert.deepEqual(JSON.parse(JSON.stringify(links)), ["Instagram post 1","Instagram post 2","example.org"]);
});

test("Output detail filters keep every detail reachable", () => {
  const ui = setup();
  ui.read(`state.view = {facts: [
    {category:"email", value:"a@example.org", label:"Email", status:"needs_confirmation"},
    {category:"name", value:"Mira", label:"Name", status:"counted"},
    {category:"event", value:"Old trip", label:"Event", status:"stale"}
  ]}; renderFacts();`);
  assert.equal(ui.element("factAsk").children.length, 1);
  assert.equal(ui.element("factRest").children.length, 2);
  ui.read('state.factFilter = "held"; renderFacts();');
  assert.equal(ui.element("factAsk").children.length, 0);
  assert.equal(ui.element("factRest").children.length, 1);
  ui.read('state.factFilter = "all";');
  ui.element("factQuery").value = "mira";
  ui.read("renderFacts()");
  assert.equal(ui.element("factRest").children.length, 1);
  ui.element("factQuery").value = "nothing";
  ui.read("renderFacts()");
  assert.equal(ui.element("factEmpty").hidden, false);
});
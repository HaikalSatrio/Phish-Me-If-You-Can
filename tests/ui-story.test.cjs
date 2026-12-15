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
    sessionStorage: {setItem:(key,value) => storage.set(key,value),getItem:(key) => storage.get(key) || null,removeItem:(key) => storage.delete(key)},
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

test("exposure map groups pages and details and folds captions away", () => {
  const ui = setup();
  ui.element("includeUnconfirmed").checked = true;
  ui.read(`state.view = {graph: {nodes: [
    {id:"s",kind:"subject",label:"Mira Anindya Putri"},
    {id:"a",kind:"account",label:"github.com/mira",url:"https://github.com/mira",identity_state:"ACCEPTED"},
    {id:"f",kind:"fact",label:"Orbit University",category:"affiliation",status:"OBSERVED",accounts:["a"]},
    {id:"p",kind:"fact",label:"post 2026-01-01",type:"post",category:"social",status:"UNVERIFIED",accounts:["a"]},
    {id:"c",kind:"fact",label:"Bouldering",category:"routine",status:"UNVERIFIED",accounts:["a"]}
  ],edges:[{from:"s",to:"a",kind:"identity_link"},{from:"a",to:"f",kind:"exposes"},{from:"a",to:"p",kind:"exposes"},{from:"p",to:"c",kind:"reveals"}]}}; renderGraph();`);
  const [pages, groups] = ui.element("graphCanvas").children;
  assert.equal(pages.children[0].children[0].textContent, "github.com");
  assert.equal(pages.children[0].children[1].textContent, "2");
  assert.equal(groups.children.length, 3);
  const pageGroup = groups.children[0];
  assert.equal(pageGroup.children[0].children[1].textContent, "1 detail");
  assert.equal(
    pageGroup.children[1].children[0].children[0].children[0].textContent,
    "Orbit University",
  );
  assert.equal(
    pageGroup.children[1].children[0].children[0].attrs["aria-pressed"],
    "true",
  );
  // A clue read only from a caption stays with its own kind, but is marked as
  // post-born, and the post itself never becomes a competing detail row.
  assert.equal(
    groups.children[1].children[0].children[0].children[1].textContent,
    "Places & events · read from your posts",
  );
  assert.equal(
    groups.children[2].children[0].children[0].textContent,
    "Posts read (1)",
  );
  assert.equal(
    ui.element("graphSummary").children[0].textContent,
    "1 page · 2 details · 1 post read",
  );
  // A page answers the other way round: it lists the details found on it.
  for (const fn of pages.children[0].events.click) fn();
  const detail = ui.element("graphDetail").children;
  assert.equal(detail[1].textContent, "github.com/mira");
  assert.equal(
    detail[6].children[0].children[0].textContent,
    "Orbit University",
  );
  // A post is a source, so its panel never claims to be a detail.
  const postRow = groups.children[2].children[1].children[0].children[0];
  for (const fn of postRow.events.click) fn();
  assert.equal(
    ui.element("graphDetail").children[2].textContent,
    "A source, not a detail",
  );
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
  assert.equal(ui.element("openReport").hidden, false);
  assert.equal(ui.element("caseDeeper").hidden, false);
  for (const fn of ui.element("openReport").events.click)
    fn({ preventDefault() {} });
  assert.equal(ui.element("inlineReport").hidden, true);
  assert.equal(ui.element("caseWorkbench").hidden, false);
  assert.equal(ui.element("openReport").hidden, true);
  assert.equal(ui.element("caseDeeper").hidden, true);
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

test("Me and Not me toggle a row and batch deep search uses all saved candidates", () => {
  const ui = setup();
  ui.read(`state.view={id:"case",cards:[{candidate_id:"a",name:"Mira",url:"https://github.com/mira",decision:"PENDING"}],snapshot:{candidates:[],evidence:[],search:{}},deeper_clues:{a:{name:"Mira Example",username:"mira",platform:"github"}}};state.selected="a";state.detail="claims";state.draft.set("a","PENDING");state.original.set("a","PENDING");`);
  ui.element("candidateFilter").value = "all";
  ui.read("renderCandidates()");
  const actions = () => ui.element("candidateList").children[0].children[1].children[0].children[1].children;
  let [me, notMe] = actions();
  assert.equal(me.textContent,"Me");
  assert.equal(notMe.textContent,"Not me");
  me.events.click[0]();
  assert.equal(ui.read('state.draft.get("a")'),"CONFIRM");
  [me, notMe] = actions();
  assert.equal(me.attrs["aria-pressed"],"true");
  me.events.click[0]();
  assert.equal(ui.read('state.draft.get("a")'),"PENDING");
  [me, notMe] = actions();
  notMe.events.click[0]();
  assert.equal(ui.read('state.draft.get("a")'),"REJECT");
  notMe = actions()[1];
  notMe.events.click[0]();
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

test("weak and partial clues stay visible together for review", () => {
  const ui = setup();
  const cards = [
    {candidate_id:"a",name:"Mira Example",url:"https://mira.example/",decision:"PENDING"},
    {candidate_id:"b",name:"Mira",url:"https://github.com/mira",decision:"PENDING"},
    {candidate_id:"c",name:"Mira E.",url:"https://campus.example/mira",decision:"PENDING"},
    {candidate_id:"d",name:"M. Example",url:"https://example.org/m",decision:"PENDING"},
  ];
  const relevance = {a:{level:"likely",reasons:["Mentions Orbit University"]},b:{level:"likely",reasons:[]},c:{level:"possible",reasons:[]},d:{level:"unlikely",reasons:[]}};
  ui.read(`state.view=${JSON.stringify({id:"case",cards,relevance,snapshot:{evidence:[]}})};state.draft=new Map(state.view.cards.map(c=>[c.candidate_id,c.decision]));state.original=new Map(state.draft);`);
  ui.element("candidateFilter").value = "all";
  ui.element("graphView").hidden = true;
  ui.read("renderCandidates()");
  const groups = ui.element("candidateList").children;
  assert.deepEqual(groups.map(g => g.attrs["aria-label"]), ["Similar matches","More to review"]);
  assert.equal(groups[0].children[1].children.length, 2);
  assert.equal(groups[1].children[1].children.length, 2, "both pages stay visible");
  assert.equal(ui.element("reviewProgressText").textContent, "0 / 4 reviewed");
  const bulk = groups[0].children[0].children[1];
  assert.equal(bulk.textContent, "Mark all 2 as me");
  bulk.events.click[0]();
  assert.equal(ui.read('state.draft.get("a")+state.draft.get("b")'), "CONFIRMCONFIRM");
  assert.equal(ui.element("reviewMine").textContent, 2);
  assert.equal(ui.element("reviewProgressText").textContent, "2 / 4 reviewed");
  const chips = ui.element("candidateChips").children;
  assert.deepEqual(chips.map(c => c.children[0].textContent + " " + c.children[1].textContent), ["All 4","Not checked 2","Mine 2","Ruled out 0"]);
  ui.element("candidateList").children[1].children[0].children[0].events.click[0]();
  assert.equal(ui.element("candidateList").children[1].children.length, 1, "review group folds on click");
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
});

test("your own LinkedIn posts stay listed once a profile is confirmed", () => {
  const ui = setup();
  const cards = [
    {candidate_id:"profile",name:"Haikal Satrio",url:"https://id.linkedin.com/in/haikal-satrio-49366b26b",decision:"CONFIRM"},
    {candidate_id:"post",name:"TASK 3",url:"https://www.linkedin.com/posts/haikal-satrio-49366b26b_task-3-activity-1",decision:"PENDING"},
    {candidate_id:"namesake",name:"Haikal Goffar",url:"https://www.linkedin.com/in/haikal-goffar-a48826171",decision:"PENDING"},
  ];
  ui.read(`state.view=${JSON.stringify({id:"case",cards,relevance:{},snapshot:{evidence:[]}})};state.draft=new Map(state.view.cards.map(c=>[c.candidate_id,c.decision]));state.original=new Map(state.draft);`);
  assert.equal(ui.read("shownCards().map(c=>c.candidate_id).join(',')"), "profile,post");
  // Another person's profile still folds away once a different one is yours.
  ui.read('state.draft.set("profile","PENDING");state.draft.set("namesake","CONFIRM")');
  assert.equal(ui.read("shownCards().map(c=>c.candidate_id).join(',')"), "namesake");
  // A page left unchecked is saved as UNSURE, which is an abstention, not a
  // rejection: it stays in its group so it is not lost. Only Not me folds away.
  ui.read('state.view.relevance={post:{level:"likely",owned:true,reasons:["Same account as a page you marked as yours"]}};' +
    'state.view.cards.find(c=>c.candidate_id==="post").decision="UNSURE";' +
    'state.view.cards.find(c=>c.candidate_id==="namesake").decision="UNSURE";' +
    'state.draft.set("profile","CONFIRM");state.draft.set("post","UNSURE");state.draft.set("namesake","UNSURE")');
  assert.equal(ui.read("candidateGroup(state.view.cards.find(c=>c.candidate_id==='post'))"), "likely");
  assert.equal(ui.read("candidateGroup(state.view.cards.find(c=>c.candidate_id==='namesake'))"), "possible");
  ui.read('state.view.cards.find(c=>c.candidate_id==="namesake").decision="REJECT"');
  assert.equal(ui.read("candidateGroup(state.view.cards.find(c=>c.candidate_id==='namesake'))"), "hidden");
});

test("long groups render in batches of sixty", () => {
  const ui = setup();
  const cards = Array.from({length:125}, (_, i) => ({candidate_id:"c"+i,name:"Mira "+i,url:"https://example.org/"+i,decision:"PENDING"}));
  ui.read(`state.view=${JSON.stringify({id:"case",cards,relevance:{},snapshot:{evidence:[]}})};state.draft=new Map(state.view.cards.map(c=>[c.candidate_id,c.decision]));state.original=new Map(state.draft);`);
  ui.element("candidateFilter").value = "all";
  ui.read("renderCandidates()");
  let group = ui.element("candidateList").children[0];
  assert.equal(group.children[1].children.length, 60);
  assert.equal(group.children[2].textContent, "Show 60 more");
  group.children[2].events.click[0]();
  group = ui.element("candidateList").children[0];
  assert.equal(group.children[1].children.length, 120);
});

test("See my results saves unsaved choices before opening the output", async () => {
  const ui = setup();
  const id="aaaaaaaaaaaaaaaaaaaaaaaa", nextId="bbbbbbbbbbbbbbbbbbbbbbbb";
  const saved={id:nextId,title:"Mira",cards:[{candidate_id:"a",name:"Mira Example",url:"https://github.com/mira",decision:"CONFIRM"}],snapshot:{candidates:[],evidence:[],search:{}},graph:{nodes:[],edges:[]},confirmed_graph:{nodes:[],edges:[]},questions:[]};
  ui.responses.set(`/api/cases/${id}/review`,saved);
  ui.responses.set(`/api/cases/${nextId}`,saved);
  ui.responses.set("/api/cases",{cases:[]});
  ui.responses.set(`/api/cases/${nextId}/output`,{output:{profiles:[],confidence:{level:"Low",score:25,basis:[],limitation:"Heuristic"},observed:[],inferred:[],correlations:[],exposures:[]},scenarios_generated:false});
  ui.read(`state.view={...${JSON.stringify(saved)},id:"${id}",cards:[{candidate_id:"a",name:"Mira Example",url:"https://github.com/mira",decision:"PENDING"}]};state.original.set("a","PENDING");state.draft.set("a","CONFIRM");`);
  await ui.element("reviewContinue").events.click[0]();
  assert.equal(ui.read("state.view.id"), nextId);
  assert.ok(ui.requests.indexOf(`/api/cases/${id}/review`) < ui.requests.indexOf(`/api/cases/${nextId}/output`));
  assert.equal(ui.element("inlineReport").hidden, false);
});

test("results show one menu at a time, skip empty menus and offer the next one", () => {
  const ui = setup();
  const sections = ["outSummary","briefStepsBlock","briefFindingsBlock","outScoreParts","postsBlock","outMessages","outMap","factsBlock","outEvidence","technicalDetails"];
  for (const id of sections) ui.element(id).classList = { toggle(name, on) { if (name === "menu-off") this.off = on; } };
  ui.read('state.view = {cards: [], snapshot: {}, facts: [{status:"needs_confirmation"},{status:"counted"}], briefing: {steps:[{text:"a"}]}};');
  ui.element("briefStepsBlock").hidden = true;
  ui.read("renderOutputNav()");
  const tabs = () => ui.element("outputNav").children[0].children.map((item) => item.children[0]);
  assert.deepEqual(tabs().map((t) => t.dataset.menu), ["overview","details","map","why","scams"]);
  assert.equal(tabs()[0].attrs["aria-current"], "page");
  assert.equal(tabs()[1].children.at(-1).textContent, "1");
  const visible = () => sections.filter((id) => !ui.element(id).classList.off);
  assert.deepEqual(visible(), ["outSummary"]);
  assert.equal(ui.element("outputNext").textContent, "Next: Your details →");
  ui.element("outputNext").events.click[0]();
  assert.deepEqual(visible(), ["factsBlock","outEvidence"]);
  ui.element("outputNext").events.click[0]();
  assert.deepEqual(visible(), ["outMap"]);
  ui.element("outputNext").events.click[0]();
  assert.deepEqual(visible(), ["briefFindingsBlock","outScoreParts","postsBlock","technicalDetails"]);
  tabs().at(-1).events.click[0]();
  assert.deepEqual(visible(), ["outMessages"]);
  assert.equal(ui.element("outputNext").hidden, true);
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

test("progress separates elapsed time, stage and server availability", () => {
  const ui = setup();
  ui.read('state.job = {started:1000, lastReply:62000, stage:"reading saved pages"}; updateJobProgress(64000)');
  assert.equal(ui.element("jobStatus").textContent, "Reading saved pages");
  assert.equal(ui.element("jobElapsed").textContent, "01:03 elapsed · Server responding");
  ui.read("updateJobProgress(68000)");
  assert.equal(ui.element("jobStatus").textContent, "Waiting for the server…");
  assert.match(ui.element("jobElapsed").textContent, /Last response 00:06 ago/);
  ui.read("state.job.retrying=true; updateJobProgress(71000)");
  assert.match(ui.element("jobStatus").textContent, /Retrying/);
  ui.read("state.job.retrying=false; state.job.lastReply=72000; updateJobProgress(72000)");
  assert.equal(ui.element("jobStatus").textContent, "Reading saved pages");
  ui.element("cancelJob").disabled = true;
  ui.read("updateJobProgress(72000)");
  assert.match(ui.element("jobStatus").textContent, /Stopping/);
});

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
  assert.equal(ui.element("scenarioStart").hidden, false);
  await ui.element("generateScenarios").events.click[0]();
  assert.equal(ui.element("briefMessagesBlock").hidden, false);
  assert.equal(ui.element("scenarios").hidden, false);
  assert.equal(ui.element("generatedScenarios").hidden, false);
  assert.equal(ui.element("scenarioStart").hidden, true);
  assert.deepEqual(ui.requests, ["/api/bootstrap", "/api/cases/"+id+"/output", "/api/cases/"+id+"/scenarios"]);
});

test("a local model writes scam examples only when asked, after scenarios exist", async () => {
  const ui = setup();
  const payload = {output:{profiles:[],confidence:{level:"Low",score:0},observed:[],inferred:[],exposures:[]},scenarios_generated:true,scenarios:[]};
  ui.responses.set("/api/cases/case-a/output", payload);
  ui.responses.set("/api/cases/case-a/narratives", {narratives:{recruiter:{summary:"A fake recruiter"}}, model:"local-test", written:1});
  ui.read(`state.view = {id:"case-a", cards:[], snapshot:{}, report:{identity_states:{}, scenarios:[]},
    briefing:{headline:"Overview", messages:[{id:"recruiter", title:"Fake recruiter", possible:true}, {id:"bank", title:"Bank call", possible:false}]}};`);
  await ui.read("showInlineReport(true)");
  assert.equal(ui.element("writeExamples").hidden, false);
  assert.ok(!ui.requests.includes("/api/cases/case-a/narratives"));
  await ui.element("writeExamples").events.click[0]();
  assert.ok(ui.requests.includes("/api/cases/case-a/narratives"));
  assert.equal(ui.read('state.view.briefing.messages[0].narrative.summary'), "A fake recruiter");
  assert.equal(ui.read('state.view.briefing.messages[1].narrative'), undefined);
  assert.equal(ui.element("writeExamples").hidden, true);
  assert.match(ui.element("generatedScenarios").children[0].textContent, /local-test/);
});

test("the full report link stays plain, and stale scenarios can be updated", async () => {
  const ui = setup();
  const payload = {output:{profiles:[],confidence:{level:"Low",score:0},observed:[],inferred:[],exposures:[]},scenarios:[{title:"Old"}]};
  ui.responses.set("/api/cases/case-a/output", {...payload, scenarios_generated:true, scenarios_stale:true});
  ui.responses.set("/api/cases/case-a/scenarios", {...payload, scenarios_generated:true, scenarios_stale:false});
  ui.read(`state.view = {id:"case-a", cards:[], snapshot:{}, report:{identity_states:{}, scenarios:[]}, briefing:{}};`);
  await ui.read("showInlineReport(true)");
  assert.equal(ui.element("scenarioStart").hidden, false);
  assert.equal(ui.element("generateScenarios").textContent, "Update scenarios");
  assert.equal(ui.element("fullReportLink").href, "/api/cases/case-a/report");
  await ui.element("generateScenarios").events.click[0]();
  assert.equal(ui.element("scenarioStart").hidden, true);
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
test("a saved review keeps unchecked pages listed and only Not me folds away", async () => {
  const ui = setup();
  const id="aaaaaaaaaaaaaaaaaaaaaaaa", nextId="bbbbbbbbbbbbbbbbbbbbbbbb";
  const cards=[{candidate_id:"a",name:"Mira Example",url:"https://www.instagram.com/mira",decision:"PENDING"},{candidate_id:"b",name:"Mira B",url:"https://example.org/b",decision:"PENDING"},{candidate_id:"c",name:"Mira C",url:"https://example.org/c",decision:"PENDING"}];
  const saved={id:nextId,title:"Mira",cards:[{...cards[0],decision:"CONFIRM"},{...cards[1],decision:"UNSURE"},{...cards[2],decision:"REJECT"}],relevance:{},snapshot:{candidates:[],evidence:[],search:{}},graph:{nodes:[],edges:[]},confirmed_graph:{nodes:[],edges:[]},questions:[]};
  ui.responses.set(`/api/cases/${id}/review`,saved);
  ui.responses.set(`/api/cases/${nextId}`,saved);
  ui.responses.set("/api/cases",{cases:[]});
  ui.read(`state.view=${JSON.stringify({id,title:"Mira",cards,relevance:{},snapshot:{candidates:[],evidence:[],search:{}},graph:{nodes:[],edges:[]},confirmed_graph:{nodes:[],edges:[]}})};state.draft=new Map(state.view.cards.map(c=>[c.candidate_id,c.decision]));state.original=new Map(state.draft);state.draft.set("a","CONFIRM");state.draft.set("c","REJECT");`);
  ui.read(`const realFetch=fetch; fetch=(url,options)=>{ if(url.endsWith("/review")) globalThis.reviewBody=options.body; return realFetch(url,options); };`);
  await ui.read("saveCollection()");
  const body = JSON.parse(ui.read("globalThis.reviewBody"));
  assert.deepEqual(body.decisions.map((d)=>d.decision), ["CONFIRM","UNSURE","REJECT"]);
  ui.element("candidateFilter").value = "all";
  ui.read("renderCandidates()");
  const groups = ui.element("candidateList").children;
  // The page saved as UNSURE was never answered, so it stays in More to review; only
  // the page marked Not me folds away.
  assert.deepEqual(groups.map(g => g.attrs["aria-label"]), ["More to review","Ruled out"]);
  assert.equal(groups[0].children[1].children.length, 2, "the unchecked page stays listed");
  assert.equal(groups[1].children.length, 1, "Not me starts folded");
  assert.match(groups[1].children[0].children[0].children[1].children[1].textContent, /\(1\)/);
  const chips = ui.element("candidateChips").children;
  assert.deepEqual(chips.map(c => c.children[0].textContent + " " + c.children[1].textContent), ["All 3","Not checked 1","Mine 1","Ruled out 1"]);
});

test("a saved search keeps its later matches, such as TikTok and campus pages", () => {
  const ui = setup();
  const cards = [
    {candidate_id:"me",name:"Nadia",url:"https://www.instagram.com/nadia/",decision:"CONFIRM"},
    {candidate_id:"tt",name:"@nadia",url:"https://www.tiktok.com/@nadia",decision:"UNSURE"},
    {candidate_id:"binus",name:"Nadia - BINUS",url:"https://socs.binus.ac.id/cyber-security/binus-people/nadia-nadia/",decision:"UNSURE"},
    {candidate_id:"no",name:"Nadia Bakery",url:"https://other.example/",decision:"REJECT"},
  ];
  const relevance = {me:{level:"likely"},tt:{level:"possible"},binus:{level:"likely"},no:{level:"unlikely"}};
  ui.read(`state.view=${JSON.stringify({id:"case",cards,relevance,snapshot:{evidence:[]}})};state.draft=new Map(state.view.cards.map(c=>[c.candidate_id,c.decision]));state.original=new Map(state.draft);`);
  ui.element("candidateFilter").value = "all";
  ui.read("renderCandidates()");
  const groups = ui.element("candidateList").children;
  assert.deepEqual(groups.map(g => g.attrs["aria-label"]), ["Similar matches","More to review","Ruled out"]);
  assert.equal(groups[0].children[1].children.length, 2, "the confirmed page and the campus page are shown");
  assert.equal(groups[1].children[1].children.length, 1, "the TikTok page is shown");
  assert.equal(groups[2].children.length, 1, "Not me stays folded");
  // A page marked Not me is still reachable from its chip.
  ui.read(`$("candidateFilter").value="hidden";renderCandidates();`);
  assert.equal(ui.element("candidateList").children[0].attrs["aria-label"], "Ruled out");
});

test("Deep Search beside See my results saves the choices first, and results stay open while it runs", async () => {
  const ui = setup();
  const id="aaaaaaaaaaaaaaaaaaaaaaaa", nextId="bbbbbbbbbbbbbbbbbbbbbbbb";
  const saved={id:nextId,title:"Mira",cards:[{candidate_id:"a",name:"Mira Example",url:"https://github.com/mira",decision:"CONFIRM"}],relevance:{},snapshot:{candidates:[],evidence:[],search:{}},graph:{nodes:[],edges:[]},confirmed_graph:{nodes:[],edges:[]},questions:[],deeper_clues:{a:{name:"Mira Example",username:"mira",platform:"github"}}};
  ui.responses.set(`/api/cases/${id}/review`,saved);
  ui.responses.set(`/api/cases/${nextId}`,saved);
  ui.responses.set("/api/cases",{cases:[]});
  ui.responses.set(`/api/cases/${nextId}/output`,{output:{profiles:[],confidence:{level:"Low",score:25,basis:[],limitation:""},observed:[],inferred:[],correlations:[],exposures:[]},scenarios_generated:false});
  ui.read(`state.view={...${JSON.stringify(saved)},id:"${id}",cards:[{candidate_id:"a",name:"Mira Example",url:"https://github.com/mira",decision:"PENDING"}]};state.original.set("a","PENDING");state.draft.set("a","CONFIRM");`);
  await ui.element("reviewDeep").events.click[0]();
  assert.equal(ui.read("state.view.id"), nextId);
  assert.equal(ui.element("deeperDialog").open, true);
  assert.equal(ui.read("state.pending.deepen.candidateIds.join(',')"), "a");
  assert.equal(ui.element("deeperReason").required, false);
  // A search is running: the saved pages' results can still be read.
  ui.read(`state.job={id:"job1"};updateDraftBar();`);
  assert.equal(ui.element("reviewDeep").disabled, true);
  assert.equal(ui.element("reviewContinue").disabled, false);
  await ui.element("reviewContinue").events.click[0]();
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(ui.element("inlineReport").hidden, false);
  assert.equal(ui.requests.filter((u) => u.endsWith("/review")).length, 1);
});

test("the overview shows a short profile with each account's own icon", () => {
  const ui = setup();
  ui.read(`state.view=${JSON.stringify({id:"case",title:"mira",cards:[
    {candidate_id:"a",name:"Mira Example",url:"https://www.instagram.com/mira.example/",decision:"CONFIRM"},
    {candidate_id:"b",name:"Mira",url:"https://github.com/miraex",decision:"CONFIRM"},
    {candidate_id:"c",name:"A post",url:"https://www.instagram.com/p/X1/",decision:"CONFIRM"},
    {candidate_id:"d",name:"Someone Else",url:"https://other.example/",decision:"UNSURE"}],
    profile:{occupations:[{role:"Data student"}],education:[{organization:"Orbit University"}],employment:[]},
    deeper_clues:{a:{username:"mira.example",platform:"instagram"},b:{username:"miraex",platform:"github"}},
    facts:[{category:"location",value:"Bandung",status:"counted"},{category:"location",value:"Orbit University",status:"counted"},{category:"hobby",value:"Climbing",status:"counted"},{category:"hobby",value:"Chess",status:"not_mine"},{category:"email",value:"x@example.org",status:"needs_confirmation"},{category:"education",value:"orbit university",status:"counted"},{category:"personal_relationship",value:"Asher",status:"counted"},{category:"personal_relationship",value:"@rudys",status:"counted"}],
    briefing:{steps:[]},snapshot:{}})};`);
  ui.read("renderOverviewCards()");
  const card = ui.element("outOverviewCards").children[0];
  const [head, rows] = card.children;
  assert.equal(head.children[1].textContent, "Mira Example");
  assert.equal(head.children[2].textContent, "Data student at Orbit University, based in Bandung.");
  const text = rows.children.map((r) => r.children[0].textContent + ": " + (r.children[1].textContent || r.children[1].children.map((c) => c.children?.[1]?.textContent || c.textContent).join(" | ")));
  assert.deepEqual(text, ["Work: Data student","Study: Orbit University","Lives in: Bandung","Hobbies: Climbing","People: Asher, @rudys","Accounts: @mira.example | @miraex | + 1 post or page that mentions you"]);
  const icon = rows.children.at(-1).children[1].children[0].children[0];
  assert.equal(icon.className, "glance-icon instagram");
});

test("plan comparison marks only the supported account link and rejects ambiguous matches", () => {
  const ui = setup();
  ui.read(`
    const shared = {id:"f", kind:"fact", type:"role", label:"Intern", accounts:["account:a","account:b"], evidence_ids:["ea","eb"]};
    const graph = {nodes:[shared],edges:[{from:"account:a",to:"f"},{from:"account:b",to:"f"}]};
    const action = {value:"Intern",category:"role",candidate_id:"a",evidence_ids:["ea"]};
    const project = (...actions) => projectedLinks(graph, {actions});
  `);
  assert.equal(ui.read('project(action).get("f").size'), 1);
  assert.equal(ui.read('project(action).get("f").has("account:b")'), false);
  assert.equal(ui.read('project(action,{...action,candidate_id:"z"})'), null);
  assert.equal(ui.read('project({...action,evidence_ids:["missing"]})'), null);
  assert.equal(ui.read('project({...action,category:"username"})'), null);
  assert.equal(ui.read('graph.nodes.push({...shared,id:"f2"});project(action)'), null);
});

test("details combine source search with category and status filters", () => {
  const ui = setup();
  ui.read(`state.view={facts:[
    {category:"public_event",label:"Event",value:"Meetup",status:"counted",places:[{url:"https://example.com/events"}]},
    {category:"role",label:"Role",value:"Intern",status:"counted",places:[{url:"https://example.com/team"}]},
    {category:"role",label:"Role",value:"Student",status:"stale"}
  ]};state.factCategory="Work & study";renderFacts()`);
  ui.element("factQuery").value = "example.com/team";
  ui.read("renderFacts()");
  assert.equal(ui.element("factRest").children.length,1);
  ui.read('state.factFilter="held";renderFacts()');
  assert.equal(ui.element("factEmpty").hidden, false);
  ui.element("factQuery").value = "";
  ui.read("renderFacts()");
  assert.equal(ui.element("factRest").children.length,1);
});

test("saved plan actions and additional advice are shown separately", () => {
  const ui = setup();
  ui.read(`state.view={cards:[],report:{},briefing:{headline:"Exposure",steps:[
    {text:"Extra",additional:true},{text:"Plan"}
  ]}};renderBriefing()`);
  assert.equal(ui.element("extraSteps").children.length,1);
  assert.equal(ui.element("briefSteps").children.length,1);
  assert.equal(ui.read("outputBadges().fix.n"),1);
});

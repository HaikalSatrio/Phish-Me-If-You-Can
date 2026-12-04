const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function setup() {
  const elements = new Map();
  const requests = [];
  const sceneEvents = [];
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
    document: { getElementById: element, querySelectorAll: () => [] },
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
      return new Promise(() => {});
    },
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

test("report renders inline and returns to source review without a new tab", () => {
  const ui = setup();
  ui.read(
    'state.view = {id: "aaaaaaaaaaaaaaaaaaaaaaaa"}; showInlineReport(true);',
  );
  assert.equal(ui.element("inlineReport").hidden, false);
  assert.equal(ui.element("caseWorkbench").hidden, true);
  assert.equal(
    ui.element("reportFrame").attrs.src,
    "/api/cases/aaaaaaaaaaaaaaaaaaaaaaaa/report?embedded=1",
  );
  assert.equal(ui.element("openReport").textContent, "Review sources");
  for (const fn of ui.element("openReport").events.click)
    fn({ preventDefault() {} });
  assert.equal(ui.element("inlineReport").hidden, true);
  assert.equal(ui.element("caseWorkbench").hidden, false);
  assert.deepEqual(ui.requests, ["/api/bootstrap"]);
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

// yaml-gen Studio: a form for m.yaml, with the file itself always in view.
//
// `cfg` is the parsed m.yaml and the only state that matters. Every control
// edits it in place and calls changed(), which saves a draft, records an undo
// step, revalidates on the server and redraws the YAML pane.
"use strict";

// ─── Constants ──────────────────────────────────────────────────────────────

const STEPS = [["start", "Start"], ["project", "Project"], ["features", "Features"], ["models", "Models"], ["review", "Review"], ["generate", "Generate"]];
const FRAMEWORKS = [
  ["fiber", "Fiber v3", "Express-style, built on fasthttp."],
  ["gin", "Gin", "The most widely used Go web framework."],
  ["chi", "Chi", "A light router on plain net/http."],
];
const CATS = {
  Access: ["authentication", "rbac", "session", "middleware"],
  Realtime: ["websocket", "sse", "chat", "notifications", "fcm"],
  Data: ["database", "redis", "storage", "imap", "email", "i18n"],
  Operations: ["queue", "cron", "webhooks", "observability", "security", "deployment", "ci", "swagger"],
  Business: ["payment"],
  Web: ["seo", "template_engine", "static_files", "features"],
};
// What a preset switches on. Options inside those features that rely on
// something left off are turned off by settle().
const PRESETS = {
  "API only": { desc: "Sign-in, roles and OpenAPI docs.", on: ["authentication", "rbac", "swagger"] },
  "SaaS starter": { desc: "Accounts, roles, email, jobs, payments and web pages.", on: ["authentication", "rbac", "session", "redis", "storage", "email", "queue", "payment", "swagger", "seo", "template_engine", "static_files", "observability"] },
  "Realtime app": { desc: "WebSocket, SSE, chat and notifications.", on: ["authentication", "rbac", "websocket", "sse", "chat", "notifications", "redis"] },
  "Everything": { desc: "Every feature on.", on: null },
};
const STRUCTURAL = ["share"]; // project layout, not a feature: presets leave it alone
const TYPES = ["string", "*string", "int", "int64", "*int64", "float64", "bool", "time.Time", "*time.Time", "[]string", "[]int64", "jsonb", "uuid"];
const MODEL_TPL = {
  "Blank": ["ID"],
  "Blog post": ["ID", "Title:string", "Slug:string:u", "Content:string", "Published:bool", "PublishedAt:*time.Time"],
  "Product": ["ID", "Name:string", "Sku:string:u", "Price:float64", "Stock:int", "Active:bool"],
  "Customer": ["ID", "Name:string", "Email:string:u", "Phone:*string"],
};
// The smallest useful file. Every other section can be added from the Features step.
const BLANK = `project:
  module: github.com/you/app
  dir: backend
  framework: fiber
  user_model_name: User
server:
  port: 8080
database:
  driver: postgres
  url_env: DATABASE_URL
models:
  - name: User
    table_name: users
    timestamps: true
    fields:
      - {name: ID, type: int64, primary: true, auto_increment: true, json: id}
      - {name: Fullname, type: string, not_null: true, json: fullname}
`;
const DRAFT = "yamlgen.draft";

// ─── State ──────────────────────────────────────────────────────────────────

let cfg = null, step = "start", stepsSeen = new Set(["start"]);
let mods = {}, secs = {}, sch = {};         // module info, sections and options from the server
let issues = { errors: [], warnings: [] };
let cur = 0, cat = "All", q = "";           // selected model, feature filters
let session = null, sel = "";               // last generation, file being previewed
let focus = null;                           // what the YAML pane shows (see paneView)
let wholeFile = false, editing = false, closeDrawer = null;
let past = [], future = [], last = "";      // undo history, as YAML text
const jsonTouched = new WeakSet();          // fields whose JSON name the user typed

// ─── Helpers ────────────────────────────────────────────────────────────────

const $ = s => document.querySelector(s);
const isObj = v => !!v && typeof v === "object" && !Array.isArray(v);
const snake = s => s.replace(/([a-z0-9])([A-Z])/g, "$1_$2").toLowerCase();
const plural = (n, w) => `${n} ${w}${n === 1 ? "" : "s"}`;
const base = p => p.slice(p.lastIndexOf(".") + 1), parent = p => p.slice(0, p.lastIndexOf("."));
const toYaml = v => jsyaml.dump(v, { lineWidth: -1, noRefs: true });
const dump = () => toYaml(cfg);
const idx = () => STEPS.findIndex(s => s[0] === step);
// nested_relations nests inside itself without limit: every level has the options of the first.
const schKey = p => p.replace(/(\.nested_relations\[\])+/g, ".nested_relations[]");
// A section missing from the file is simply off. Switching it on adds it.
const isOn = k => isObj(cfg[k]) && !!cfg[k].enabled;
const setOn = (k, on) => { if (isObj(cfg[k])) cfg[k].enabled = on; else if (on) {
  cfg[k] = { ...starter(k), enabled: true };
  if (k === "authentication" && cfg.middleware == null) { // sign-in needs api_auth to issue tokens
    cfg.middleware = starter("middleware");
    const user = cfg.models.find(m => m.name === cfg.project.user_model_name), have = ((user && user.fields) || []).map(f => snake(f.name || ""));
    for (const s of ["web_auth", "api_auth"]) if (isObj(cfg.middleware[s])) cfg.middleware[s].claims = (cfg.middleware[s].claims || []).filter(c => have.includes(c.name));
  }
} };
// starter copies a section's settings from the bundled example, so that a feature added
// to a small file starts from values that work instead of a list of missing options.
let sample = {};
const starter = k => isObj(sample[k]) ? JSON.parse(JSON.stringify(sample[k])) : {};
const title = k => (secs[k] && secs[k].title) || lab(k);

const store = {
  get(k) { try { return localStorage.getItem(k) } catch { return null } },
  set(k, v) { try { localStorage.setItem(k, v) } catch { /* private mode or full */ } },
  del(k) { try { localStorage.removeItem(k) } catch { /* same */ } },
};

function lab(k) {
  const t = k.replace(/_env$/, "").replace(/_/g, " ");
  return t.charAt(0).toUpperCase() + t.slice(1) + (k.endsWith("_env") ? " (env var)" : "");
}

// h("button", {class: "btn", onclick: fn}, "Save", child, null)
function h(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, "");
    else if (v !== false && v != null) e.setAttribute(k, v);
  }
  for (const c of kids.flat(Infinity)) if (c != null) e.append(c.nodeType ? c : document.createTextNode(c));
  return e;
}

function api(url, o = {}) {
  const key = store.get("apiKey");
  return fetch(url, { ...o, headers: { ...o.headers, ...(key ? { "X-API-Key": key } : {}) } });
}

function download(blob, name) {
  const url = URL.createObjectURL(blob);
  h("a", { href: url, download: name }).click();
  setTimeout(() => URL.revokeObjectURL && URL.revokeObjectURL(url), 10000);
}

let toastTimer;
function toast(text, action, run) {
  const hide = () => $("#toast").replaceChildren();
  $("#toast").replaceChildren(h("div", {}, h("span", {}, text), action ? h("button", { class: "lnk", onclick: () => { hide(); run() } }, action) : null));
  clearTimeout(toastTimer);
  toastTimer = setTimeout(hide, 7000);
}

function copyBtn(text) {
  const b = h("button", { class: "ib", onclick: async () => {
    try { await navigator.clipboard.writeText(text()); b.textContent = "Copied" } catch { b.textContent = "Copy blocked" }
    setTimeout(() => b.textContent = "Copy", 1500);
  } }, "Copy");
  return b;
}

// ─── Config changes, history and validation ─────────────────────────────────

function adopt(text) {
  const c = jsyaml.load(text);
  if (!isObj(c)) throw new Error("this is not an m.yaml: expected sections like project: and models:");
  if (!isObj(c.project)) c.project = {};
  if (!Array.isArray(c.models)) c.models = [];
  cfg = c;
}

function load(text) {
  adopt(text);
  cur = 0; session = null; focus = null; past = []; future = []; last = dump();
  changed();
}

let saveTimer, validateTimer, paneTimer;
function changed() {
  clearTimeout(validateTimer); validateTimer = setTimeout(validate, 350);
  clearTimeout(saveTimer); saveTimer = setTimeout(commit, 400);
  clearTimeout(paneTimer); paneTimer = setTimeout(paintPane, 60);
  $("#proj").textContent = (cfg && cfg.project.module) || "";
}

// commit records the current file as one undo step and saves the draft.
function commit() {
  clearTimeout(saveTimer);
  if (!cfg) return;
  const now = dump();
  if (last && now !== last) { past.push(last); if (past.length > 100) past.shift(); future = [] }
  last = now;
  store.set(DRAFT, now);
  paintPaneHead();
}

function travel(from, to) {
  commit();
  if (!from.length) return;
  to.push(last);
  last = from.pop();
  adopt(last);
  if (closeDrawer) closeDrawer();
  changed(); render();
}
const undo = () => travel(past, future), redo = () => travel(future, past);

function setStatus(cls, text) { const s = $("#status"); s.className = "status " + cls; s.textContent = text }

let validateSeq = 0;
async function validate() {
  if (!cfg) return;
  const seq = ++validateSeq;
  try {
    const r = await api("/api/validate", { method: "POST", body: JSON.stringify({ yaml: dump() }) });
    if (r.status === 401) return setStatus("er", "API key needed");
    const j = await r.json();
    if (seq !== validateSeq) return; // a newer check is on its way
    issues = { errors: j.errors || [], warnings: j.warnings || [] };
    const e = issues.errors.length, w = issues.warnings.length;
    setStatus(e ? "er" : w ? "wn" : "ok", e ? plural(e, "problem") : w ? `Valid, ${plural(w, "warning")}` : "Valid");
    paintIssues(); rail();
  } catch { if (seq === validateSeq) setStatus("er", "Server unreachable") }
}

function stepOf(issue) {
  const p = issue.path || "";
  if (p.startsWith("project")) return "project";
  const root = p.split(/[.[]/)[0];
  return root === "models" || cfg.models.some(m => m.name === root) ? "models" : "features";
}

// ─── One-click fixes ────────────────────────────────────────────────────────

// find returns {obj, key} for an issue path such as "websocket.hub.pools[admins].role".
function find(path) {
  let obj = cfg, key = null;
  for (const [, name, item] of path.matchAll(/([^.[\]]+)|\[([^\]]+)\]/g)) {
    if (key !== null) obj = obj[key];
    if (!obj || typeof obj !== "object") return null;
    key = name ?? (Array.isArray(obj) ? obj.findIndex((x, i) => isObj(x) ? [x.name, x.field, x.code].includes(item) || String(i) === item : x === item) : item);
    if (!(key in obj)) return null;
  }
  return key === null ? null : { obj, key };
}

// fixesFor reads the feature a message asks for and offers both ways out:
// turn that feature on, or turn off the option that needs it.
function fixesFor(issue) {
  const m = /requires (?:root )?(\w+)\.enabled=true/.exec(issue.message) || /\b(\w+)\.enabled is false/.exec(issue.message);
  let dep = m && m[1];
  if (!dep && /rbac role|valid role/.test(issue.message)) dep = "rbac";
  if (/is not a field of the user model/.test(issue.message)) {
    const c = find(issue.path), user = cfg.models.find(m => m.name === cfg.project.user_model_name);
    return c && user ? { on: { label: `Add ${lab(c.obj[c.key].name)} to ${user.name}`, run: () => user.fields.push({ name: c.obj[c.key].name.replace(/(^|_)(.)/g, (_, __, x) => x.toUpperCase()), type: c.obj[c.key].type || "string", json: c.obj[c.key].name }) },
      off: { label: "Remove the claim", run: () => c.obj.splice(c.key, 1) } } : {};
  }
  if (!dep || isOn(dep) || !featureKeys().includes(dep)) return {};
  const out = { on: { label: "Turn on " + title(dep), run: () => setOn(dep, true) } };
  const at = find(issue.path || "");
  if (at) {
    const v = at.obj[at.key];
    if (isObj(v) && v.enabled === true) out.off = { label: "Turn off " + (issue.path === at.key ? title(at.key) : lab(String(at.key))), run: () => { v.enabled = false } };
    else if (isObj(v) && v.file_upload) out.off = { label: `Remove ${v.field}`, run: () => at.obj.splice(at.obj.indexOf(v), 1) };
    else if (v === "file") out.off = { label: `Use a URL for ${at.key}`, run: () => { at.obj[at.key] = "string" } };
    else if (v === true) out.off = { label: "Turn off " + lab(at.key), run: () => { at.obj[at.key] = false } };
  }
  return out;
}

// settle turns off every option whose requirement is off, until the server has
// nothing left to say about it. Returns how many options it changed.
async function settle() {
  let n = 0;
  for (let round = 0; round < 5; round++) {
    await validate();
    const offs = [...issues.errors, ...issues.warnings].map(i => fixesFor(i).off).filter(Boolean);
    if (!offs.length) break;
    offs.forEach(f => f.run());
    n += offs.length;
  }
  return n;
}

async function applyPreset(name) {
  const { on } = PRESETS[name];
  featureKeys().filter(k => !STRUCTURAL.includes(k)).forEach(k => setOn(k, on === null || on.includes(k)));
  focus = null;
  render(); changed();
  const n = await settle();
  commit(); paintPane(); render();
  toast(`${name} applied.` + (n ? ` ${plural(n, "option")} that needed other features turned off.` : ""), "Undo", undo);
}

// ─── Shell ──────────────────────────────────────────────────────────────────

function rail() {
  $("#rail").replaceChildren(...STEPS.map(([id, name], i) => {
    const bad = stepsSeen.has(id) && issues.errors.some(e => stepOf(e) === id);
    const done = stepsSeen.has(id) && i < idx() && !bad;
    return h("button", { class: "st" + (id === step ? " on" : "") + (done ? " done" : "") + (bad ? " bad" : ""), disabled: !cfg && i > 0, "aria-current": id === step ? "step" : null, onclick: () => go(id) },
      h("i", {}, bad ? "!" : done ? "✓" : i + 1), h("span", {}, name));
  }));
}

function go(s) {
  step = s; stepsSeen.add(s); focus = null;
  render(); paintPane();
  window.scrollTo(0, 0);
}

// render redraws the current step and puts keyboard focus back where it was:
// controls that trigger a redraw carry a stable data-k.
function render() {
  if (!cfg && step !== "start") step = "start";
  const k = document.activeElement && document.activeElement.dataset.k;
  rail();
  const m = $("#main");
  m.replaceChildren();
  ({ start: pStart, project: pProject, features: pFeatures, models: pModels, review: pReview, generate: pGenerate })[step](m);
  $("#proj").textContent = (cfg && cfg.project.module) || "";
  $("#app").classList.toggle("nopane", !cfg || step === "start" || step === "generate");
  if (k) { const e = [...m.querySelectorAll("[data-k]")].find(x => x.dataset.k === k); if (e) e.focus({ preventScroll: true }) }
}

function frame(m, heading, sub, body, hint) {
  const i = idx(), next = STEPS[i + 1];
  m.append(h("div", { class: "page" }, h("h1", {}, heading), h("p", { class: "sub" }, sub), body),
    h("div", { class: "foot" }, h("button", { class: "btn", onclick: () => go(STEPS[i - 1][0]) }, "Back"), h("span", { class: "sub" }, hint || ""),
      next ? h("button", { class: "btn p", onclick: () => go(next[0]) }, "Continue to " + next[1].toLowerCase()) : h("span")));
}

// ─── Live YAML pane ─────────────────────────────────────────────────────────

// paneView decides which part of the file matters right now.
function paneView() {
  if (wholeFile || step === "review") return { name: "m.yaml", text: dump(), path: null };
  if (focus && focus in cfg) return { name: focus, text: toYaml({ [focus]: cfg[focus] }), path: [focus] };
  if (step === "project") return { name: "project", text: toYaml({ project: cfg.project }), path: ["project"] };
  if (step === "models" && cfg.models[cur]) return { name: `models, ${cfg.models[cur].name || "unnamed"}`, text: toYaml(cfg.models[cur]), path: ["models", cur] };
  return { name: "m.yaml, outline", text: outline(), path: null };
}

// outline shows every switch with its section folded.
function outline() {
  return Object.entries(cfg).map(([k, v]) => {
    const on = isObj(v) && "enabled" in v;
    const n = toYaml(v).split("\n").length - 1 - (on ? 1 : 0);
    return `${k}:\n${on ? `  enabled: ${v.enabled}\n` : ""}${n > 0 ? `  # ${plural(n, "more line")}\n` : ""}`;
  }).join("");
}

function colour(line) {
  const s = h("span", { class: "l" });
  const m = /^(\s*(?:- )?)([\w.\/*{}-]+|'[^']*'|"[^"]*")(:)(\s.*|)$/.exec(line);
  if (/^\s*#/.test(line)) s.append(h("span", { class: "c" }, line));
  else if (m) s.append(m[1], h("span", { class: "k" }, m[2]), m[3], /^ (true|false|null|-?[\d.]+)$/.test(m[4]) ? h("span", { class: "b" }, m[4]) : m[4]);
  else s.append(line || " ");
  return s;
}

let shown = { name: "", lines: [] };
function paintPane() {
  if (!cfg || step === "start" || step === "generate" || editing) return;
  const v = paneView(), lines = v.text.replace(/\n$/, "").split("\n");
  let pre = $("#yaml");
  if (!pre) {
    pre = h("pre", { id: "yaml", tabindex: "0", "aria-label": "YAML" });
    $("#pane").replaceChildren(h("div", { class: "ph" }), pre);
    shown = { name: "", lines: [] };
  }
  paintPaneHead();
  const old = shown.lines, same = shown.name === v.name;
  if (same && old.length === lines.length && old.every((l, i) => l === lines[i])) return;
  // everything between the common start and the common end is what changed
  let a = 0, b = 0;
  if (same) {
    while (a < lines.length && a < old.length && lines[a] === old[a]) a++;
    while (b < lines.length - a && b < old.length - a && lines[lines.length - 1 - b] === old[old.length - 1 - b]) b++;
  }
  const spans = lines.map((l, i) => { const s = colour(l); if (same && i >= a && i < lines.length - b && l !== old[i]) s.classList.add("new"); return s });
  const top = same ? pre.scrollTop : 0;
  pre.replaceChildren(...spans);
  pre.scrollTop = top;
  const first = same && (spans[a] || spans[spans.length - 1]);
  if (first && (first.offsetTop < top + pre.offsetTop || first.offsetTop > top + pre.offsetTop + pre.clientHeight - 60)) pre.scrollTop = first.offsetTop - pre.offsetTop - pre.clientHeight / 3;
  shown = { name: v.name, lines };
}

function paintPaneHead() {
  const head = $("#pane .ph");
  if (!head || !cfg || editing) return;
  const v = paneView();
  head.replaceChildren(...[h("span", { class: "where", title: v.name }, v.name),
    h("button", { class: "ib", disabled: !past.length, onclick: undo }, "Undo"),
    h("button", { class: "ib", disabled: !future.length, onclick: redo }, "Redo"),
    step === "review" ? null : h("button", { class: "ib", "aria-pressed": String(wholeFile), onclick: () => { wholeFile = !wholeFile; paintPane() } }, wholeFile ? "This step" : "Whole file"),
    h("button", { class: "ib", onclick: editPane }, "Edit")].filter(Boolean));
}

function editPane() {
  commit();
  const v = paneView(), whole = !v.path, ta = h("textarea", { "aria-label": "Edit " + (whole ? "m.yaml" : v.name), spellcheck: "false" });
  ta.value = whole ? dump() : v.text;
  const msg = h("span", { class: "err", role: "alert" });
  const done = () => { editing = false; $("#pane").replaceChildren(); paintPane() };
  const apply = () => {
    try {
      if (whole) adopt(ta.value);
      else {
        const c = jsyaml.load(ta.value);
        if (v.path[0] === "models") {
          if (!isObj(c)) throw new Error("a model must be a set of keys");
          cfg.models[v.path[1]] = c;
        } else {
          if (!isObj(c) || !(v.path[0] in c)) throw new Error(`keep the top-level ${v.path[0]}: key`);
          Object.assign(cfg, c);
        }
      }
    } catch (e) { msg.textContent = e.mark ? `Line ${e.mark.line + 1}: ${e.reason}` : e.message; return }
    done();
    if (closeDrawer) closeDrawer();
    changed(); commit(); render();
  };
  editing = true;
  $("#pane").replaceChildren(h("div", { class: "ph" }, h("span", { class: "where" }, "Editing " + (whole ? "m.yaml" : v.name))), ta,
    h("div", { class: "pf" }, msg, h("button", { class: "btn sm", style: "margin-left:auto", onclick: done }, "Cancel"), h("button", { class: "btn p sm", onclick: apply }, "Apply")));
  ta.focus(); ta.setSelectionRange(0, 0); ta.scrollTop = 0;
}

// ─── Settings editor (driven by /api/schema) ────────────────────────────────

async function loadSchema() {
  const r = await api("/api/schema");
  if (!r.ok) return;
  for (const s of (await r.json()).sections) { secs[s.name] = s; s.options.forEach(o => sch[o.path] = o) }
  const e = await api("/api/example");
  if (e.ok) try { sample = jsyaml.load(await e.text()) || {} } catch { /* features then start empty */ }
}

function blank(v) {
  if (Array.isArray(v)) return [];
  if (isObj(v)) return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, blank(x)]));
  return typeof v === "boolean" ? false : typeof v === "number" ? 0 : "";
}
function defaultFor(o) {
  if (o.type === "bool") return o.default === "true";
  if (o.type === "integer" || o.type === "number") return o.default !== "" && !isNaN(o.default) ? Number(o.default) : 0;
  return ({ "list": () => [], "list of objects": () => [], "object": () => ({}), "map": () => ({}) }[o.type] || (() => ""))();
}
const helpOf = o => o && (o.desc || o.choices) ? h("small", {}, o.desc || "", o.choices ? ` Choices: ${o.choices}.` : null) : null;

function editor(obj, path, skip = []) {
  path = schKey(path);
  const box = h("div", { class: "ed" });
  const draw = () => {
    const rows = Object.keys(obj).filter(k => !skip.includes(k)).map(k => editRow(obj, k, path + "." + k, draw));
    const missing = Object.values(sch).filter(o => parent(o.path) === path && !(base(o.path) in obj) && !skip.includes(base(o.path)));
    if (missing.length) rows.push(h("div", { class: "rw", "data-s": "" }, h("select", { "aria-label": "Add option", onchange: e => {
      const o = sch[e.target.value];
      if (!o) return;
      obj[base(o.path)] = defaultFor(o); changed(); draw();
    } }, h("option", { value: "" }, `+ Add an option (${missing.length} more)…`), ...missing.map(o => h("option", { value: o.path }, base(o.path) + (o.required ? " *" : "") + (o.desc ? ": " + o.desc.slice(0, 50) : ""))))));
    if (!rows.length) rows.push(h("p", { class: "sub mt", "data-s": "" }, "Nothing to configure here."));
    box.replaceChildren(...rows);
  };
  draw();
  return box;
}

let uid = 0;
function editRow(obj, k, path, redraw) {
  const o = sch[path], v = obj[k], search = (k + " " + lab(k) + " " + (o && o.desc || "")).toLowerCase(), id = "o" + ++uid;
  const del = o && o.required ? null : h("button", { class: "ib", "aria-label": "Remove " + k, title: "Remove this option", onclick: e => { e.preventDefault(); delete obj[k]; changed(); redraw() } }, "✕");
  const head = () => h("div", { class: "rh" }, h("label", { class: "f", for: id }, lab(k), o && o.required ? h("span", { class: "tag req" }, "required") : null), del);
  const mk = (inp, body = inp) => { inp.id = id; return h("div", { class: "rw", "data-s": search }, head(), body, helpOf(o)) };
  const set = x => { obj[k] = x; changed() };

  if (Array.isArray(v) && (v.some(x => x && typeof x === "object") || (o && o.type === "list of objects")))
    return h("div", { class: "rw", "data-s": search }, head(), repeater(v, path), helpOf(o));
  if (Array.isArray(v)) return mk(h("input", { type: "text", value: v.join(", "), placeholder: "comma, separated", oninput: e => set(e.target.value.split(",").map(x => x.trim()).filter(Boolean)) }));
  if (isObj(v)) return h("details", { class: "g", "data-s": search, open: true }, h("summary", {}, lab(k), del), helpOf(o), editor(v, path));
  if (typeof v === "boolean") { const c = h("input", { type: "checkbox", checked: v, onchange: e => set(e.target.checked) }); return mk(c, h("span", { class: "sw" }, c, h("span"))) }
  if (o && o.choices) {
    const opts = o.choices.split(/\s*[,|]\s*/).filter(Boolean), now = String(v ?? "");
    return mk(h("select", { onchange: e => set(e.target.value) }, ...[...new Set(["", ...opts, now])].map(x => h("option", { value: x, selected: now === x }, x || "(not set)"))));
  }
  const num = typeof v === "number" || (o && (o.type === "integer" || o.type === "number") && (v === "" || v == null));
  return mk(h("input", { type: num ? "number" : "text", step: num ? "any" : null, value: v ?? "", placeholder: o && o.default ? "default: " + o.default : "", class: k.endsWith("_env") ? "mono" : "",
    oninput: e => set(num ? (e.target.value === "" ? 0 : Number(e.target.value)) : e.target.value) }));
}

function repeater(arr, path) {
  const box = h("div");
  const draw = () => box.replaceChildren(...arr.map((it, i) => {
    const t = isObj(it) ? String(it.name || it.field || it.code || it.path || it.key || Object.values(it).find(x => typeof x === "string" && x) || "Item " + (i + 1)) : String(it);
    const rm = h("button", { class: "ib", "aria-label": "Remove item", onclick: e => { e.preventDefault(); arr.splice(i, 1); changed(); draw() } }, "✕");
    return h("details", { class: "g", "data-s": t.toLowerCase(), open: arr.length < 4 }, h("summary", {}, t, rm),
      isObj(it) ? editor(it, path + "[]") : h("input", { type: "text", value: it, "aria-label": t, oninput: e => { arr[i] = e.target.value; changed() } }));
  }), h("button", { class: "btn sm", "data-s": "", style: "margin-top:8px", onclick: () => { const tpl = arr.find(isObj); arr.push(tpl ? blank(tpl) : {}); changed(); draw() } }, "+ Add item"));
  draw();
  return box;
}

function drawer(heading, sub, build, opts = {}) {
  if (closeDrawer) closeDrawer();
  const opener = document.activeElement && document.activeElement.dataset.k;
  const behind = [$("#main"), $("#rail")];
  const close = () => {
    closeDrawer = null;
    if (focus && cfg && cfg[focus] && typeof cfg[focus] === "object" && !Object.keys(cfg[focus]).length) { delete cfg[focus]; changed() } // opened but left empty
    ov.remove(); behind.forEach(e => e.inert = false);
    document.removeEventListener("keydown", onKey);
    focus = null;
    render(); paintPane();
    const b = opener && [...document.querySelectorAll("[data-k]")].find(e => e.dataset.k === opener);
    if (b) b.focus();
  };
  const onKey = e => { if (e.key === "Escape" && !editing) close() };
  const body = h("div", { class: "db" }, build());
  const search = h("input", { type: "search", placeholder: "Search settings", "aria-label": "Search settings", oninput: () => {
    const v = search.value.toLowerCase().trim();
    body.querySelectorAll(".rw").forEach(r => r.style.display = !v || (r.dataset.s || "").includes(v) ? "" : "none");
    [...body.querySelectorAll("details.g")].reverse().forEach(d => {
      const self = (d.dataset.s || "").includes(v);
      if (v && self) d.querySelectorAll(".rw").forEach(r => r.style.display = "");
      const any = !v || self || [...d.querySelectorAll(".rw")].some(r => r.style.display !== "none");
      d.style.display = any ? "" : "none";
      if (v && any) d.open = true;
    });
  } });
  const ov = h("div", { class: "dr", onclick: e => { if (e.target === ov) close() } }, h("div", { class: "dp", role: "dialog", "aria-label": heading },
    h("div", { class: "dh" }, h("div", { class: "row" }, h("h1", {}, heading), h("button", { class: "ib", "aria-label": "Close", onclick: close }, "✕")), sub ? h("p", { class: "sub" }, sub) : null, opts.plain ? null : search),
    body, h("div", { class: "df" }, h("span", {}, opts.plain ? "" : "Changes apply as you type."), h("button", { class: "btn p", onclick: () => { if (opts.done) opts.done(); close() } }, "Done"))));
  closeDrawer = close;
  behind.forEach(e => e.inert = true);
  $("#app").after(ov);
  document.addEventListener("keydown", onKey);
  const first = opts.plain ? body.querySelector("input") : search;
  if (first) first.focus();
}

function openSettings(k) {
  if (cfg[k] == null) cfg[k] = Object.keys(sch).some(p => p.startsWith(k + "[].")) ? [] : {};
  drawer(title(k), secs[k] && secs[k].subtitle, () => Array.isArray(cfg[k]) ? repeater(cfg[k], k) : editor(cfg[k], k, ["enabled"]));
  focus = k;
  paintPane();
}

// ─── Steps ──────────────────────────────────────────────────────────────────

function pStart(m) {
  const draft = store.get(DRAFT), msg = h("p", { class: "err mt", role: "alert" });
  const example = async preset => {
    try {
      const r = await api("/api/example");
      if (r.status === 401) { msg.textContent = "This server needs an API key. Set it with the API key button at the top."; return }
      if (!r.ok) throw new Error("the server answered " + r.status);
      load(await r.text());
      go("project");
      if (preset) applyPreset(preset);
    } catch (e) { msg.textContent = "Could not load the example: " + e.message }
  };
  const imp = t => { try { load(t); go("project") } catch (e) { msg.textContent = "Could not read that YAML: " + e.message } };
  const file = h("input", { type: "file", accept: ".yaml,.yml", hidden: true, onchange: async e => { if (e.target.files[0]) imp(await e.target.files[0].text()) } });
  const ta = h("textarea", { placeholder: "project:\n  module: github.com/you/app", "aria-label": "m.yaml text", rows: "8" });
  const paste = h("div", { class: "mt", hidden: true }, ta, h("button", { class: "btn p mt", onclick: () => ta.value.trim() && imp(ta.value) }, "Use pasted YAML"));
  const drop = h("div", { class: "drop",
    ondragover: e => { e.preventDefault(); drop.classList.add("over") }, ondragleave: () => drop.classList.remove("over"),
    ondrop: async e => { e.preventDefault(); drop.classList.remove("over"); const f = e.dataTransfer.files[0]; if (f) imp(await f.text()) } },
    h("div", { class: "row" }, h("button", { class: "btn", onclick: () => file.click() }, "Choose file"), h("button", { class: "btn", onclick: () => { paste.hidden = !paste.hidden; if (!paste.hidden) ta.focus() } }, "Paste text"), h("span", { class: "sub" }, "or drop the file here"), file),
    paste);
  const card = (name, desc, run) => h("button", { class: "opt", onclick: run }, h("h3", {}, name), h("p", {}, desc));
  m.append(h("div", { class: "page" }, h("h1", {}, "Describe a Go backend, download the project"),
    h("p", { class: "sub" }, "Everything you choose here is written to one file, m.yaml. Keep it in your repo and generate again whenever it changes."),
    draft ? [h("h2", {}, "Continue"), h("div", { class: "grid mt" }, card("Resume your draft", "Your last changes, saved in this browser.", () => imp(draft)))] : null,
    h("h2", {}, "Start new"), h("p", { class: "sub" }, "Each one is a working configuration you can change in the next steps."),
    h("div", { class: "grid mt" }, card("Blank project", "A user model and nothing else. Add only what you need.", () => imp(BLANK)), card("Start from the example", "All features on, with five sample models.", () => example()),
      Object.entries(PRESETS).filter(([, p]) => p.on).map(([n, p]) => card(n, p.desc, () => example(n)))),
    h("h2", {}, "Open an m.yaml"), h("p", { class: "sub" }, "Comments in the file are not kept."), h("div", { class: "mt" }, drop), msg));
}

function pProject(m) {
  const p = cfg.project;
  const fw = h("div", { class: "grid" }, ...FRAMEWORKS.map(([id, name, desc]) => h("button", { class: "opt" + (p.framework === id ? " on" : ""), "data-k": "fw-" + id, "aria-pressed": String(p.framework === id), onclick: () => { p.framework = id; changed(); render() } }, h("h3", {}, name), h("p", {}, desc))));
  const fld = (label, k, ph, rule) => {
    const err = h("div", { class: "err" }), id = "p-" + k;
    const check = v => err.textContent = rule && v && !rule[0].test(v) ? rule[1] : "";
    const i = h("input", { type: "text", id, value: p[k] ?? "", placeholder: ph, oninput: () => { p[k] = i.value; check(i.value); changed() } });
    check(i.value);
    return h("div", {}, h("label", { class: "f", for: id }, label), i, err);
  };
  frame(m, "Project", "The framework and the names used in go.mod and the folder layout.", h("div", {},
    h("h2", {}, "Framework"), h("div", { class: "mt" }, fw),
    h("h2", {}, "Names"),
    h("div", { class: "two mt" },
      fld("Go module path", "module", "github.com/you/app", [/^[\w.-]+(\/[\w.-]+)+$/, "Use a path like github.com/you/app"]),
      fld("Service folder", "dir", "backend"),
      fld("User model", "user_model_name", "User", [/^[A-Z][A-Za-z0-9]*$/, "Use PascalCase, e.g. User"]),
      fld("User repository", "repository_name", "UserRepository", [/^[A-Z][A-Za-z0-9]*$/, "Use PascalCase, e.g. UserRepository"])),
    h("button", { class: "btn mt", "data-k": "project-more", onclick: () => drawer("Project options", "Everything else under project:", () => editor(cfg.project, "project", ["module", "dir", "framework", "user_model_name", "repository_name"])) }, "More project options")));
}

// Every feature yaml-gen knows, whether or not this file mentions it yet.
function featureKeys() {
  const has = k => (isObj(cfg[k]) && "enabled" in cfg[k]) || !!sch[k + ".enabled"];
  return [...new Set([...Object.keys(cfg), ...Object.keys(secs)])].filter(k => has(k) && (cfg[k] == null || isObj(cfg[k])));
}

function pFeatures(m) {
  const keys = featureKeys(), catOf = k => Object.keys(CATS).find(c => CATS[c].includes(k)) || "Other";
  const order = [...Object.keys(CATS), "Other"].filter(c => keys.some(k => catOf(k) === c));
  const row = k => {
    const on = isOn(k), needs = on ? ((mods[k] && mods[k].prerequisites) || []).filter(p => keys.includes(p) && !isOn(p)) : [];
    const cb = h("input", { type: "checkbox", checked: on, "aria-label": title(k), "data-k": "sw-" + k, onchange: () => { setOn(k, cb.checked); changed(); render() } });
    return h("div", { class: "fe" + (on ? "" : " off"), "data-key": k }, h("span", { class: "sw" }, cb, h("span")),
      h("div", {}, h("h3", {}, title(k)), h("p", {}, (secs[k] && secs[k].subtitle) || (mods[k] && mods[k].description) || "")),
      on ? h("button", { class: "btn sm", "data-k": "set-" + k, "aria-label": title(k) + " settings", onclick: () => openSettings(k) }, "Settings") : h("span"),
      needs.length ? h("div", { class: "need" }, "Needs ", needs.map((p, i) => [i ? ", " : "", title(p), " ", h("button", { onclick: () => { setOn(p, true); changed(); render() } }, "Turn on")])) : null,
      h("div", { class: "prob", "data-prob": k, hidden: true }));
  };
  const list = h("div");
  const draw = () => {
    const hit = k => (cat === "All" || catOf(k) === cat) && (k + " " + title(k) + " " + ((secs[k] && secs[k].subtitle) || "")).toLowerCase().includes(q.toLowerCase().trim());
    const groups = order.map(c => [c, keys.filter(k => catOf(k) === c && hit(k))]).filter(g => g[1].length);
    list.replaceChildren(...(groups.length ? groups.map(([c, ks]) => h("section", {}, h("h2", { style: "margin-bottom:8px" }, c), h("div", { class: "group" }, ks.map(row)))) : [h("p", { class: "sub mt" }, `No feature matches “${q}”.`)]));
    paintProblems();
  };
  const search = h("input", { type: "search", placeholder: "Search features", value: q, "aria-label": "Search features", oninput: () => { q = search.value; draw() } });
  draw();
  const core = [...new Set([...Object.keys(cfg), ...Object.keys(secs)])].filter(k => !["project", "models"].includes(k) && (cfg[k] == null || typeof cfg[k] === "object") && !keys.includes(k));
  frame(m, "Features", `${keys.filter(isOn).length} of ${keys.length} on. Start from a preset or pick your own.`, h("div", {},
    h("div", { class: "grid mt" }, ...Object.entries(PRESETS).map(([n, p]) => h("button", { class: "opt", "data-k": "preset-" + n, onclick: () => applyPreset(n) }, h("h3", {}, n), h("p", {}, p.desc)))),
    h("div", { class: "tools" }, search, h("div", { class: "pills" }, ...["All", ...order].map(c => h("button", { class: "pill" + (cat === c ? " on" : ""), "data-k": "cat-" + c, "aria-pressed": String(cat === c), onclick: () => { cat = c; render() } }, c)))),
    list,
    core.length ? [h("h2", {}, "Shared settings"), h("div", { class: "group", style: "margin-top:8px" }, core.map(k => h("div", { class: "fe core", style: "grid-template-columns:minmax(0,1fr) auto" },
      h("div", {}, h("h3", {}, title(k)), h("p", {}, (secs[k] && secs[k].subtitle) || "")), h("button", { class: "btn sm", "data-k": "set-" + k, "aria-label": title(k) + " settings", onclick: () => openSettings(k) }, "Settings"))))] : null));
}

// paintProblems puts each feature's error count on its own row.
function paintProblems() {
  document.querySelectorAll("[data-prob]").forEach(e => {
    const n = issues.errors.filter(i => (i.path || "").split(/[.[]/)[0] === e.dataset.prob).length;
    e.hidden = !n;
    e.replaceChildren(...(n ? [plural(n, "problem") + " ", h("button", { class: "lnk", onclick: () => go("review") }, "Review")] : []));
  });
}

function newModel(tpl) {
  const want = tpl === "Blank" ? "Model" : tpl.replace(/\s+(.)/g, (_, c) => c.toUpperCase());
  let name = want;
  for (let i = 2; cfg.models.some(x => x.name === name); i++) name = want + i;
  return { name, table_name: snake(name) + "s", timestamps: true, pagination: true, fields: MODEL_TPL[tpl].map(s => {
    const [n, type, flag] = s.split(":");
    if (n === "ID") return { name: "ID", type: "int64", primary: true, auto_increment: true, json: "id" };
    return { name: n, type, json: snake(n), not_null: true, ...(flag === "u" ? { unique: true } : {}) };
  }) };
}

function pModels(m) {
  const ms = cfg.models;
  if (cur >= ms.length) cur = Math.max(0, ms.length - 1);
  const pick = i => { cur = i; render(); paintPane() };
  const add = h("select", { "aria-label": "Add model from template", onchange: e => { if (!e.target.value) return; { const x = newModel(e.target.value); if (inputFields(x).length) setRest(x, true); ms.push(x) } changed(); pick(ms.length - 1) } },
    h("option", { value: "" }, "+ Add model"), ...Object.keys(MODEL_TPL).map(t => h("option", { value: t }, t)));
  const tabs = h("div", { class: "tabs" }, ...ms.map((x, i) => h("button", { class: i === cur ? "on" : "", "aria-pressed": String(i === cur), "data-k": "model-" + i, onclick: () => pick(i) }, x.name || "(unnamed)")), add);
  const x = ms[cur];
  frame(m, "Models", "Each model becomes a table and typed queries. Turn on REST API for its endpoints.", h("div", {}, tabs, x ? modelForm(ms, x) : h("p", { class: "sub" }, "No models yet. Add one from the menu above.")));
}

// REST endpoints: a controller plus the two request types it reads. The request types
// list the fields a client may send, and follow the field table until edited by hand.
const inputFields = x => x.fields.filter(f => f.name && !f.primary && f.json !== "-").map(f => f.name);
function setRest(x, on) {
  if (x.controller) { x.controller.enabled = on; return }
  if (!on) return;
  const c = `Create${x.name}Request`, u = `Update${x.name}Request`, dtos = x.dtos = x.dtos || [];
  if (!dtos.some(d => d.name === c)) dtos.push({ name: c, type: "create", enabled: true, fields: inputFields(x) });
  if (!dtos.some(d => d.name === u)) dtos.push({ name: u, type: "update", partial: true, enabled: true, fields: inputFields(x) });
  x.controller = { enabled: true, base_path: "/api/" + (x.table_name || snake(x.name) + "s"), crud_settings: {
    create: { enabled: true, dto: c }, list: { enabled: true, pagination: true }, get: { enabled: true }, update: { enabled: true, dto: u }, delete: { enabled: true } } };
}
// tracked runs a change to the fields and carries it into request types that listed all of them.
function tracked(x, change) {
  const all = inputFields(x).join(), auto = (x.dtos || []).filter(d => /^(Create|Update)/.test(d.name || "") && (d.fields || []).join() === all);
  change();
  auto.forEach(d => d.fields = inputFields(x));
}

function modelForm(ms, x) {
  if (!Array.isArray(x.fields)) x.fields = [];
  const nameErr = h("div", { class: "err" });
  const nm = h("input", { type: "text", id: "m-name", "data-k": "m-name", value: x.name || "", oninput: () => { x.name = nm.value; nameErr.textContent = /^[A-Z][A-Za-z0-9]*$/.test(nm.value) ? "" : "Use PascalCase, e.g. BlogPost"; changed() }, onchange: () => render() });
  const table = h("input", { type: "text", id: "m-table", value: x.table_name || "", oninput: () => { x.table_name = table.value; changed() } });
  const toggle = (label, k, on, set) => { const c = h("input", { type: "checkbox", checked: on, "data-k": "mt-" + k, onchange: () => { set(c.checked); changed(); render() } }); return h("label", { class: "swl" }, h("span", { class: "sw" }, c, h("span")), label) };
  const names = x.fields.map(f => String(f.name || "").toLowerCase());
  const move = (i, d) => { tracked(x, () => { const [f] = x.fields.splice(i, 1); x.fields.splice(i + d, 0, f) }); changed(); render() };
  const rows = x.fields.map((f, i) => {
    const check = (k, label) => h("td", { class: "c" }, h("input", { type: "checkbox", checked: !!f[k], "aria-label": `${f.name}: ${label}`, onchange: e => { tracked(x, () => { if (e.target.checked) f[k] = true; else delete f[k] }); changed() } }));
    const text = (k, label) => {
      const dup = k === "name" && f.name && names.filter(n => n === String(f.name).toLowerCase()).length > 1;
      const t = h("input", { type: "text", class: dup ? "bad" : "", title: dup ? "Another field has this name" : null, value: f[k] ?? "", "aria-label": `Field ${i + 1} ${label}`, "data-k": `f-${i}-${k}`, list: k === "type" ? "types" : null, oninput: () => {
        if (k === "name" && !jsonTouched.has(f) && (f.json === undefined || f.json === snake(f.name || ""))) { f.json = snake(t.value); const j = t.closest("tr").querySelectorAll("input[type=text]")[2]; if (j) j.value = f.json }
        if (k === "json") jsonTouched.add(f);
        tracked(x, () => f[k] = t.value); changed();
      } });
      return h("td", {}, t);
    };
    const act = (label, glyph, off, run) => h("button", { class: "ib", "aria-label": label, title: label, "data-k": `f-${i}-${label}`, disabled: off, onclick: run }, glyph);
    return h("tr", {}, text("name", "name"), text("type", "type"), text("json", "JSON name"), check("primary", "primary key"), check("unique", "unique"), check("not_null", "required"), check("index", "index"),
      h("td", { class: "act" }, act("Move up", "↑", i === 0, () => move(i, -1)), act("Move down", "↓", i === x.fields.length - 1, () => move(i, 1)),
        act("Field options", "⋯", false, () => drawer("Field " + (f.name || ""), "Validation, defaults, relations and more.", () => editor(f, "models[].fields[]", ["name", "type", "json", "primary", "unique", "not_null", "index"]))),
        act("Remove field", "✕", false, () => { commit(); tracked(x, () => x.fields.splice(i, 1)); changed(); commit(); render(); toast(`Removed ${f.name || "field"}.`, "Undo", undo) })));
  });
  return h("div", {},
    h("div", { class: "two" }, h("div", {}, h("label", { class: "f", for: "m-name" }, "Model name"), nm, nameErr), h("div", {}, h("label", { class: "f", for: "m-table" }, "Table"), table)),
    h("div", { class: "row mt", style: "gap:10px 20px" },
      toggle("Admin dashboard pages", "dash", !!(x.web_dashboard && x.web_dashboard.enabled), v => { x.web_dashboard = x.web_dashboard || {}; x.web_dashboard.enabled = v }),
      toggle("REST API", "rest", !!(x.controller && x.controller.enabled !== false), v => setRest(x, v)),
      toggle("Timestamps", "ts", !!x.timestamps, v => x.timestamps = v),
      h("span", { style: "flex:1" }),
      h("button", { class: "btn sm", "data-k": "m-opts", onclick: () => drawer("Model " + (x.name || ""), "Behaviour, search, endpoints, dashboard and more.", () => editor(x, "models[]", ["name", "table_name", "fields"])) }, "Model options"),
      h("button", { class: "btn sm", onclick: () => { commit(); ms.splice(cur, 1); changed(); commit(); render(); toast(`Deleted ${x.name || "model"}.`, "Undo", undo) } }, "Delete model")),
    h("div", { class: "scroll mt" }, h("table", {}, h("tr", {}, ["Field", "Type", "JSON"].map(t => h("th", {}, t)), ["Key", "Unique", "Required", "Index"].map(t => h("th", { class: "c" }, t)), h("th")), ...rows)),
    h("datalist", { id: "types" }, ...TYPES.map(t => h("option", { value: t }))),
    h("button", { class: "btn mt", "data-k": "f-add", onclick: () => { let n = "NewField"; for (let i = 2; names.includes(n.toLowerCase()); i++) n = "NewField" + i; tracked(x, () => x.fields.push({ name: n, type: "string", json: snake(n) })); changed(); render(); const t = document.querySelector(`[data-k="f-${x.fields.length - 1}-name"]`); if (t) { t.focus(); t.select() } } }, "+ Add field"));
}

function paintIssues() {
  paintProblems();
  const box = $("#iss");
  if (!box) return;
  const all = [...issues.errors.map(i => [i, "er"]), ...issues.warnings.map(i => [i, "wn"])];
  const act = f => { commit(); f(); changed(); commit(); validate(); render() };
  const fixes = issues.errors.map(fixesFor), ons = fixes.filter(f => f.on), offs = fixes.filter(f => f.off);
  box.replaceChildren(
    ...(ons.length > 1 ? [h("div", { class: "row mt" }, h("span", {}, "Fix together:"),
      h("button", { class: "btn sm", onclick: () => act(() => ons.forEach(f => f.on.run())) }, "Turn on what is missing"),
      offs.length ? h("button", { class: "btn sm", onclick: () => act(() => offs.forEach(f => f.off.run())) }, "Turn off what needs it") : null)] : []),
    ...(all.length ? all.map(([i, c]) => {
      const s = stepOf(i), f = fixesFor(i);
      return h("div", { class: "iss " + c }, h("div", {}, h("code", {}, i.path || ""), h("div", {}, i.message.replace(/ \((?:else ABORT|fatal|fatal otherwise)\)/, ""))),
        h("div", { class: "row" }, [f.on, f.off].filter(Boolean).map(x => h("button", { class: "btn sm", onclick: () => act(x.run) }, x.label)),
          h("button", { class: "btn sm", onclick: () => { const at = find(i.path || ""); if (s === "models") { const [, inList, bare] = /^models\[([^\]]+)|^([^.[]+)/.exec(i.path) || [], n = cfg.models.findIndex(m => m.name === (inList || bare)); if (n >= 0) cur = n } go(s); const root = (i.path || "").split(/[.[]/)[0]; if (s === "features" && at && cfg[root] && cfg[root].enabled !== false) openSettings(root) } }, "Open " + STEPS.find(t => t[0] === s)[1].toLowerCase())));
    }) : [h("div", { class: "iss ok" }, h("div", {}, "No problems found. You can generate."))]));
}

function pReview(m) {
  const on = featureKeys().filter(isOn).length, dash = cfg.models.filter(x => x.web_dashboard && x.web_dashboard.enabled).length;
  const fw = (FRAMEWORKS.find(f => f[0] === cfg.project.framework) || [])[1] || "no framework";
  const tile = (b, s) => h("span", { class: "tile" }, h("b", {}, b), " " + s);
  frame(m, "Review", "Fix anything listed here, then generate.", h("div", {},
    h("div", { class: "facts" }, tile(fw, ""), tile(on, "features on"), tile(cfg.models.length, "models"), tile(dash, "with dashboard pages")),
    h("div", { id: "iss" }),
    h("div", { class: "row mt" }, h("button", { class: "btn", onclick: () => download(new Blob([dump()], { type: "text/yaml" }), "m.yaml") }, "Download m.yaml"))));
  paintIssues();
}

function pGenerate(m) {
  const out = h("div", { class: "mt" }), btn = h("button", { class: session ? "btn" : "btn p" }, session ? "Generate again" : "Generate project");
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    out.replaceChildren(h("div", { class: "row", role: "status" }, h("div", { class: "spin" }), h("span", {}, "Rendering templates, running sqlc and formatting the code…")));
    try {
      const r = await api("/api/generate", { method: "POST", body: JSON.stringify({ yaml: dump() }) }), j = await r.json().catch(() => ({}));
      if (r.ok && j.session_id) { session = j; sel = ""; result(out) }
      else {
        session = null;
        out.replaceChildren(h("div", { class: "iss er" }, h("div", {}, j.error || (j.errors && j.errors.length ? "Nothing was generated: the configuration has problems." : `Generation failed (${r.status}).`)), j.errors && j.errors.length ? h("button", { class: "btn sm", onclick: () => go("review") }, "Review problems") : null),
          ...(j.errors || []).map(i => h("div", { class: "iss" }, h("div", {}, h("code", {}, i.path || ""), i.message))),
          j.logs && j.logs.length ? h("pre", { class: "mt" }, j.logs.join("\n")) : "");
      }
    } catch { out.replaceChildren(h("div", { class: "iss er" }, "The server did not answer. Check that it is still running, then try again.")) }
    btn.disabled = false;
    btn.className = session ? "btn" : "btn p"; // the download is the main action now
    btn.textContent = "Generate again";
  });
  frame(m, "Generate", "Builds the project on your machine. Browse the files, then download them as a .zip.", h("div", {},
    h("div", { class: "row mt" }, btn, issues.errors.length ? h("span", { class: "err" }, `${plural(issues.errors.length, "problem")} to fix first. `, h("button", { class: "lnk", onclick: () => go("review") }, "Review")) : null), out));
  if (session) result(out);
}

const readFile = async p => { const r = await api(`/api/session/${session.session_id}/file?path=${encodeURIComponent(p)}`); if (!r.ok) throw new Error(r.status); return r.text() };

// fileTree nests paths into folders; the folders leading to `sel` start open.
function fileTree(files, open) {
  const root = { dirs: {}, files: [] };
  for (const f of files) {
    const parts = f.path.split("/"), name = parts.pop();
    let d = root;
    for (const p of parts) d = d.dirs[p] = d.dirs[p] || { dirs: {}, files: [] };
    d.files.push([name, f.path]);
  }
  const file = ([name, path]) => h("button", { class: path === sel ? "on" : "", "data-path": path, onclick: () => open(path) }, name);
  const walk = (d, at) => [...Object.keys(d.dirs).sort().map(n => h("details", { open: sel.startsWith(at + n + "/") }, h("summary", {}, n), walk(d.dirs[n], at + n + "/"))), ...d.files.sort().map(file)];
  return walk(root, "");
}

function result(out) {
  const files = session.files || [], log = (session.logs || []).join("\n"), has = p => files.some(f => f.path === p);
  let shownText = "";
  const where = h("span", {}, "Select a file"), prev = h("pre", { tabindex: "0", "aria-label": "File contents" });
  const list = h("div", { class: "files" }), qf = h("input", { type: "search", placeholder: "Filter files", "aria-label": "Filter files" });
  const open = async p => {
    sel = p;
    list.querySelectorAll("button").forEach(b => b.classList.toggle("on", b.dataset.path === p));
    where.textContent = p;
    try { const t = await readFile(p); if (sel !== p) return; shownText = t; prev.textContent = t } catch { prev.textContent = "Could not load this file. Generate again to refresh it." }
    prev.scrollTop = 0;
  };
  const draw = () => {
    const v = qf.value.toLowerCase().trim(), hits = files.filter(f => f.path.toLowerCase().includes(v));
    list.replaceChildren(...(v ? hits.map(f => h("button", { class: f.path === sel ? "on" : "", "data-path": f.path, onclick: () => open(f.path) }, f.path)) : fileTree(files, open)));
    if (!hits.length) list.append(h("p", { class: "sub" }, "No file matches."));
  };
  qf.addEventListener("input", draw);
  const main = (files.find(f => f.path.endsWith("/cmd/server/main.go")) || {}).path;
  sel = sel || main || (files[0] || {}).path || "";
  draw();
  if (sel) open(sel);

  const sqlcMissing = /sqlc not installed|sqlc generate failed/.test(log) && has("sqlc.yaml");
  const cmd = h("pre", {}, "…");
  nextSteps(files, main, sqlcMissing).then(t => cmd.textContent = t);
  out.replaceChildren(
    sqlcMissing ? h("div", { class: "iss wn", style: "margin:0 0 16px" }, h("div", {}, "The database code is missing because sqlc did not run. Install sqlc and generate again, or run it yourself as shown below. The project does not compile without it."), h("a", { href: "https://docs.sqlc.dev/en/latest/overview/install.html", target: "_blank", rel: "noopener" }, "Install sqlc")) : "",
    h("div", { class: "row", style: "margin-bottom:14px" }, h("b", {}, plural(files.length, "file") + " generated"), h("span", { style: "flex:1" }),
      h("button", { class: "btn", onclick: () => { if (confirm("Discard this draft and start over?")) { store.del(DRAFT); clearTimeout(saveTimer); cfg = null; session = null; issues = { errors: [], warnings: [] }; stepsSeen = new Set(["start"]); setStatus("", "Ready"); go("start") } } }, "Start over"),
      h("button", { class: "btn p", onclick: async () => { const r = await api(`/api/session/${session.session_id}/zip`); if (!r.ok) { toast("The download failed. Generate again and retry."); return } download(await r.blob(), "project.zip") } }, "Download .zip")),
    h("div", { class: "browser" }, h("div", { class: "tree" }, qf, list), h("div", { class: "view" }, h("div", { class: "vh" }, where, copyBtn(() => shownText)), prev)),
    h("div", { class: "row", style: "justify-content:space-between" }, h("h2", {}, "Next steps"), copyBtn(() => cmd.textContent)), cmd,
    h("details", { class: "mt" }, h("summary", {}, "Generator log"), h("pre", { class: "mt" }, log)));
}

// nextSteps builds the commands from the generated go.mod files. The server is
// started from the project root: it opens ./config.yaml, ./html and ./static.
async function nextSteps(files, main, sqlcMissing) {
  const dirs = files.filter(f => f.path.endsWith("/go.mod")).map(f => parent(f.path.replace("/go.mod", ".")));
  const app = main ? main.replace("/cmd/server/main.go", "") : "backend", libs = dirs.filter(d => d !== app);
  const cmds = ["unzip project.zip -d my-app && cd my-app"];
  if (sqlcMissing) cmds.push("sqlc generate");
  let edit = "";
  for (const d of libs) {
    const mod = (/^module\s+(\S+)/m.exec(await readFile(d + "/go.mod").catch(() => "")) || [])[1];
    cmds.push(`(cd ${d} && go mod tidy)`);
    if (mod) edit += `go mod edit -require=${mod}@v0.0.0 -replace=${mod}=${"../".repeat(app.split("/").length)}${d} && `;
  }
  cmds.push(`(cd ${app} && ${edit}go mod tidy)`, "# put your database URL and secrets in config.yaml, then:", `go run ./${app}/cmd/server`);
  return cmds.join("\n");
}

// ─── Start-up ───────────────────────────────────────────────────────────────

$("#status").addEventListener("click", () => cfg && go("review"));
$("#paneBtn").addEventListener("click", e => e.currentTarget.setAttribute("aria-expanded", String($("#app").classList.toggle("showpane"))));
$("#key").addEventListener("click", () => {
  const i = h("input", { type: "password", id: "apikey", value: store.get("apiKey") || "", autocomplete: "off" });
  drawer("API key", "Only needed when the server was started with API_KEY. It is kept in this browser.", () => h("div", { class: "mt" }, h("label", { class: "f", for: "apikey" }, "Key"), i), { plain: true, done: () => { store.set("apiKey", i.value); boot() } });
});
const dark = matchMedia("(prefers-color-scheme:dark)");
const paintTheme = () => document.documentElement.dataset.theme = store.get("theme") || (dark.matches ? "dark" : "light");
$("#theme").addEventListener("click", () => { store.set("theme", document.documentElement.dataset.theme === "dark" ? "light" : "dark"); paintTheme() });
if (dark.addEventListener) dark.addEventListener("change", paintTheme);
paintTheme();
addEventListener("beforeunload", commit);

async function boot() {
  render();
  try {
    const r = await api("/api/modules");
    if (r.status === 401) { setStatus("er", "API key needed"); return }
    (await r.json()).modules.forEach(x => mods[x.name] = x);
    await loadSchema();
    if (cfg) { render(); validate() } else setStatus("", "Ready");
  } catch { setStatus("er", "Server unreachable") }
}
boot();

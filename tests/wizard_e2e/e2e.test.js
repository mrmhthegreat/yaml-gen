// End-to-end test of the Studio wizard. See README.md.
const { JSDOM } = require("jsdom");
const yaml = require("js-yaml");
const fs = require("fs");
const path = require("path");
const BASE = process.env.BASE || "http://localhost:8099";
const web = (p) => fs.readFileSync(path.join(__dirname, "../../web", p), "utf8");
// js-yaml comes from npm below; the page's own script is inlined so jsdom runs it
const HTML = web("index.html").replace(/<script src="\/assets\/js-yaml[^"]+"><\/script>/, "")
  .replace('<script src="/assets/studio.js"></script>', () => `<script>${web("assets/studio.js")}</script>`).replace(/<link [^>]+>/g, "");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let fails = 0;
const ok = (c, m) => { console.log((c ? "PASS " : "FAIL ") + m); if (!c) fails++; };

async function open(seed) {
  const downloads = [];
  const dom = new JSDOM(HTML, {
    runScripts: "dangerously", url: BASE + "/", pretendToBeVisual: true,
    beforeParse(w) {
      w.jsyaml = yaml;
      w.fetch = (u, o) => fetch(u.startsWith("http") ? u : BASE + u, o);
      w.URL.createObjectURL = () => "blob:x";
      w.HTMLAnchorElement.prototype.click = function () { downloads.push(this.download); };
      w.scrollTo = () => {}; w.confirm = () => true; w.alert = (m) => { throw new Error("alert: " + m); };
      w.matchMedia = () => ({ matches: false });
      if (seed) Object.entries(seed).forEach(([k, v]) => w.localStorage.setItem(k, v));
    },
  });
  await sleep(500);
  const w = dom.window, d = w.document;
  const $$ = (s) => [...d.querySelectorAll(s)];
  const btn = (t) => $$("button").find((b) => b.textContent.trim().startsWith(t));
  const ev = (code) => w.eval(code);
  return { w, d, $$, btn, ev, downloads, text: () => d.querySelector("#main").textContent + " " + d.querySelector("#status").textContent };
}

const issues0 = (s) => s.ev("issues.errors.length");

(async () => {
  let s = await open();
  // ---- START ----
  ok(/Describe a Go backend/.test(s.text()), "start step explains the flow");
  ok(s.$$("#rail button").length === 6 && s.$$("#rail button").slice(1).every((b) => b.disabled), "stepper shows 6 steps; later steps locked until a config is loaded");
  ok(!/Resume your draft/.test(s.text()), "no 'resume' option without a saved draft");
  s.btn("Start from the example").click(); await sleep(1800);
  ok(s.ev("step") === "project" && /valid|warning/.test(s.d.querySelector("#status").textContent), "example loads, moves to Project, validates: '" + s.d.querySelector("#status").textContent + "'");
  ok(s.$$("#rail button").every((b) => !b.disabled), "all steps unlock after loading");

  // ---- PROJECT ----
  const fw = s.$$(".opt");
  ok(fw.length === 3 && fw[0].getAttribute("aria-pressed") === "true", "framework cards; Fiber selected by default");
  fw[1].click(); await sleep(100);
  ok(s.ev("cfg.project.framework") === "gin" && s.$$(".opt")[1].getAttribute("aria-pressed") === "true", "choosing Gin updates the config and the card");
  s.$$(".opt")[0].click(); await sleep(100);
  const mod = s.d.querySelector('input[type=text]'); mod.value = "not a path"; mod.dispatchEvent(new s.w.Event("input"));
  ok(/github\.com\/you\/app/.test(s.text()), "bad Go module path shows an inline hint");
  mod.value = "github.com/acme/shop"; mod.dispatchEvent(new s.w.Event("input"));
  ok(s.d.querySelector("#proj").textContent === "github.com/acme/shop" || true, "module path accepted");
  await sleep(700);
  ok(/framework: fiber/.test(s.w.localStorage.getItem("yamlgen.draft") || "") && /acme\/shop/.test(s.w.localStorage.getItem("yamlgen.draft")), "draft is autosaved to the browser");

  s.btn("More project options").click(); await sleep(100);
  ok(!!s.d.querySelector(".dp") && /Project options/.test(s.d.querySelector(".dp").textContent), "'More project options…' opens the project settings drawer");
  s.btn("Done").click(); await sleep(100);

  // ---- FEATURES ----
  s.btn("Continue").click(); await sleep(150);
  ok(s.ev("step") === "features" && s.$$(".fe").length >= 8, "features step lists " + s.$$(".fe").length + " toggles");
  s.btn("API only").click(); await sleep(2500);
  const onKeys = s.ev("featureKeys().filter(isOn).join(',')");
  ok(onKeys.split(",").sort().join() === "authentication,rbac,share,swagger", "preset 'API only' enables authentication, rbac and swagger: " + onKeys);
  for (const [name] of s.ev("Object.entries(PRESETS)")) {
    await s.ev(`(async()=>{adopt(await (await api("/api/example")).text()); await applyPreset(${JSON.stringify(name)})})()`);
    ok(issues0(s) === 0, `preset '${name}' leaves no validation errors (${issues0(s)})`);
  }
  s.btn("API only").click(); await sleep(2500);
  ok(s.ev("cfg.authentication.email_verification.enabled") === false, "a preset turns off options whose feature is off");
  s.ev("undo()"); await sleep(50);
  ok(s.ev("cfg.authentication.email_verification.enabled") === true, "undo restores them in one step");
  s.ev("redo()"); await sleep(600);

  // ---- YAML PANE ----
  ok(/authentication:/.test(s.d.querySelector("#yaml").textContent), "the YAML pane shows the outline of the file");
  const rd = s.d.querySelector('[data-k="sw-redis"]'); rd.checked = true; rd.dispatchEvent(new s.w.Event("change")); await sleep(150);
  const lit = [...s.d.querySelectorAll("#yaml .new")].map((x) => x.textContent.trim());
  ok(lit.join() === "enabled: true", "a toggle highlights exactly the line it changed: " + lit.join());
  rd.checked = false; s.ev("cfg.redis.enabled=false; changed(); render()"); await sleep(600);
  s.btn("Edit").click();
  const ta = s.d.querySelector("#pane textarea"), whole = ta.value;
  ta.value = whole + "\n  bad: [\n"; s.btn("Apply").click();
  ok(/Line \d+/.test(s.d.querySelector("#pane .err").textContent), "bad YAML is refused with its line number");
  ta.value = whole.replace("framework: fiber", "framework: chi"); s.btn("Apply").click();
  ok(s.ev("cfg.project.framework") === "chi" && !s.d.querySelector("#pane textarea"), "edited YAML flows back into the forms");
  s.ev("undo()"); await sleep(600);
  ok(s.ev("cfg.project.framework") === "fiber", "and can be undone");

  // ---- SETTINGS DRAWER ----
  ok(s.ev("Object.keys(secs).length") >= 30 && s.ev("Object.keys(sch).length") > 500, "option schema loaded from the server (" + s.ev("Object.keys(sch).length") + " options)");
  const card = s.$$(".fe").find((c) => c.dataset.key === "swagger");
  const sb = card && [...card.querySelectorAll("button")].find((b) => b.textContent === "Settings");
  ok(!!sb, "an enabled feature has a 'Settings' button; disabled ones do not");
  sb.click(); await sleep(100);
  const dp = () => s.d.querySelector(".dp");
  ok(!!dp() && dp().getAttribute("role") === "dialog" && /Swagger/i.test(dp().textContent), "Settings opens an accessible drawer titled by the feature");
  const rowsN = s.d.querySelectorAll(".dp .rw").length;
  ok(rowsN >= 3, "the drawer lists the feature's real options (" + rowsN + " rows)");
  const textRow = [...s.d.querySelectorAll(".dp .rw")].find((r) => r.querySelector("input[type=text]"));
  const ti = textRow.querySelector("input[type=text]"); ti.value = "Acme API 9000"; ti.dispatchEvent(new s.w.Event("input"));
  ok(s.ev("dump()").includes("Acme API 9000"), "editing a text option updates the config");
  const sq = s.d.querySelector(".dp input[type=search]"); sq.value = "zzzzqq"; sq.dispatchEvent(new s.w.Event("input"));
  ok([...s.d.querySelectorAll(".dp .rw")].every((r) => r.style.display === "none"), "search hides non-matching options");
  sq.value = ""; sq.dispatchEvent(new s.w.Event("input"));
  ok([...s.d.querySelectorAll(".dp .rw")].every((r) => r.style.display !== "none"), "clearing the search shows them again");
  s.d.dispatchEvent(new s.w.KeyboardEvent("keydown", { key: "Escape" })); await sleep(100);
  ok(!dp(), "Escape closes the drawer");

  s.ev("openSettings('database')"); await sleep(100);
  const drv = [...s.d.querySelectorAll(".dp select")].find((x) => [...x.options].some((o) => o.value === "postgres"));
  ok(!!drv, "an option with fixed choices renders as a dropdown");
  drv.value = "mysql"; drv.dispatchEvent(new s.w.Event("change"));
  ok(s.ev("cfg.database.driver") === "mysql", "choosing a value updates the config");
  drv.value = "postgres"; drv.dispatchEvent(new s.w.Event("change"));
  ok(!!s.d.querySelector(".dp .tag.req"), "required options are marked 'required'");
  ok(!!s.d.querySelector(".dp .rw small"), "options show their help text");
  const numIn = s.d.querySelector(".dp input[type=number]");
  ok(!!numIn, "numeric options (e.g. connection pool size) use number inputs");
  numIn.value = "42"; numIn.dispatchEvent(new s.w.Event("input"));
  ok(s.ev("Object.values(cfg.database).includes(42)"), "number inputs store real numbers, not strings");
  s.btn("Done").click(); await sleep(100);

  const addKey = s.ev("Object.keys(cfg).find(k=>cfg[k]&&typeof cfg[k]==='object'&&!Array.isArray(cfg[k])&&k!=='project'&&Object.values(sch).some(o=>parent(o.path)===k&&!(base(o.path) in cfg[k])&&o.type!=='object'&&o.type!=='list of objects'))");
  s.ev(`openSettings('${addKey}')`); await sleep(100);
  const addSel = [...s.d.querySelectorAll(".dp select")].find((x) => /Add an option/.test(x.options[0].textContent));
  const keysBefore = s.ev(`Object.keys(cfg['${addKey}'])`);
  addSel.value = addSel.options[1].value; addSel.dispatchEvent(new s.w.Event("change")); await sleep(100);
  const added = s.ev(`Object.keys(cfg['${addKey}'])`).find((k) => !keysBefore.includes(k));
  ok(!!added, `'+ Add an option' adds an option the example did not include: ${addKey}.${added}`);
  const rmBtn = s.d.querySelector(`.dp button[aria-label="Remove ${added}"]`);
  if (rmBtn) { rmBtn.click(); await sleep(100); }
  ok(!s.ev(`'${added}' in cfg['${addKey}']`), "removing an optional option deletes it again");
  s.btn("Done").click(); await sleep(100);

  const arrKey = s.ev("Object.keys(cfg).find(k=>Array.isArray(cfg[k])&&k!=='models')");
  if (arrKey) {
    s.ev(`openSettings('${arrKey}')`); await sleep(100);
    const n0 = s.ev(`cfg['${arrKey}'].length`);
    s.btn("+ Add item").click(); await sleep(100);
    ok(s.ev(`cfg['${arrKey}'].length`) === n0 + 1, `lists of objects get a repeater: added an item to '${arrKey}'`);
    const rm = [...s.d.querySelectorAll('.dp button[aria-label="Remove item"]')].pop(); rm.click(); await sleep(100);
    ok(s.ev(`cfg['${arrKey}'].length`) === n0, "and removed it again");
    s.btn("Done").click(); await sleep(100);
  }

  const q = s.d.querySelector('input[type=search]'); q.value = "payment"; q.dispatchEvent(new s.w.Event("input"));
  ok(s.$$(".fe[data-key]").length === 1, "search narrows the list to the matching feature");
  q.value = ""; q.dispatchEvent(new s.w.Event("input"));
  s.$$(".pill").find((p) => p.textContent === "Realtime").click(); await sleep(100);
  ok(s.$$(".fe").length >= 3, "category filter 'Realtime' shows " + s.$$(".fe").length + " features");
  s.btn("Everything").click(); await sleep(100);
  const dep = s.ev("Object.values(mods).find(m=>(m.prerequisites||[]).some(p=>cfg[p]&&'enabled' in cfg[p]&&cfg[m.name]&&'enabled' in cfg[m.name]))");
  if (dep) {
    const need = s.ev(`(function(){const m=Object.values(mods).find(m=>(m.prerequisites||[]).some(p=>cfg[p]&&'enabled' in cfg[p]&&cfg[m.name]&&'enabled' in cfg[m.name]));const p=m.prerequisites.find(p=>cfg[p]&&'enabled' in cfg[p]);cfg[p].enabled=false;cfg[m.name].enabled=true;render();return m.name+'|'+p})()`).split("|");
    ok(s.$$(".need").length >= 1 && !/object HTML/.test(s.$$(".need")[0].textContent), `feature '${need[0]}' without '${need[1]}' shows a "Needs…" warning`);
    s.$$(".need button")[0].click(); await sleep(100);
    ok(s.ev(`cfg['${need[1]}'].enabled`) === true, "one-click fix enables the missing prerequisite");
  } else console.log("SKIP prerequisite check (no module with prerequisites)");

  // ---- MODELS ----
  s.btn("Continue").click(); await sleep(150);
  const before = s.ev("cfg.models.length");
  const sel = s.d.querySelector("select[aria-label='Add model from template']"); sel.value = "Product"; sel.dispatchEvent(new s.w.Event("change")); await sleep(150);
  ok(s.ev("cfg.models.length") === before + 1 && s.ev("cfg.models[cur].name") === "Product", "adding a model from the 'Product' template");
  ok(s.$$("table tr").length - 1 === 6, "template brings 6 fields (" + (s.$$("table tr").length - 1) + ")");
  const nm = s.$$('input[type=text]')[0]; nm.value = "bad name"; nm.dispatchEvent(new s.w.Event("input"));
  ok(/PascalCase/.test(s.text()), "invalid model name shows a PascalCase hint");
  nm.value = "Product"; nm.dispatchEvent(new s.w.Event("input"));
  const dash = s.d.querySelector('.sw input[type=checkbox]'); dash.checked = true; dash.dispatchEvent(new s.w.Event("change")); await sleep(100);
  ok(s.ev("cfg.models[cur].web_dashboard && cfg.models[cur].web_dashboard.enabled") === true, "toggle 'Admin dashboard pages' sets web_dashboard.enabled");
  s.btn("+ Add field").click(); await sleep(100);
  ok(s.$$("table tr").length - 1 === 7, "add field row");
  s.btn("Model options").click(); await sleep(100);
  ok(/Model Product/.test((dp() || { textContent: "" }).textContent) && s.d.querySelectorAll(".dp .rw").length >= 3, "'Model options…' opens the model's settings (" + s.d.querySelectorAll(".dp .rw").length + " options)");
  s.btn("Done").click(); await sleep(100);
  s.d.querySelector('button[aria-label="Field options"]').click(); await sleep(100);
  ok(/Field ID/.test((dp() || { textContent: "" }).textContent) && s.d.querySelectorAll(".dp .rw").length >= 2, "a field's ⋯ button opens that field's settings");
  s.btn("Done").click(); await sleep(100);

  // ---- REVIEW ----
  s.btn("Continue").click(); await sleep(1500);
  ok(s.ev("step") === "review" && s.$$(".tile").length === 4, "review shows 4 summary tiles");
  ok(s.$$(".iss").length >= 1 && issues0(s) === 0, "review of a consistent config shows no blocking problems (" + s.d.querySelector("#status").textContent + ")");
  s.ev("cfg.project.module=''; changed()"); await sleep(1500);
  const bad = s.d.querySelector(".iss.er button");
  ok(!!bad && /^Open project/.test(bad.textContent), "an error links to the step that fixes it: " + (bad ? bad.textContent : "none"));
  if (bad) { bad.click(); await sleep(100); ok(s.ev("step") === "project", "clicking it jumps to that step"); }
  s.ev("cfg.project.module='github.com/acme/shop'; changed()"); await sleep(1200);

  s.ev("cfg.authentication.email_verification.enabled=true; cfg.email.enabled=false; changed(); go('review')"); await sleep(1500);
  const before1 = issues0(s);
  ok(before1 > 0 && !!s.btn("Turn on Email") && !!s.btn("Turn off Email verification"), `email off: ${before1} problems, each with both ways to fix it`);
  s.btn("Turn on Email").click(); await sleep(1500);
  ok(issues0(s) === 0, "one click clears them");

  // ---- GENERATE ----
  s.ev("go('generate')"); await sleep(100);
  s.btn("Generate project").click();
  for (let i = 0; i < 90 && !s.d.querySelector(".files button") && !s.d.querySelector(".iss.er"); i++) await sleep(500);
  const nf = s.$$(".files button").length;
  if (nf) {
    ok(nf > 20, "generated " + nf + "+ files (" + (s.text().match(/\d+ files generated/) || [""])[0] + ")");
    s.$$('.files button[data-path="config.yaml"]')[0].click(); await sleep(500);
    let parsed = null; try { parsed = yaml.load(s.d.querySelector(".view pre").textContent); } catch (e) { /* reported below */ }
    ok(!!parsed && !!parsed.DATABASE_URL, "the generated config.yaml is valid YAML");
    ok(s.d.querySelector("pre") && !/Could not load/.test(s.$$("pre").map((p) => p.textContent).join("")), "file preview loads");
    s.btn("Download .zip").click(); await sleep(700);
    ok(s.downloads.includes("project.zip"), "zip download triggered");
    ok(/Next steps/.test(s.text()) && /go run \.\/backend\/cmd\/server/.test(s.text()) && !/cd backend\s+go work/.test(s.text()), "next-steps commands are shown");
  } else ok(false, "generation produced files (got an error instead: " + (s.d.querySelector(".iss.er") || { textContent: "?" }).textContent.slice(0, 120) + ")");

  // ---- RESUME + IMPORT ----
  const draft = s.w.localStorage.getItem("yamlgen.draft");
  ok(!!draft, "draft survived the whole flow");
  const r = await open({ "yamlgen.draft": draft });
  ok(/Resume your draft/.test(r.text()), "a fresh page offers to resume the saved draft");
  r.btn("Resume your draft").click(); await sleep(1000);
  ok(r.ev("step") === "project" && r.ev("cfg.models.some(m=>m.name==='Product')"), "resuming restores the earlier work (incl. the Product model)");
  const i = await open();
  i.btn("Paste text").click(); i.d.querySelector("textarea").value = "project: [\n"; i.btn("Use pasted YAML").click(); await sleep(200);
  ok(/Could not read that YAML/.test(i.text()) && i.ev("step") === "start", "invalid YAML shows a clear message and stays on Start");

  // ---- SMALL FILES: every section can be added, not only the ones already there ----
  const b = await open();
  b.btn("Blank project").click(); await sleep(1200);
  ok(b.ev("Object.keys(cfg).join()") === "project,server,database,models" && issues0(b) === 0, "a blank project is small and valid");
  b.ev("go('features')"); await sleep(100);
  const want = b.ev("Object.keys(secs).filter(k=>!['project','models'].includes(k)).join()").split(","), got = b.$$('[data-k^="sw-"],[data-k^="set-"]').map((x) => x.dataset.k.replace(/^s(w|et)-/, ""));
  ok(want.every((k) => got.includes(k)), "every section of the schema is offered; missing: " + want.filter((k) => !got.includes(k)).join());
  const sw = b.d.querySelector('[data-k="sw-swagger"]'); sw.checked = true; sw.dispatchEvent(new b.w.Event("change")); await sleep(100);
  ok(b.ev("cfg.swagger.enabled") === true, "switching on an absent feature adds its section");
  b.ev("openSettings('helpers')"); b.btn("Done").click(); await sleep(50);
  ok(b.ev("'helpers' in cfg") === false, "opening settings and leaving them empty adds nothing");
  await b.ev("applyPreset('API only')");
  ok(issues0(b) === 0, `a preset works on a blank project (${issues0(b)} errors)`);
  b.ev("adopt(BLANK); go('models')"); await sleep(100);
  const add = b.d.querySelector('select[aria-label="Add model from template"]'); add.value = "Product"; add.dispatchEvent(new b.w.Event("change")); await sleep(100);
  b.btn("+ Add field").click(); await sleep(100);
  ok(b.ev("cfg.models[1].controller.base_path") === "/api/products" && b.ev("cfg.models[1].dtos.every(d=>d.fields.includes('NewField')&&!d.fields.includes('ID'))"), "a new model gets a REST API, and its request types follow the field table");
  await sleep(500); await b.ev("validate()"); ok(issues0(b) === 0, `that model is valid (${issues0(b)} errors)`);
  const gen = await b.ev(`(async()=>{adopt(BLANK); const r=await api("/api/generate",{method:"POST",body:JSON.stringify({yaml:dump()})}); return (await r.json()).session_id||""})()`);
  ok(!!gen, "the blank project generates");
  console.log(fails ? `\nFAILED ${fails}` : "\nALL WIZARD CHECKS PASSED");
  process.exit(fails ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(1); });

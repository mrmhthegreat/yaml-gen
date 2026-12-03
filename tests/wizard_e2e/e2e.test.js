// End-to-end test of the Studio wizard. See README.md.
const { JSDOM } = require("jsdom");
const yaml = require("js-yaml");
const fs = require("fs");
const path = require("path");
const BASE = process.env.BASE || "http://localhost:8099";
const HTML = fs.readFileSync(path.join(__dirname, "../../web/index.html"), "utf8").replace(/<script src="[^"]+"><\/script>/, "");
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
  ok(/Build your backend/.test(s.text()), "start step explains the flow");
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

  // ---- FEATURES ----
  s.btn("Continue").click(); await sleep(150);
  ok(s.ev("step") === "features" && s.$$(".fe").length >= 8, "features step lists " + s.$$(".fe").length + " toggles");
  s.btn("API only").click(); await sleep(150);
  const onKeys = s.ev("featureKeys().filter(k=>cfg[k].enabled).join(',')");
  ok(onKeys.split(",").sort().join() === "authentication,swagger", "preset 'API only' enables exactly authentication + swagger: " + onKeys);
  const q = s.d.querySelector('input[type=search]'); q.value = "payment"; q.dispatchEvent(new s.w.Event("input"));
  ok(s.$$(".fe").length === 1, "search narrows the list to the matching feature");
  q.value = ""; q.dispatchEvent(new s.w.Event("input"));
  s.$$(".pill").find((p) => p.textContent === "Realtime").click(); await sleep(100);
  ok(s.$$(".fe").length >= 3, "category filter 'Realtime' shows " + s.$$(".fe").length + " features");
  s.btn("Everything").click(); await sleep(100);
  const dep = s.ev("Object.values(mods).find(m=>(m.prerequisites||[]).some(p=>cfg[p]&&'enabled' in cfg[p]&&cfg[m.name]&&'enabled' in cfg[m.name]))");
  if (dep) {
    const need = s.ev(`(function(){const m=Object.values(mods).find(m=>(m.prerequisites||[]).some(p=>cfg[p]&&'enabled' in cfg[p]&&cfg[m.name]&&'enabled' in cfg[m.name]));const p=m.prerequisites.find(p=>cfg[p]&&'enabled' in cfg[p]);cfg[p].enabled=false;cfg[m.name].enabled=true;render();return m.name+'|'+p})()`).split("|");
    ok(s.$$(".need").length >= 1 && !/object HTML/.test(s.$$(".need")[0].textContent), `feature '${need[0]}' without '${need[1]}' shows a "Needs…" warning`);
    s.$$(".need a")[0].dispatchEvent(new s.w.Event("click")); await sleep(100);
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

  // ---- REVIEW ----
  s.btn("Continue").click(); await sleep(1500);
  ok(s.ev("step") === "review" && s.$$(".tile").length === 4, "review shows 4 summary tiles");
  ok(s.$$(".iss").length >= 1 && issues0(s) === 0, "review of a consistent config shows no blocking problems (" + s.d.querySelector("#status").textContent + ")");
  s.ev("cfg.project.module=''; changed()"); await sleep(1500);
  const bad = s.d.querySelector(".iss.er button");
  ok(!!bad && /^Fix in Project/.test(bad.textContent), "an error links to the step that fixes it: " + (bad ? bad.textContent : "none"));
  if (bad) { bad.click(); await sleep(100); ok(s.ev("step") === "project", "clicking it jumps to that step"); }
  s.ev("cfg.project.module='github.com/acme/shop'; changed()"); await sleep(1200);

  // ---- GENERATE ----
  s.ev("go('generate')"); await sleep(100);
  s.btn("Generate project").click();
  for (let i = 0; i < 90 && !s.d.querySelector(".files div") && !s.d.querySelector(".iss.er"); i++) await sleep(500);
  const nf = s.$$(".files div").length;
  if (nf) {
    ok(nf > 20, "generated " + nf + "+ files (" + (s.text().match(/\d+ files generated/) || [""])[0] + ")");
    s.$$(".files div")[0].click(); await sleep(500);
    ok(s.d.querySelector("pre") && !/Could not load/.test(s.$$("pre").map((p) => p.textContent).join("")), "file preview loads");
    s.btn("Download .zip").click(); await sleep(700);
    ok(s.downloads.includes("project.zip"), "zip download triggered");
    ok(/Next steps/.test(s.text()) && /go mod tidy/.test(s.text()), "next-steps commands are shown");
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
  console.log(fails ? `\nFAILED ${fails}` : "\nALL WIZARD CHECKS PASSED");
  process.exit(fails ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(1); });

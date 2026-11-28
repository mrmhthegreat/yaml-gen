(function () {
  "use strict";
  var root = document.body.getAttribute("data-root") || "./";
  var $ = function (s, c) { return (c || document).querySelector(s); };
  var $$ = function (s, c) { return Array.prototype.slice.call((c || document).querySelectorAll(s)); };

  /* theme ------------------------------------------------------------------ */
  var tbtn = $("#theme-toggle");
  if (tbtn) tbtn.addEventListener("click", function () {
    var next = document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", next);
    try { localStorage.setItem("theme", next); } catch (e) {}
  });

  /* mobile nav --------------------------------------------------------------- */
  var menu = $("#menu-btn"), scrim = $("#scrim");
  function setNav(open) {
    document.body.classList.toggle("nav-open", open);
    if (menu) menu.setAttribute("aria-expanded", String(open));
    if (scrim) scrim.hidden = !open;
  }
  if (menu) menu.addEventListener("click", function () { setNav(!document.body.classList.contains("nav-open")); });
  if (scrim) scrim.addEventListener("click", function () { setNav(false); });

  /* copy buttons ----------------------------------------------------------- */
  function copyText(text, btn) {
    var done = function () {
      var old = btn.textContent; btn.textContent = "Copied"; btn.classList.add("done");
      setTimeout(function () { btn.textContent = old; btn.classList.remove("done"); }, 1400);
    };
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(done, function () {});
    } else {
      var ta = document.createElement("textarea"); ta.value = text; document.body.appendChild(ta);
      ta.select(); try { document.execCommand("copy"); done(); } catch (e) {} document.body.removeChild(ta);
    }
  }
  $$(".hl").forEach(function (block) {
    var b = document.createElement("button");
    b.type = "button"; b.className = "copy"; b.textContent = "Copy"; b.setAttribute("aria-label", "Copy code");
    b.addEventListener("click", function () { copyText($("pre", block).innerText.replace(/\n$/, ""), b); });
    block.appendChild(b);
  });
  $$(".install .copy").forEach(function (b) {
    b.addEventListener("click", function () { copyText(b.parentNode.getAttribute("data-copy"), b); });
  });
  $$(".terminal .copy").forEach(function (b) {
    b.addEventListener("click", function () { copyText(document.getElementById(b.getAttribute("data-target")).innerText.replace(/\n$/, ""), b); });
  });

  /* table of contents scroll-spy ------------------------------------------------ */
  var tocLinks = $$(".toc a");
  if (tocLinks.length && "IntersectionObserver" in window) {
    var map = {};
    tocLinks.forEach(function (a) { map[a.getAttribute("href").slice(1)] = a; });
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (e.isIntersecting && map[e.target.id]) {
          tocLinks.forEach(function (a) { a.classList.remove("active"); });
          map[e.target.id].classList.add("active");
        }
      });
    }, { rootMargin: "-70px 0px -70% 0px" });
    $$(".prose h2[id], .prose h3[id]").forEach(function (h) { io.observe(h); });
  }

  /* search ---------------------------------------------------------------------- */
  var modal = $("#search-modal"), input = $("#search-input"), list = $("#search-results");
  var index = null, sel = 0, results = [];
  function load() {
    if (index) return Promise.resolve(index);
    return fetch(root + "assets/search-index.json").then(function (r) { return r.json(); })
      .then(function (d) { index = d; return d; }).catch(function () { index = []; return index; });
  }
  function esc(s) { return s.replace(/[&<>"]/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]; }); }
  function score(item, terms) {
    var t = item.title.toLowerCase(), x = item.text.toLowerCase(), s = 0;
    for (var i = 0; i < terms.length; i++) {
      var q = terms[i], hit = false;
      if (t.indexOf(q) === 0) { s += 12; hit = true; } else if (t.indexOf(q) > -1) { s += 8; hit = true; }
      if (x.indexOf(q) > -1) { s += 2; hit = true; }
      if (!hit) return 0;
    }
    return s;
  }
  function snippet(item, terms) {
    if (!item.text) return "";
    var x = item.text, i = x.toLowerCase().indexOf(terms[0]);
    if (i < 0) return x.slice(0, 90);
    var from = Math.max(0, i - 30);
    return (from ? "…" : "") + x.slice(from, from + 100) + "…";
  }
  function render() {
    list.innerHTML = "";
    if (!results.length) {
      list.innerHTML = input.value.trim() ? '<li class="empty">No results</li>' : "";
      return;
    }
    results.forEach(function (r, i) {
      var li = document.createElement("li");
      var terms = input.value.toLowerCase().split(/\s+/).filter(Boolean);
      li.innerHTML = '<a href="' + root + r.url + '"' + (i === sel ? ' class="sel"' : "") + "><strong>" + esc(r.title) + "</strong><small>" + esc(snippet(r, terms)) + "</small></a>";
      list.appendChild(li);
    });
  }
  function run() {
    var terms = input.value.toLowerCase().split(/\s+/).filter(Boolean);
    if (!terms.length) { results = []; return render(); }
    load().then(function (idx) {
      results = idx.map(function (it) { return { it: it, s: score(it, terms) }; })
        .filter(function (r) { return r.s > 0; })
        .sort(function (a, b) { return b.s - a.s; }).slice(0, 8).map(function (r) { return r.it; });
      sel = 0; render();
    });
  }
  function open() { modal.hidden = false; input.value = ""; results = []; render(); input.focus(); load(); }
  function close() { modal.hidden = true; }
  var sbtn = $("#search-open");
  if (sbtn && modal) {
    sbtn.addEventListener("click", open);
    modal.addEventListener("click", function (e) { if (e.target === modal) close(); });
    input.addEventListener("input", run);
    input.addEventListener("keydown", function (e) {
      if (e.key === "ArrowDown") { sel = Math.min(sel + 1, results.length - 1); render(); e.preventDefault(); }
      else if (e.key === "ArrowUp") { sel = Math.max(sel - 1, 0); render(); e.preventDefault(); }
      else if (e.key === "Enter" && results[sel]) { location.href = root + results[sel].url; }
    });
    document.addEventListener("keydown", function (e) {
      var typing = /input|textarea|select/i.test((e.target.tagName || ""));
      if (e.key === "Escape") { close(); setNav(false); }
      else if ((e.key === "/" && !typing) || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k")) { e.preventDefault(); open(); }
    });
  }
})();

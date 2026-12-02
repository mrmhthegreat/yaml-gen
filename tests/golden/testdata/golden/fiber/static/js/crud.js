/* Dashboard behaviour for the generated list / form / detail pages.
   WRITE-ONCE: edit freely, yaml-gen never overwrites this file.
   Reads the #page-config JSON block each page embeds (static part baked from m.yaml; api, base,
   perms and csrf come from the server at request time).
   Requests go to the dashboard's own session-authenticated JSON endpoints (/_data/...), which call
   the same controllers as the REST API. Writes send the CSRF token in the X-CSRFToken header. */
(function () {
  "use strict";
  function config() {
    var el = document.getElementById("page-config");
    try { return JSON.parse(el ? el.textContent : "{}"); } catch (e) { return {}; }
  }
  function perms(c) {
    try { return typeof c.perms === "string" ? JSON.parse(c.perms || "{}") : (c.perms || {}); } catch (e) { return {}; }
  }
  // Server enforces permissions; this only hides buttons. Unknown permission sets stay permissive.
  function allowed(c, action) {
    var p = perms(c), prefix = (c.s.perm || "") + ".", keys = Object.keys(p).filter(function (k) { return k.indexOf(prefix) === 0; });
    if (!keys.length) return true;
    return !!(p[prefix + action] || p[prefix + "manage"] || p[prefix + action + ".own"]);
  }
  async function call(c, method, url, body) {
    var h = { Accept: "application/json" };
    if (body !== undefined) h["Content-Type"] = "application/json";
    if (c.csrf) h["X-CSRFToken"] = c.csrf;
    var res = await fetch(url, { method: method, headers: h, credentials: "same-origin", body: body !== undefined ? JSON.stringify(body) : undefined });
    var type = res.headers && res.headers.get ? (res.headers.get("content-type") || "") : "application/json";
    // The session middleware redirects to the login page when the session is gone.
    if (res.redirected && type.indexOf("json") < 0) {
      window.location.href = res.url;
      throw new Error("Your session has expired — signing you out…");
    }
    var data = null;
    try { data = await res.json(); } catch (e) { /* empty body */ }
    if (!res.ok) {
      var err = new Error((data && (data.error || data.message)) || ("Request failed (" + res.status + ")"));
      err.status = res.status; err.data = data;
      if (res.status === 401) err.message = "Your session has expired — please sign in again.";
      throw err;
    }
    return data;
  }
  function record(d) { return d && d.data && typeof d.data === "object" && !Array.isArray(d.data) ? d.data : d; }
  function cell(row, key, kind) {
    var v = row ? row[key] : undefined;
    if (v === null || v === undefined || v === "") return "—";
    if (kind === "bool") return v ? "Yes" : "No";
    if (kind === "time") { var d = new Date(v); return isNaN(d) ? String(v) : d.toLocaleString(); }
    if (typeof v === "object") return JSON.stringify(v);
    return String(v);
  }
  function toLocalInput(v) {
    var d = new Date(v); if (isNaN(d)) return "";
    var pad = function (n) { return String(n).padStart(2, "0"); };
    return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()) + "T" + pad(d.getHours()) + ":" + pad(d.getMinutes());
  }
  function recordId() { var m = location.pathname.match(/\/([^/]+)\/(?:edit|get)\/?$/); return m ? decodeURIComponent(m[1]) : ""; }

  document.addEventListener("alpine:init", function () {
    Alpine.data("dashboardShell", function () {
      var c = config();
      return { sidebarToggle: false, selected: (c.s && c.s.model) || "", page: (c.s && c.s.model) || "", perms: perms(c),
        trans: { dashboard: "Dashboard", menu: "Menu" } };
    });

    Alpine.data("crudList", function () {
      var c = config();
      return { rows: [], page: 1, pageSize: 20, hasMore: false, search: "", sortBy: "", sortDir: "asc", loading: false, error: "",
        base: c.base, idKey: c.s.idKey || "id", cell: cell,
        can: function (a) { return allowed(c, a); },
        load: async function () {
          this.loading = true; this.error = "";
          try {
            var q = new URLSearchParams({ page: this.page, page_size: this.pageSize });
            if (this.search) q.set("search", this.search);
            if (this.sortBy) { q.set("sort_by", this.sortBy); q.set("sort_dir", this.sortDir); }
            var d = await call(c, "GET", c.api + "?" + q.toString());
            this.rows = Array.isArray(d) ? d : (d.data || d.items || []);
            this.hasMore = !!d.has_more || (d.total != null && this.page * this.pageSize < d.total);
          } catch (e) { this.error = e.message; } finally { this.loading = false; }
        },
        next: function () { if (this.hasMore) { this.page++; this.load(); } },
        prev: function () { if (this.page > 1) { this.page--; this.load(); } },
        sort: function (col) { this.sortDir = this.sortBy === col && this.sortDir === "asc" ? "desc" : "asc"; this.sortBy = col; this.page = 1; this.load(); },
        remove: async function (id) {
          if (!window.confirm("Delete this record?")) return;
          try { await call(c, "DELETE", c.api + "/" + encodeURIComponent(id)); await this.load(); } catch (e) { this.error = e.message; }
        } };
    });

    Alpine.data("crudForm", function () {
      var c = config(), s = c.s;
      return { values: {}, errors: {}, error: "", saving: false, id: recordId(),
        init: async function () {
          var self = this;
          s.fields.forEach(function (f) { self.values[f.json] = f.input === "checkbox" ? false : ""; });
          if (s.mode !== "edit") return;
          try {
            var r = record(await call(c, "GET", c.api + "/" + encodeURIComponent(this.id)));
            s.fields.forEach(function (f) {
              var v = r[f.json]; if (v === undefined || v === null) return;
              if (f.input === "json") self.values[f.json] = JSON.stringify(v, null, 2);
              else if (f.input === "list") self.values[f.json] = [].concat(v).join(", ");
              else if (f.input === "datetime") self.values[f.json] = toLocalInput(v);
              else self.values[f.json] = v;
            });
          } catch (e) { this.error = e.message; }
        },
        payload: function () {
          var out = {}, self = this; this.errors = {};
          s.fields.forEach(function (f) {
            var v = self.values[f.json];
            if (f.input === "checkbox") { out[f.json] = !!v; return; }
            if (v === "" || v === undefined || v === null) { if (f.required) self.errors[f.json] = "Required"; return; }
            try {
              if (f.input === "number") out[f.json] = Number(v);
              else if (f.input === "datetime") out[f.json] = new Date(v).toISOString();
              else if (f.input === "list") out[f.json] = String(v).split(",").map(function (x) { return x.trim(); }).filter(Boolean);
              else if (f.input === "json") out[f.json] = JSON.parse(v);
              else out[f.json] = v;
            } catch (e) { self.errors[f.json] = "Invalid value"; }
          });
          return out;
        },
        save: async function () {
          this.error = ""; var body = this.payload();
          if (Object.keys(this.errors).length) return;
          this.saving = true;
          try {
            if (s.mode === "edit") await call(c, "PATCH", c.api + "/" + encodeURIComponent(this.id), body);
            else await call(c, "POST", c.api, body);
            window.location.href = c.base;
          } catch (e) {
            this.error = e.message;
            var fe = e.data && (e.data.errors || e.data.fields);
            if (fe && typeof fe === "object") this.errors = fe;
          } finally { this.saving = false; }
        } };
    });

    Alpine.data("crudShow", function () {
      var c = config();
      return { record: {}, error: "", id: recordId(), base: c.base, cell: cell,
        can: function (a) { return allowed(c, a); },
        init: async function () {
          try { this.record = record(await call(c, "GET", c.api + "/" + encodeURIComponent(this.id))); } catch (e) { this.error = e.message; }
        } };
    });
  });
})();

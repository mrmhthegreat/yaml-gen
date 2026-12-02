// Package docgen builds the configuration reference (web/docs.html) from the annotated
// example m.yaml. Because CI validates that m.yaml, every option documented here is real,
// and a module added to m.yaml shows up in the reference automatically.
package docgen

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Option is one documented key.
type Option struct {
	Path     string
	Type     string
	Status   string // "required" | "optional" | ""
	Default  string
	Choices  string
	Desc     string
	Example  string
	Children int
}

// Section is one top-level module of m.yaml.
type Section struct {
	Name    string
	Desc    string
	Default string
	Options []Option
	Snippet string
}

// Descriptions are the one-line summaries shown in the sidebar and section headers.
// A test fails when a module has none, so new modules cannot ship undocumented.
var Descriptions = map[string]string{
	"project": "Module path, output folder, framework and the user model.", "session": "Cookie / session store for browser logins.",
	"email": "SMTP sending and verification mails.", "i18n": "Translations and locale detection.",
	"template_engine": "HTML template engine for dashboard pages.", "static_files": "Serving static assets.",
	"server": "HTTP server limits and timeouts.", "features": "Feature toggles.", "database": "PostgreSQL connection and pool.",
	"redis": "Redis for OTP, RBAC cache and sessions.", "swagger": "OpenAPI documentation.",
	"share": "Layers shared between services through a separate module.", "authentication": "Email/password, OTP and social login.",
	"middleware": "Built-in and custom middleware.", "rbac": "Roles, permissions and the admin controller.",
	"enums": "Reusable enum types.", "structs": "Reusable JSON struct types.", "models": "Tables, fields, relations, DTOs, endpoints and dashboard pages.",
	"imap": "Mailbox integration.", "storage": "File storage providers.", "chat": "Realtime and support chat.",
	"fcm": "Firebase push notifications.", "notifications": "In-app and push notifications.", "websocket": "WebSocket hub.",
	"queue": "Background jobs.", "webhooks": "Outgoing webhooks.", "sse": "Server-Sent Events.",
	"seo": "Titles, descriptions, canonical, Open Graph, Twitter cards and JSON-LD.", "cron": "Scheduled jobs.",
	"ci": "Generated GitHub workflows.", "security": "Hardening and rate limits.", "deployment": "Load balancer and deployment files.",
	"observability": "Metrics, logs and traces.", "payment": "Payment providers.",
}

var (
	durationRe = regexp.MustCompile(`^\d+(\.\d+)?(ns|us|µs|ms|s|m|h)$`)
	markerRe   = regexp.MustCompile(`^\[(REQUIRED|OPTIONAL|COMPULSORY|C|O)\]\s*`)
	defaultRe  = regexp.MustCompile(`\[D:\s*([^\]]*)\]`)
)

// Parse reads m.yaml and returns its sections in file order.
func Parse(src []byte) ([]Section, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("docgen: m.yaml is not a mapping")
	}
	lines := strings.Split(string(src), "\n")
	top := doc.Content[0].Content
	var out []Section
	for i := 0; i+1 < len(top); i += 2 {
		k, v := top[i], top[i+1]
		sec := Section{Name: k.Value, Desc: Descriptions[k.Value]}
		_, _, def, _ := splitComment(k.HeadComment + "\n" + k.LineComment + "\n" + v.LineComment)
		sec.Default = def
		walk(&sec, k.Value, v, 0)
		end := len(lines)
		if i+2 < len(top) {
			end = top[i+2].Line - 1
		}
		sec.Snippet = snippet(lines, k.Line-1, end)
		out = append(out, sec)
	}
	return out, nil
}

func walk(sec *Section, prefix string, n *yaml.Node, depth int) {
	if depth > 5 || len(sec.Options) > 600 {
		return
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			status, desc, def, choices := splitComment(k.HeadComment + "\n" + k.LineComment + "\n" + v.LineComment)
			opt := Option{Path: prefix + "." + k.Value, Type: typeOf(v), Status: status, Default: def, Choices: choices, Desc: desc, Example: example(v)}
			opt.Children = len(v.Content)
			sec.Options = append(sec.Options, opt)
			walk(sec, opt.Path, v, depth+1)
		}
	case yaml.SequenceNode:
		if len(n.Content) > 0 && n.Content[0].Kind == yaml.MappingNode {
			walk(sec, prefix+"[]", n.Content[0], depth+1)
		}
	}
}

func typeOf(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "object"
	case yaml.SequenceNode:
		if len(n.Content) > 0 && n.Content[0].Kind == yaml.MappingNode {
			return "list of objects"
		}
		return "list"
	case yaml.ScalarNode:
		switch n.Tag {
		case "!!bool":
			return "bool"
		case "!!int":
			return "integer"
		case "!!float":
			return "number"
		case "!!null":
			return "any"
		}
		if durationRe.MatchString(n.Value) {
			return "duration"
		}
	}
	return "string"
}

func example(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		v := n.Value
		if len(v) > 48 {
			v = v[:45] + "…"
		}
		return v
	}
	return ""
}

// splitComment pulls the annotation conventions out of a comment block.
func splitComment(c string) (status, desc, def, choices string) {
	var parts []string
	for _, ln := range strings.Split(c, "\n") {
		ln = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "#"))
		if ln == "" {
			continue
		}
		switch {
		case strings.HasPrefix(ln, "Choices:"):
			choices = strings.TrimSpace(strings.TrimPrefix(ln, "Choices:"))
			continue
		case strings.HasPrefix(ln, "Codebase Default:"):
			def = strings.Trim(strings.TrimSpace(strings.TrimPrefix(ln, "Codebase Default:")), `"`)
			continue
		}
		if m := markerRe.FindStringSubmatch(ln); m != nil {
			if strings.HasPrefix(m[1], "R") || m[1] == "C" || strings.HasPrefix(m[1], "COMP") {
				status = "required"
			} else {
				status = "optional"
			}
			ln = markerRe.ReplaceAllString(ln, "")
		}
		if m := defaultRe.FindStringSubmatch(ln); m != nil {
			def = strings.TrimSpace(m[1])
			ln = strings.TrimSpace(defaultRe.ReplaceAllString(ln, ""))
		}
		if ln != "" {
			parts = append(parts, ln)
		}
	}
	return status, strings.Join(parts, " "), def, choices
}

func snippet(lines []string, from, to int) string {
	var out []string
	for i := from; i < to && i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if j := strings.Index(lines[i], "  #"); j > 0 {
			lines[i] = strings.TrimRight(lines[i][:j], " ")
		}
		out = append(out, lines[i])
		if len(out) == 28 {
			out = append(out, "  # … see m.yaml for the full section")
			break
		}
	}
	return strings.Join(out, "\n")
}

// RenderHTML produces the self-contained reference page.
func RenderHTML(secs []Section) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(pageHead)
	b.WriteString(`<nav id="nav"><input id="q" type="search" placeholder="Search options…" aria-label="Search options">`)
	for _, s := range secs {
		fmt.Fprintf(&b, `<a href="#%s">%s<small>%d</small></a>`, e(s.Name), e(s.Name), len(s.Options))
	}
	b.WriteString(`</nav><main>`)
	for _, s := range secs {
		fmt.Fprintf(&b, `<section id="%s"><h2>%s</h2>`, e(s.Name), e(s.Name))
		if s.Desc != "" {
			fmt.Fprintf(&b, `<p class="d">%s</p>`, e(s.Desc))
		}
		if len(s.Options) == 0 {
			b.WriteString(`</section>`)
			continue
		}
		b.WriteString(`<div class="t"><table><thead><tr><th>Option</th><th>Type</th><th></th><th>Default</th><th>Description</th></tr></thead><tbody>`)
		for _, o := range s.Options {
			desc := e(o.Desc)
			if o.Choices != "" {
				desc += fmt.Sprintf(` <span class="c">Choices: %s</span>`, e(o.Choices))
			}
			def := o.Default
			if def == "" {
				def = "—"
			}
			fmt.Fprintf(&b, `<tr data-s="%s"><td><code>%s</code></td><td>%s</td><td><i class="%s">%s</i></td><td><code>%s</code></td><td>%s</td></tr>`,
				e(strings.ToLower(o.Path+" "+o.Desc)), e(o.Path), e(o.Type), e(o.Status), e(o.Status), e(def), desc)
		}
		b.WriteString(`</tbody></table></div>`)
		if s.Snippet != "" {
			fmt.Fprintf(&b, `<details><summary>Example</summary><pre><code>%s</code></pre></details>`, e(s.Snippet))
		}
		b.WriteString(`</section>`)
	}
	b.WriteString(`</main></div>` + pageFoot)
	return b.String()
}

const pageHead = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>yaml-gen Documentation</title>
<!-- Code generated by cmd/refgen from m.yaml. DO NOT EDIT — run "make reference". -->
<style>
:root{--bg:#fff;--fg:#0f172a;--mut:#64748b;--ln:#e2e8f0;--card:#f8fafc;--ac:#4f46e5}
@media(prefers-color-scheme:dark){:root{--bg:#0b1020;--fg:#e2e8f0;--mut:#94a3b8;--ln:#1e293b;--card:#111832;--ac:#818cf8}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
header{display:flex;gap:16px;align-items:center;padding:0 20px;height:54px;border-bottom:1px solid var(--ln);position:sticky;top:0;background:var(--bg);z-index:3}
header b{font-size:17px}header a{color:var(--mut);text-decoration:none;margin-left:auto}
.wrap{display:grid;grid-template-columns:230px 1fr;max-width:1280px;margin:0 auto}
#nav{position:sticky;top:54px;align-self:start;height:calc(100vh - 54px);overflow:auto;padding:14px;border-right:1px solid var(--ln)}
#nav input{width:100%;padding:8px 10px;margin-bottom:8px;border:1px solid var(--ln);border-radius:8px;background:var(--card);color:var(--fg)}
#nav a{display:flex;justify-content:space-between;padding:5px 8px;border-radius:6px;color:var(--fg);text-decoration:none;font-size:14px}
#nav a:hover{background:var(--card)}#nav small{color:var(--mut)}
main{padding:24px 28px;min-width:0}section{margin-bottom:38px;scroll-margin-top:70px}h2{margin:0 0 4px;font-size:22px}
.d{color:var(--mut);margin:0 0 12px}.t{overflow-x:auto;border:1px solid var(--ln);border-radius:10px}
table{border-collapse:collapse;width:100%;font-size:13.5px}th,td{padding:7px 10px;text-align:left;vertical-align:top;border-bottom:1px solid var(--ln)}
th{background:var(--card);color:var(--mut);font-weight:600}code{font:12.5px ui-monospace,Menlo,monospace}
i{font-style:normal;font-size:11px;padding:1px 7px;border-radius:99px}i.required{background:#fee2e2;color:#b91c1c}i.optional{background:var(--card);color:var(--mut)}
.c{color:var(--ac);font-size:12.5px}details{margin-top:10px}summary{cursor:pointer;color:var(--ac)}
pre{background:#0b1020;color:#e2e8f0;padding:14px;border-radius:10px;overflow:auto}
@media(max-width:800px){.wrap{grid-template-columns:1fr}#nav{position:static;height:auto;display:flex;flex-wrap:wrap;gap:4px;border:0}#nav input{flex:1 1 100%}}
</style></head><body>
<header><b>yaml-gen</b><span>Configuration reference</span><a href="/">&larr; Back to GUI</a></header>
<div class="wrap">`

const pageFoot = `<script>
(function(){var q=document.getElementById("q");q.addEventListener("input",function(){var v=q.value.toLowerCase().trim();
document.querySelectorAll("section").forEach(function(s){var any=false;s.querySelectorAll("tbody tr").forEach(function(r){var m=!v||r.dataset.s.indexOf(v)>-1;r.style.display=m?"":"none";if(m)any=true});
s.style.display=any||!v||s.id.indexOf(v)>-1?"":"none"})})})();
</script></body></html>
`

package generator

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"strings"
	"testing"

	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

func runtimeFuncs() template.FuncMap {
	return template.FuncMap{
		"dict": func(kv ...any) (map[string]any, error) {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[kv[i].(string)] = kv[i+1]
			}
			return m, nil
		},
		"safe":  func(s string) template.HTML { return template.HTML(s) },
		"lower": strings.ToLower,
	}
}

func render(t *testing.T, files []string, name string, data any) string {
	t.Helper()
	tpl := template.New("root").Funcs(runtimeFuncs())
	for i, f := range files {
		if _, err := tpl.New(fmt.Sprintf("f%d", i)).Parse(f); err != nil {
			t.Fatalf("parse: %v", err)
		}
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		t.Fatalf("execute %s: %v", name, err)
	}
	return buf.String()
}

func TestSEOTemplates(t *testing.T) {
	cfg := &modules.SEO{
		Enabled: true, SiteName: "Acme", BaseURL: "https://acme.test/", DefaultTitle: "Acme — build faster",
		TitleTemplate: "%s | Acme", DefaultDescription: `Say "hi" <b>`, DefaultImage: "/static/og.png",
		TwitterHandle: "@acme", ThemeColor: "#4f46e5", Locale: "en_GB",
		Organization: &modules.SEOOrganization{Name: "Acme", Logo: "https://acme.test/logo.png", SameAs: []string{"https://x.com/acme"}},
		Pages:        map[string]modules.SEOPage{"pricing": {Title: "Pricing", Description: "Plans", Path: "/pricing", Robots: "index,follow"}},
	}
	src := renderSEOTemplates(cfg, "x/backend")

	out := render(t, []string{src}, "seo/pricing", nil)
	for _, want := range []string{
		"<title>Pricing | Acme</title>",
		`<meta name="description" content="Plans">`,
		`<link rel="canonical" href="https://acme.test/pricing">`,
		`<meta property="og:image" content="https://acme.test/static/og.png">`,
		`<meta name="twitter:site" content="@acme">`,
		`<meta property="og:locale" content="en_GB">`,
		`"@type":"Organization"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("seo/pricing missing %q\n%s", want, out)
		}
	}

	// default page: default title (no template applied), description is HTML-escaped (no injection)
	def := render(t, []string{src}, "seo/default", nil)
	if !strings.Contains(def, "<title>Acme — build faster</title>") {
		t.Errorf("default title wrong:\n%s", def)
	}
	if strings.Contains(def, "<b>") || !strings.Contains(def, "&lt;b&gt;") {
		t.Errorf("description not escaped:\n%s", def)
	}
	// built-in auth page keeps noindex and applies title template
	si := render(t, []string{src}, "seo/signin", nil)
	if !strings.Contains(si, "<title>Sign in | Acme</title>") || !strings.Contains(si, `content="noindex,follow"`) {
		t.Errorf("signin wrong:\n%s", si)
	}
	// runtime override via the component directly (dynamic page)
	dyn := render(t, []string{src}, "ui/seo", map[string]any{"Title": "My post", "Path": "/p/1"})
	if !strings.Contains(dyn, "<title>My post | Acme</title>") || !strings.Contains(dyn, "https://acme.test/p/1") {
		t.Errorf("dynamic override wrong:\n%s", dyn)
	}
}

func TestSEODisabledIsNoindex(t *testing.T) {
	src := renderSEOTemplates(nil, "x/backend")
	out := render(t, []string{src}, "seo/default", nil)
	if !strings.Contains(out, `content="noindex,nofollow"`) {
		t.Errorf("disabled SEO must be noindex:\n%s", out)
	}
	if strings.Contains(out, "application/ld+json") {
		t.Error("no JSON-LD when disabled")
	}
}

func TestComponentsRender(t *testing.T) {
	raw, err := os.ReadFile("../../templates/html/components/components.html.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	f := []string{string(raw)}
	cases := []struct {
		name string
		data map[string]any
		want []string
	}{
		{"ui/button", map[string]any{"Label": "Save", "Type": "submit"}, []string{`type="submit"`, ">Save</button>", "bg-brand-500"}},
		{"ui/button", map[string]any{"Label": "Del", "Variant": "danger", "Click": "remove()"}, []string{`@click="remove()"`, "bg-error-500"}},
		{"ui/link_button", map[string]any{"Label": "New", "Href": "/admin/post/new"}, []string{`href="/admin/post/new"`, ">New</a>"}},
		{"ui/badge", map[string]any{"Label": "Active", "Color": "success"}, []string{"bg-success-50", ">Active<"}},
		{"ui/nav_item", map[string]any{"Href": "/admin/post/", "Key": "Post", "Page": "Post", "Label": "Posts", "Perms": "perms['post.view']", "Icon": `<path d="M1 1"/>`},
			[]string{`<path d="M1 1"/>`, `selected === 'Post'`, `page === 'Post'`, ">Posts</span>", "x-show="}},
		{"ui/table_actions", map[string]any{"Base": "/admin/post", "ID": 42, "Perm": "post"}, []string{`href="/admin/post/42/edit"`, "deleteRow('42')", "perms['post.manage']"}},
	}
	for _, c := range cases {
		out := render(t, f, c.name, c.data)
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s missing %q\n%s", c.name, w, out)
			}
		}
	}
}

func TestSidebarIncludesGeneratedMenu(t *testing.T) {
	sb, _ := os.ReadFile("../../templates/html/dashboard/sidebar.html.tmpl")
	if !strings.Contains(string(sb), `{{template "dashboard/menu" .}}`) {
		t.Fatal("sidebar must include the generated dashboard/menu (models are known at generation time, not at runtime)")
	}
	if strings.Contains(string(sb), "$.Models") || strings.Contains(string(sb), "range $model") {
		t.Fatal("sidebar must not loop over models at runtime — they do not exist in the page context")
	}
}

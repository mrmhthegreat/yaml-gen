// Command docs builds the yaml-gen documentation site into ./site.
//
//	go run ./cmd/docs            # build
//	go run ./cmd/docs --serve    # build and serve on :8000
//
// Inputs
//
//	docs/content/*.md      documentation pages (front matter: title, description)
//	docs/templates/*.html  page layouts (Go html/template; _*.html are partials)
//	docs/assets/*          CSS / JS / images, copied as-is
//	web/docs.html          interactive configuration reference (copied to /reference/)
//
// This command replaced scripts/build-docs.py so the whole toolchain is Go:
// markdown via goldmark, syntax highlighting via chroma, templates via
// html/template.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var (
	repoURL = "https://github.com/mrmhthegreat/yaml-gen"

	// Sidebar structure: (section title, [page slugs]). "index" is the docs home.
	navDef = []navSection{
		{"Getting started", []string{"index", "getting-started", "installation", "quickstart"}},
		{"Core concepts", []string{"how-it-works", "configuration", "models", "validation"}},
		{"Guides", []string{"recipes", "frameworks", "studio", "ui-kit", "troubleshooting"}},
		{"Reference", []string{"cli", "dependency-matrix"}},
		{"Project", []string{"architecture", "contributing", "releasing"}},
	}
)

type navSection struct {
	Title string
	Slugs []string
}

// Heading is a level-2 heading collected for the page TOC.
type Heading struct {
	ID   string
	Name string
}

// Page is one rendered markdown page.
type Page struct {
	Slug, Title, Description, Source string
	HTML                             template.HTML
	TOC                              []Heading
}

// NavItem is a sidebar link.
type NavItem struct {
	Slug, Title, URL string
}

// NavGroup is a sidebar section. IsRef marks the "Reference" group, which
// gets an extra link to the interactive configuration reference.
type NavGroup struct {
	Title string
	Items []NavItem
	IsRef bool
}

// PageLink is a previous/next pager entry.
type PageLink struct{ Title, URL string }

// Ctx is the data passed to every page template.
type Ctx struct {
	Root, Repo, Title, Description string
	BodyClass, Active              string
	MenuBtn                        bool
	Nav                            []NavGroup
	Page                           *Page
	Current                        string
	Prev, Next                     *PageLink
	EditURL                        string
}

type searchEntry struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`
}

func main() {
	serve := flag.Bool("serve", false, "serve the built site after building")
	port := flag.Int("port", 8000, "port for --serve")
	out := flag.String("out", "site", "output directory")
	flag.Parse()

	if err := build(*out); err != nil {
		fmt.Fprintln(os.Stderr, "docs:", err)
		os.Exit(1)
	}
	if *serve {
		addr := fmt.Sprintf(":%d", *port)
		fmt.Println("serving http://localhost" + addr)
		if err := http.ListenAndServe(addr, http.FileServer(http.Dir(*out))); err != nil {
			fmt.Fprintln(os.Stderr, "docs:", err)
			os.Exit(1)
		}
	}
}

func build(outDir string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	docs := filepath.Join(cwd, "docs")
	out := filepath.Join(cwd, outDir)

	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}

	partials, err := filepath.Glob(filepath.Join(docs, "templates", "_*.html"))
	if err != nil {
		return err
	}

	// ---- load and render pages -------------------------------------------
	files, err := filepath.Glob(filepath.Join(docs, "content", "*.md"))
	if err != nil {
		return err
	}
	sort.Strings(files)

	pages := map[string]*Page{}
	slugs := make([]string, 0, len(files)) // sorted, deterministic order
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		meta, body := splitFrontMatter(string(raw))
		page := &Page{
			Slug:        strings.TrimSuffix(filepath.Base(f), ".md"),
			Title:       meta["title"],
			Description: meta["description"],
			Source:      "docs/content/" + filepath.Base(f),
		}
		page.HTML, page.TOC, err = renderMarkdown(body)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		if page.Title == "" {
			// fall back to the first "# " heading so a page without
			// frontmatter still gets a human-readable sidebar title
			page.Title = firstH1(body)
			if page.Title == "" {
				page.Title = page.Slug
			}
		}
		pages[page.Slug] = page
		slugs = append(slugs, page.Slug)
	}

	ordered := make([]string, 0)
	for _, sec := range navDef {
		ordered = append(ordered, sec.Slugs...)
	}
	var missing []string
	for _, s := range ordered {
		if _, ok := pages[s]; !ok {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("nav lists pages with no matching .md file in docs/content: %v", missing)
	}

	// Pages present in docs/content but not listed in navDef are appended
	// under a trailing "More" group (with a warning) instead of failing the
	// build, so dropping in a new page never blocks docs generation.
	listed := make(map[string]bool, len(ordered))
	for _, s := range ordered {
		listed[s] = true
	}
	var unlisted []string
	for _, s := range slugs {
		if !listed[s] {
			unlisted = append(unlisted, s)
		}
	}

	nav := make([]NavGroup, 0, len(navDef)+1)
	for _, sec := range navDef {
		g := NavGroup{Title: sec.Title, IsRef: sec.Title == "Reference"}
		for _, s := range sec.Slugs {
			g.Items = append(g.Items, NavItem{Slug: s, Title: pages[s].Title, URL: pageURL(s)})
		}
		nav = append(nav, g)
	}
	if len(unlisted) > 0 {
		fmt.Fprintf(os.Stderr, "docs: warning: %d page(s) not in nav, appended under \"More\": %v\n", len(unlisted), unlisted)
		g := NavGroup{Title: "More"}
		for _, s := range unlisted {
			g.Items = append(g.Items, NavItem{Slug: s, Title: pages[s].Title, URL: pageURL(s)})
		}
		nav = append(nav, g)
		ordered = append(ordered, unlisted...)
	}

	renderFile := func(tplFile, outName string, ctx Ctx) error {
		t, err := parseTemplate(docs, tplFile, tplFile, partials)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := t.ExecuteTemplate(&buf, tplFile, ctx); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, outName), buf.Bytes(), 0o644)
	}

	// ---- docs pages --------------------------------------------------------
	var searchIndex []searchEntry
	for i, slug := range ordered {
		p := pages[slug]
		url := pageURL(slug)
		depth := strings.Count(url, "/")
		root := "./"
		if depth > 0 {
			root = strings.Repeat("../", depth)
		}
		ctx := Ctx{
			Root: root, Repo: repoURL,
			Title:       p.Title + " · yaml-gen docs",
			Description: p.Description,
			BodyClass:   "docs-page",
			Active:      "docs",
			MenuBtn:     true,
			Nav:         nav,
			Page:        p,
			Current:     slug,
			EditURL:     fmt.Sprintf("%s/edit/main/%s", repoURL, p.Source),
		}
		if i > 0 {
			ctx.Prev = &PageLink{Title: pages[ordered[i-1]].Title, URL: root + pageURL(ordered[i-1])}
		}
		if i < len(ordered)-1 {
			ctx.Next = &PageLink{Title: pages[ordered[i+1]].Title, URL: root + pageURL(ordered[i+1])}
		}
		dir := filepath.Join(out, filepath.FromSlash(url))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		t, err := parseTemplate(docs, "page.html", "page.html", partials)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := t.ExecuteTemplate(&buf, "page.html", ctx); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), buf.Bytes(), 0o644); err != nil {
			return err
		}

		searchIndex = append(searchIndex, searchEntry{
			Title: p.Title, URL: url,
			Text: truncate(stripTags(string(p.HTML)), 4000),
		})
		for _, h := range p.TOC {
			searchIndex = append(searchIndex, searchEntry{
				Title: p.Title + " › " + h.Name, URL: url + "#" + h.ID,
			})
		}
	}

	// ---- landing page and 404 ---------------------------------------------
	if err := renderFile("home.html", "index.html", Ctx{
		Root: "./", Repo: repoURL,
		Title:       "yaml-gen — Go backends from one YAML file",
		Description: "Describe your backend in one YAML file and generate a complete, compiling Go project.",
		Nav:         nav,
	}); err != nil {
		return err
	}
	if err := renderFile("404.html", "404.html", Ctx{
		Root: "/yaml-gen/", Repo: repoURL,
		Title:       "Page not found · yaml-gen",
		Description: "This page does not exist.",
	}); err != nil {
		return err
	}

	// ---- assets, chroma css, search index ----------------------------------
	if err := copyTree(filepath.Join(docs, "assets"), filepath.Join(out, "assets")); err != nil {
		return err
	}
	css, err := highlightCSS()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "assets", "chroma.css"), []byte(css), 0o644); err != nil {
		return err
	}
	idx, err := json.Marshal(searchIndex)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "assets", "search-index.json"), idx, 0o644); err != nil {
		return err
	}

	// ---- interactive reference from web/docs.html ---------------------------
	refSrc := filepath.Join(cwd, "web", "docs.html")
	if raw, err := os.ReadFile(refSrc); err == nil {
		ref := strings.Replace(string(raw),
			`<a href="/">&larr; Back to GUI</a>`,
			`<a href="../docs/">&larr; Back to documentation</a>`, 1)
		ref = strings.Replace(ref,
			"<title>yaml-gen Documentation</title>",
			"<title>Configuration reference — yaml-gen</title>", 1)
		if err := os.MkdirAll(filepath.Join(out, "reference"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, "reference", "index.html"), []byte(ref), 0o644); err != nil {
			return err
		}
	}

	if err := os.WriteFile(filepath.Join(out, ".nojekyll"), nil, 0o644); err != nil {
		return err
	}
	fmt.Printf("built %d pages + landing + reference -> %s\n", len(ordered), outDir)
	return nil
}

// parseTemplate parses a page template plus the shared partials.
func parseTemplate(docsDir, name, file string, partials []string) (*template.Template, error) {
	tpls := append([]string{filepath.Join(docsDir, "templates", file)}, partials...)
	return template.New(name).ParseFiles(tpls...)
}

// pageURL mirrors the previous builder's URL scheme: the docs home lives at
// /docs/, everything else at /docs/<slug>/.
func pageURL(slug string) string {
	if slug == "index" {
		return "docs/"
	}
	return "docs/" + slug + "/"
}

// firstH1 returns the text of the first "# " heading, or "".
func firstH1(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
	}
	return ""
}

func splitFrontMatter(src string) (map[string]string, string) {
	if strings.HasPrefix(src, "---\n") {
		if i := strings.Index(src[4:], "\n---\n"); i >= 0 {
			meta := map[string]string{}
			for _, line := range strings.Split(src[4:4+i], "\n") {
				if k, v, ok := strings.Cut(line, ":"); ok {
					meta[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
			return meta, src[4+i+5:]
		}
	}
	return map[string]string{}, src
}

var (
	tagRe      = regexp.MustCompile(`<[^>]+>`)
	spaceRe    = regexp.MustCompile(`\s+`)
	headerlink = regexp.MustCompile(`<(h[23]) id="([^"]+)">(.*?)</h[23]>`)
	admonRe    = regexp.MustCompile(`^!!![ \t]+(\w+)(?:[ \t]+"([^"]*)")?[ \t]*$`)
)

var htmlEntities = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ")

func stripTags(html string) string {
	text := spaceRe.ReplaceAllString(tagRe.ReplaceAllString(html, " "), " ")
	return strings.TrimSpace(htmlEntities.Replace(text))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// newMarkdown builds the goldmark pipeline. Raw HTML is trusted (the content
// lives in the same repo) so the <div class="cards"> blocks pass through.
func newMarkdown() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			highlighting.NewHighlighting(
				highlighting.WithFormatOptions(
					chromahtml.WithClasses(true),
					chromahtml.PreventSurroundingPre(true),
				),
				highlighting.WithWrapperRenderer(func(w util.BufWriter, _ highlighting.CodeBlockContext, entering bool) {
					if entering {
						_, _ = w.WriteString("<div class=\"hl\"><pre>")
					} else {
						_, _ = w.WriteString("</pre></div>")
					}
				}),
			),
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
	)
}

// renderMarkdown converts one markdown document (including python-markdown
// style `!!! type "title"` admonitions) to HTML and collects the level-2
// headings for the TOC.
func renderMarkdown(src string) (template.HTML, []Heading, error) {
	md := newMarkdown()
	body, admons := extractAdmonitions(src)
	source := []byte(body)

	doc := md.Parser().Parse(text.NewReader(source))
	var toc []Heading
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if h, ok := n.(*ast.Heading); ok && h.Level == 2 {
				if v, has := h.Attribute([]byte("id")); has {
					if id, is := v.([]byte); is && len(id) > 0 {
						toc = append(toc, Heading{ID: string(id), Name: plainText(h, source)})
					}
				}
			}
		}
		return ast.WalkContinue, nil
	})

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, source, doc); err != nil {
		return "", nil, err
	}
	html := headerlink.ReplaceAllStringFunc(buf.String(), func(m string) string {
		parts := headerlink.FindStringSubmatch(m)
		return fmt.Sprintf(`<%s id="%s">%s<a class="headerlink" href="#%s">#</a></%s>`,
			parts[1], parts[2], parts[3], parts[2], parts[1])
	})

	// restore admonitions rendered recursively
	for _, a := range admons {
		inner, _, err := renderMarkdown(a.body)
		if err != nil {
			return "", nil, err
		}
		html = strings.Replace(html, "<p>"+a.placeholder+"</p>",
			`<div class="admonition `+a.kind+`"><p class="admonition-title">`+a.title+`</p>`+"\n"+string(inner)+"</div>", 1)
	}
	return template.HTML(html), toc, nil
}

// plainText returns the text content of a heading (ignoring inline markup).
func plainText(n ast.Node, source []byte) string {
	var sb strings.Builder
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if t, ok := child.(*ast.Text); ok {
				sb.Write(t.Segment.Value(source))
			}
		}
		return ast.WalkContinue, nil
	})
	return sb.String()
}

type admonition struct {
	kind, title, body, placeholder string
}

// extractAdmonitions rewrites `!!! type "title"` blocks (with 4-space
// indented bodies) into single-word placeholders that survive markdown
// untouched; renderMarkdown swaps them back for rendered HTML.
func extractAdmonitions(src string) (string, []admonition) {
	lines := strings.Split(src, "\n")
	var out []string
	var admons []admonition
	for i := 0; i < len(lines); i++ {
		m := admonRe.FindStringSubmatch(strings.TrimRight(lines[i], "\r"))
		if m == nil {
			out = append(out, lines[i])
			continue
		}
		kind, title := m[1], m[2]
		if title == "" {
			title = strings.ToUpper(kind[:1]) + kind[1:]
		}
		var body []string
		j := i + 1
		for j < len(lines) {
			l := lines[j]
			if strings.TrimSpace(l) == "" {
				k := j + 1
				for k < len(lines) && strings.TrimSpace(lines[k]) == "" {
					k++
				}
				if k < len(lines) && (strings.HasPrefix(lines[k], "    ") || strings.HasPrefix(lines[k], "\t")) {
					body = append(body, l)
					j++
					continue
				}
				break
			}
			if strings.HasPrefix(l, "    ") {
				body = append(body, l[4:])
			} else if strings.HasPrefix(l, "\t") {
				body = append(body, l[1:])
			} else {
				break
			}
			j++
		}
		ph := fmt.Sprintf("YAMLGENADMONITION%dX", len(admons))
		admons = append(admons, admonition{kind: kind, title: title, body: strings.Join(body, "\n"), placeholder: ph})
		out = append(out, ph)
		i = j - 1
	}
	return strings.Join(out, "\n"), admons
}

// highlightCSS generates the chroma stylesheet: light rules scoped to .hl and
// dark rules scoped to [data-theme=dark] .hl.
func highlightCSS() (string, error) {
	f := chromahtml.New(chromahtml.WithClasses(true))
	light, err := styleCSS(f, styles.Get("github"), ".hl")
	if err != nil {
		return "", err
	}
	dark, err := styleCSS(f, styles.Get("github-dark"), `[data-theme=dark] .hl`)
	if err != nil {
		return "", err
	}
	return light + "\n" + dark + "\n", nil
}

func styleCSS(f *chromahtml.Formatter, style *chroma.Style, scope string) (string, error) {
	var buf bytes.Buffer
	if err := f.WriteCSS(&buf, style); err != nil {
		return "", err
	}
	commentRe := regexp.MustCompile(`^/\*[^*]*\*/\s*`)
	var out []string
	for _, line := range strings.Split(buf.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = commentRe.ReplaceAllString(line, "")
		brace := strings.Index(line, "{")
		if brace < 0 {
			continue
		}
		sel := strings.TrimSpace(line[:brace])
		rule := line[brace:]
		// Keep token rules only (.chroma .k etc.); base .chroma / .bg rules are
		// handled by site.css so light/dark surfaces follow the design tokens.
		if sel == ".chroma" || sel == ".bg" || strings.Contains(sel, ".bg ") {
			continue
		}
		sel = strings.ReplaceAll(sel, ".chroma", scope)
		out = append(out, sel+" "+rule)
	}
	return strings.Join(out, "\n") + "\n", nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	// Close errors on the write side matter (flush); surface them.
	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	_, err = io.Copy(out, in)
	return err
}

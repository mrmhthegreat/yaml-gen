// Package docgen builds the configuration reference (web/docs.html) from the annotated
// example m.yaml. Because CI validates that m.yaml, every option documented here is real,
// and a module added to m.yaml shows up in the reference automatically.
package docgen

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"reflect"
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
	Extra    bool // accepted by the loader but absent from the example m.yaml
}

// Section is one top-level module of m.yaml.
type Section struct {
	Name    string
	Desc    string
	Default string
	Options []Option
	Snippet string
}

var (
	durationRe = regexp.MustCompile(`^\d+(\.\d+)?(ns|us|µs|ms|s|m|h)$`)
	markerRe   = regexp.MustCompile(`^\[(REQUIRED|OPTIONAL|COMPULSORY|C|O)\]\s*`)
	defaultRe  = regexp.MustCompile(`\[D:\s*([^\]]*)\]`)
	bannerRe   = regexp.MustCompile(`[─━═=_~*-]{4,}`) // decorative divider comments in m.yaml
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
		sec := Section{Name: k.Value}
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
		if ln == "" || bannerRe.MatchString(ln) {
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

const extraCSS = `\n.choices{color:var(--muted);font-size:12px}\n.choices code{font-family:var(--mono);font-size:11.5px}\ndetails.more{margin:6px 0 18px}\ndetails.more>summary{cursor:pointer;color:var(--accent-text);font-size:12.5px;padding:4px 0}\n`

//go:embed shell/head.html shell/mid.html shell/tail.html curated.json
var assets embed.FS

type curModule struct {
	Title, Subtitle, Pre, Post string
	Example                    *string
}

type curField struct {
	Default, Desc string
	Req           bool
}

type curated struct {
	Groups []struct {
		Label   string
		Modules []struct{ Name, Label string }
	}
	Modules map[string]curModule
	Fields  map[string]curField
}

func loadCurated() (*curated, error) {
	raw, err := assets.ReadFile("curated.json")
	if err != nil {
		return nil, err
	}
	var c curated
	return &c, json.Unmarshal(raw, &c)
}

// Curated returns the module names that have hand-written documentation.
func Curated() map[string]bool {
	c, err := loadCurated()
	out := map[string]bool{}
	if err != nil {
		return out
	}
	for n := range c.Modules {
		out[n] = true
	}
	return out
}

// Load parses m.yaml and completes every section with the options the Go config structs accept
// but the example omits, so the reference is exhaustive and cannot list an option the loader rejects.
func Load(src []byte, types map[string]reflect.Type) ([]Section, error) {
	secs, err := Parse(src)
	if err != nil {
		return nil, err
	}
	for i := range secs {
		t, ok := types[secs[i].Name]
		if !ok {
			continue
		}
		have := map[string]bool{}
		for _, o := range secs[i].Options {
			have[o.Path] = true
		}
		prefix := secs[i].Name
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() == reflect.Slice {
			prefix += "[]"
			t = t.Elem()
		}
		var extra []Option
		structOptions(prefix, t, 0, &extra)
		for _, o := range extra {
			if !have[o.Path] {
				o.Extra = true
				secs[i].Options = append(secs[i].Options, o)
			}
		}
	}
	return secs, nil
}

func yamlType(t reflect.Type) string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Bool:
		return "bool"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if t.Name() == "Duration" {
			return "duration"
		}
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	case reflect.Slice:
		e := t.Elem()
		for e.Kind() == reflect.Pointer {
			e = e.Elem()
		}
		if e.Kind() == reflect.Struct {
			return "list of objects"
		}
		return "list"
	case reflect.Map:
		return "map"
	case reflect.Struct:
		return "object"
	}
	return "any"
}

func structOptions(prefix string, t reflect.Type, depth int, out *[]Option) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || depth > 6 || len(*out) > 800 {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("yaml")
		parts := strings.Split(tag, ",")
		name := parts[0]
		if name == "-" {
			continue
		}
		inline := false
		for _, p := range parts[1:] {
			inline = inline || p == "inline"
		}
		if inline {
			structOptions(prefix, f.Type, depth+1, out)
			continue
		}
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		path := prefix + "." + name
		*out = append(*out, Option{Path: path, Type: yamlType(f.Type)})
		ft := f.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		switch ft.Kind() {
		case reflect.Struct:
			structOptions(path, ft, depth+1, out)
		case reflect.Slice:
			e := ft.Elem()
			for e.Kind() == reflect.Pointer {
				e = e.Elem()
			}
			if e.Kind() == reflect.Struct {
				structOptions(path+"[]", e, depth+1, out)
			}
		}
	}
}

func humanize(p string) string {
	last := p[strings.LastIndexAny(p, ".]")+1:]
	return strings.ReplaceAll(strings.TrimSuffix(last, "_env"), "_", " ")
}

// autoDesc writes a neutral one-liner for options whose meaning follows from a naming convention.
// Anything it cannot say accurately stays empty and is folded under "More options".
func autoDesc(path, typ string) string {
	last := path[strings.LastIndexAny(path, ".]")+1:]
	parent := ""
	if i := strings.LastIndex(path, "."); i > 0 {
		parent = humanize(path[:i])
	}
	switch {
	case last == "enabled":
		if parent == "" {
			return "Turns this feature on or off."
		}
		return "Turns " + parent + " on or off."
	case strings.HasSuffix(last, "_env"):
		return "Name of the environment variable that holds the " + humanize(path) + "."
	case last == "name" && !strings.Contains(path, "[]"):
		return "Name of the " + parent + "."
	case last == "route" || last == "base_path" || last == "path" || last == "endpoint":
		return "URL path used for " + strings.TrimSpace(parent+" "+humanize(path)) + "."
	case strings.HasSuffix(last, "_timeout") || strings.HasSuffix(last, "_ttl") || typ == "duration":
		return "Duration for " + humanize(path) + " (for example 30s or 5 * time.Minute)."
	case strings.HasPrefix(last, "max_"):
		return "Upper limit for " + strings.TrimPrefix(humanize(path), "max ") + "."
	case strings.HasPrefix(last, "min_"):
		return "Lower limit for " + strings.TrimPrefix(humanize(path), "min ") + "."
	}
	return ""
}

func tableFor(rows []Option, cur *curated, required bool) string {
	var main, more strings.Builder
	nMain, nMore := 0, 0
	for _, o := range rows {
		if o.Type == "object" || o.Type == "list of objects" {
			continue // containers: their children are listed instead
		}
		cf, hasCur := cur.Fields[o.Path]
		req := o.Status == "required"
		if hasCur {
			req = cf.Req
		}
		if req != required {
			continue
		}
		desc := html.EscapeString(o.Desc)
		if hasCur && cf.Desc != "" {
			desc = cf.Desc // hand-written HTML
		}
		if desc == "" {
			desc = html.EscapeString(autoDesc(o.Path, o.Type))
		}
		documented := desc != ""
		if o.Choices != "" {
			desc += fmt.Sprintf(` <span class="choices">Choices: <code>%s</code></span>`, html.EscapeString(o.Choices))
		}
		if desc == "" {
			desc = `<span class="empty">&mdash;</span>`
		}
		def := o.Default
		if hasCur && cf.Default != "" {
			def = cf.Default
		}
		defHTML := "&mdash;"
		if def != "" {
			defHTML = html.EscapeString(def)
		}
		badge := `<span class="badge opt">Optional</span>`
		if req {
			badge = `<span class="badge req">Required</span>`
		}
		row := fmt.Sprintf(`<tr><td class="key">%s</td><td class="default">%s</td><td>%s</td><td>%s</td></tr>`,
			html.EscapeString(o.Path), defHTML, desc, badge)
		if documented || hasCur {
			main.WriteString(row)
			nMain++
		} else {
			more.WriteString(row)
			nMore++
		}
	}
	const head = `<table class="fields-table"><thead><tr><th>Field</th><th>Default</th><th>Description</th><th>Required?</th></tr></thead><tbody>`
	var b strings.Builder
	if nMain == 0 && nMore == 0 {
		return `<p class="empty">None.</p>`
	}
	if nMain > 0 {
		b.WriteString(head + main.String() + `</tbody></table>`)
	}
	if nMore > 0 {
		label := "More options"
		if nMain == 0 {
			label = "Options"
		}
		fmt.Fprintf(&b, `<details class="more"><summary>%s (%d, not described yet)</summary>%s%s</tbody></table></details>`, label, nMore, head, more.String())
	}
	return b.String()
}

// RenderHTML produces the self-contained reference page in the project's documentation design.
func RenderHTML(secs []Section) string {
	cur, err := loadCurated()
	if err != nil {
		return "docgen: " + err.Error()
	}
	byName := map[string]Section{}
	for _, s := range secs {
		byName[s.Name] = s
	}
	rd := func(n string) string { b, _ := assets.ReadFile("shell/" + n); return string(b) }
	var b strings.Builder
	b.WriteString(strings.Replace(rd("head.html"), "</style>", extraCSS+"</style>", 1))
	placed := map[string]bool{}
	nav := func(label string, names []struct{ Name, Label string }) {
		fmt.Fprintf(&b, `<div class="nav-group"><div class="nav-label">%s</div>`, html.EscapeString(label))
		for _, m := range names {
			fmt.Fprintf(&b, `<a class="nav-item" data-module="%s" onclick="showModule('%s')">%s</a>`, m.Name, m.Name, html.EscapeString(m.Label))
			placed[m.Name] = true
		}
		b.WriteString(`</div>`)
	}
	for _, g := range cur.Groups {
		var present []struct{ Name, Label string }
		for _, m := range g.Modules {
			if _, ok := byName[m.Name]; ok {
				present = append(present, m)
			}
		}
		nav(g.Label, present)
	}
	var other []struct{ Name, Label string }
	for _, s := range secs {
		if !placed[s.Name] {
			other = append(other, struct{ Name, Label string }{s.Name, s.Name})
		}
	}
	if len(other) > 0 {
		nav("Other", other)
	}
	b.WriteString(rd("mid.html"))
	order := []string{}
	for _, g := range cur.Groups {
		for _, m := range g.Modules {
			order = append(order, m.Name)
		}
	}
	for _, o := range other {
		order = append(order, o.Name)
	}
	for _, name := range order {
		s, ok := byName[name]
		if !ok {
			continue
		}
		m := cur.Modules[name]
		if m.Title == "" {
			m.Title = name
		}
		ex := s.Snippet
		exHTML := html.EscapeString(ex)
		if m.Example != nil {
			exHTML = *m.Example
		}
		fmt.Fprintf(&b, `<div class="module-docs" id="docs-%s" style="display:none"><h2>%s</h2><p class="subtitle">%s</p>`, name, m.Title, m.Subtitle)
		fmt.Fprintf(&b, `<h3>Overview</h3>%s<h3>Required fields</h3>%s<h3>Optional fields</h3>%s%s`, m.Pre, tableFor(s.Options, cur, true), tableFor(s.Options, cur, false), m.Post)
		fmt.Fprintf(&b, `<h3>Example YAML</h3><pre class="yaml">%s</pre></div>`, exHTML)
	}
	b.WriteString("</div>") // closes #content; tail.html closes the .wrap that contains sidebar and content
	b.WriteString(rd("tail.html"))
	return b.String()
}

// SchemaOption is one option in the machine-readable schema served to the Studio wizard.
type SchemaOption struct {
	Path     string `json:"path"`
	Type     string `json:"type"`
	Default  string `json:"default,omitempty"`
	Desc     string `json:"desc,omitempty"`
	Choices  string `json:"choices,omitempty"`
	Required bool   `json:"required"`
}

// SchemaSection groups the options of one module.
type SchemaSection struct {
	Name     string         `json:"name"`
	Title    string         `json:"title"`
	Subtitle string         `json:"subtitle"`
	Options  []SchemaOption `json:"options"`
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

// Schema flattens the merged sections into JSON-friendly options, using the same precedence as the
// reference tables: hand-written text, then m.yaml comments, then naming-convention descriptions.
func Schema(secs []Section) []SchemaSection {
	cur, err := loadCurated()
	if err != nil {
		return nil
	}
	var out []SchemaSection
	for _, s := range secs {
		m := cur.Modules[s.Name]
		ss := SchemaSection{Name: s.Name, Title: m.Title, Subtitle: html.UnescapeString(tagRe.ReplaceAllString(m.Subtitle, ""))}
		if ss.Title == "" {
			ss.Title = s.Name
		}
		for _, o := range s.Options {
			cf, has := cur.Fields[o.Path]
			desc := o.Desc
			if has && cf.Desc != "" {
				desc = html.UnescapeString(tagRe.ReplaceAllString(cf.Desc, ""))
			}
			if desc == "" {
				desc = autoDesc(o.Path, o.Type)
			}
			def := o.Default
			if has && cf.Default != "" {
				def = cf.Default
			}
			req := o.Status == "required"
			if has {
				req = cf.Req
			}
			ss.Options = append(ss.Options, SchemaOption{Path: o.Path, Type: o.Type, Default: def, Desc: strings.TrimSpace(desc), Choices: o.Choices, Required: req})
		}
		out = append(out, ss)
	}
	return out
}

package generator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"text/template"
	"unicode"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// Dashboard pages are built in TWO layers:
//
//	generation time  structure that depends on m.yaml — which columns, which form inputs,
//	                 which menu entries. Templates use [[ ]] delimiters for this.
//	runtime          values and behaviour — rows from the API, permissions, CSRF token.
//	                 Plain {{ }} passes through untouched to the app's own template engine.
//
// Repeated pieces (buttons, badges, menu items, row actions) are runtime components in
// html/templates/components/components.html and are never copied into pages.

type dashModel struct {
	Name, Lower, Plural, BasePath, APIBase string
}

type crudCol struct {
	JSON  string `json:"json"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // text | bool | time | json
}

type crudField struct {
	JSON     string   `json:"json"`
	Label    string   `json:"label"`
	Input    string   `json:"input"` // text | textarea | number | checkbox | datetime | select | list | json
	HTMLType string   `json:"-"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

type crudPage struct {
	Model, Lower, Plural, BasePath, APIBase, NewPath, IDKey, Mode string
	Cols                                                          []crudCol
	Fields                                                        []crudField
	StaticJSON                                                    string
}

var identRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func plural(s string) string {
	l := strings.ToLower(s)
	switch {
	case strings.HasSuffix(l, "s"), strings.HasSuffix(l, "x"):
		return s + "es"
	case strings.HasSuffix(l, "y") && len(l) > 1 && !strings.ContainsRune("aeiou", rune(l[len(l)-2])):
		return s[:len(s)-1] + "ies"
	}
	return s + "s"
}

// humanize turns "author_id" / "AuthorID" into "Author id".
func humanize(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '_' || r == '-':
			b.WriteRune(' ')
		case i > 0 && unicode.IsUpper(r) && !unicode.IsUpper(rune(s[i-1])) && s[i-1] != '_':
			b.WriteRune(' ')
			b.WriteRune(unicode.ToLower(r))
		default:
			if i == 0 {
				r = unicode.ToUpper(r)
			} else if unicode.IsUpper(r) {
				r = unicode.ToLower(r)
			}
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

var systemFields = map[string]bool{"created_at": true, "updated_at": true, "deleted_at": true}
var longTextRe = regexp.MustCompile(`(?i)(description|content|body|bio|summary|notes?|text|message)$`)

func fieldJSON(f coercion.Field) string {
	j := f.JSON
	if j == "" {
		j = snakeCase(f.Name)
	}
	if i := strings.Index(j, ","); i >= 0 {
		j = j[:i]
	}
	return j
}

// oneofRe pulls the allowed values out of a validate tag such as "required,oneof=draft published".
var oneofRe = regexp.MustCompile(`oneof=([^,]+)`)

// choices returns the allowed values for a field: an enum type, or a validate "oneof=".
func choices(f coercion.Field, enums map[string][]string) []string {
	if len(f.EnumValues) > 0 {
		return f.EnumValues
	}
	for _, n := range []string{f.EnumName, f.Type, strings.TrimPrefix(f.Type, "*")} {
		if v, ok := enums[n]; ok && n != "" {
			return v
		}
	}
	if m := oneofRe.FindStringSubmatch(f.Validate); m != nil {
		return strings.Fields(m[1])
	}
	return nil
}

func buildCrud(m *modules.Model, base, api string, enums map[string][]string) crudPage {
	p := crudPage{Model: m.Name, Lower: strings.ToLower(m.Name), Plural: plural(m.Name), BasePath: base, APIBase: api, IDKey: "id"}
	p.NewPath = strings.TrimRight(base, "/") + "/new-" + p.Lower
	for _, fp := range m.ResolvedFields {
		f := *fp
		j := fieldJSON(f)
		if j == "-" || !identRe.MatchString(j) {
			continue
		}
		if f.Primary {
			p.IDKey = j
		}
		t := strings.TrimPrefix(f.Type, "*")
		kind := "text"
		switch {
		case t == "bool":
			kind = "bool"
		case strings.HasPrefix(t, "time."):
			kind = "time"
		case f.Kind == coercion.KindJSONRaw || f.Kind == coercion.KindJSONStruct || f.Kind == coercion.KindJSONStructList || f.Kind == coercion.KindArray:
			kind = "json"
		}
		if len(p.Cols) < 6 && (kind != "json" || f.Primary) {
			p.Cols = append(p.Cols, crudCol{JSON: j, Label: humanize(j), Kind: kind})
		}
		// form inputs: never for ids, timestamps or complex nested structs
		if f.Primary || f.AutoIncrement || systemFields[j] || f.Kind == coercion.KindEmbeddedStruct || f.Kind == coercion.KindStructNested {
			continue
		}
		cf := crudField{JSON: j, Label: humanize(j), Input: "text", HTMLType: "text", Required: f.NotNull && f.Default == nil}
		switch {
		case len(choices(f, enums)) > 0:
			cf.Input, cf.Options = "select", choices(f, enums)
		case t == "bool":
			cf.Input, cf.Required = "checkbox", false
		case strings.HasPrefix(t, "int"), strings.HasPrefix(t, "uint"), strings.HasPrefix(t, "float"):
			cf.Input, cf.HTMLType = "number", "number"
		case strings.HasPrefix(t, "time."):
			cf.Input, cf.HTMLType = "datetime", "datetime-local"
		case f.Kind == coercion.KindArray:
			cf.Input = "list"
		case f.Kind == coercion.KindJSONRaw || f.Kind == coercion.KindJSONStruct || f.Kind == coercion.KindJSONStructList:
			cf.Input = "json"
		case longTextRe.MatchString(j):
			cf.Input = "textarea"
		}
		p.Fields = append(p.Fields, cf)
	}
	st := map[string]any{"model": p.Model, "plural": p.Plural, "perm": p.Lower, "idKey": p.IDKey, "newPath": p.NewPath,
		"mode": "", "cols": p.Cols, "fields": p.Fields}
	raw, _ := json.Marshal(st)
	p.StaticJSON = string(raw)
	return p
}

// renderGen executes a template from the templates tree with [[ ]] delimiters.
func (g *Generator) renderGen(name string, data any) (string, error) {
	body, err := fs.ReadFile(g.fsys, name+".tmpl")
	if err != nil {
		return "", fmt.Errorf("read template %s: %w", name, err)
	}
	t, err := template.New(name).Delims("[[", "]]").Funcs(g.makeFuncs()).Parse(string(body))
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}
	return buf.String(), nil
}

func (g *Generator) writeGenerated(rel, body string) error {
	abs := filepathJoin(g.OutputDir, rel)
	if err := os.MkdirAll(filepathDir(abs), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		return err
	}
	fmt.Printf("  ✅ %s\n", rel)
	return nil
}

// GenerateCRUDPages emits, for every model with web_dashboard enabled:
// html/templates/dashboard/<model>/{list,create,edit,show}.html (regenerated each run),
// and once: the layout partials and static/js/crud.js. The menu is regenerated each run.
func (g *Generator) GenerateCRUDPages() error {
	enums := map[string][]string{}
	for _, e := range g.Config.Enums {
		enums[e.Name] = e.Values
	}
	var models []dashModel
	type job struct {
		page crudPage
		on   func(string) bool
	}
	var jobs []job
	for i := range g.Config.Models {
		m := &g.Config.Models[i]
		if m.WebDashboard == nil || !m.WebDashboard.Enabled {
			continue
		}
		lower := strings.ToLower(m.Name)
		base := or2(m.WebDashboard.BasePath, "/dashboard/"+lower+"s")
		api := pathJoin("/_data", base)
		wd := m.WebDashboard
		on := func(pg string) bool {
			if wd.Pages == nil {
				return true
			}
			v, ok := wd.Pages[pg]
			return !ok || v
		}
		models = append(models, dashModel{Name: m.Name, Lower: lower, Plural: plural(m.Name), BasePath: base, APIBase: api})
		jobs = append(jobs, job{buildCrud(m, base, api, enums), on})
	}
	if len(models) == 0 {
		return nil
	}
	for _, j := range jobs {
		for _, pg := range []struct{ file, tmpl, mode string }{
			{"list", "html/crud/list.html", ""}, {"create", "html/crud/form.html", "create"},
			{"edit", "html/crud/form.html", "edit"}, {"show", "html/crud/show.html", ""},
		} {
			if !j.on(pg.file) {
				continue
			}
			p := j.page
			p.Mode = pg.mode
			st := map[string]any{}
			_ = json.Unmarshal([]byte(p.StaticJSON), &st)
			st["mode"] = pg.mode
			raw, _ := json.Marshal(st)
			p.StaticJSON = string(raw)
			out, err := g.renderGen(pg.tmpl, p)
			if err != nil {
				return err
			}
			if err := g.writeGenerated("html/templates/dashboard/"+p.Lower+"/"+pg.file+".html", out); err != nil {
				return err
			}
		}
	}
	menu, err := g.renderGen("html/crud/menu.html", map[string]any{
		"Models": models, "Chat": g.Config.Chat != nil && g.Config.Chat.Enabled,
		"RBAC": g.Config.RBAC != nil && g.Config.RBAC.Enabled,
	})
	if err != nil {
		return err
	}
	if err := g.writeGenerated("html/templates/dashboard/menu.html", menu); err != nil {
		return err
	}
	if err := g.writeOnceTmpl("html/dashboard/layout.html", "html/templates/dashboard/layout.html", nil); err != nil {
		return err
	}
	return g.writeOnceTmpl("html/crud/crud.js", "static/js/crud.js", nil)
}

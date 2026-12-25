// Package generator is the code-emission half of the loader — it takes a
// loaded *config.Config, builds a template context, and writes rendered
// .go / .sql / .yaml files into an output directory.
//
// The templates themselves are plain Go text/template files (`.tmpl`)
// living under templates/. The same engine renders every one — there's
// no per-template Go code, just per-template context.
package generator

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// Generator is the rendering engine. One instance per generation run.
type Generator struct {
	Config       *config.Config
	TemplatesDir string // informational only (where the tree came from)
	OutputDir    string

	// fsys is the tree the .tmpl files are loaded from: the embedded tree
	// (yamlgen.Templates()) or os.DirFS(dir) when --templates is given.
	fsys fs.FS

	tmpl *template.Template
	// funcs is the FuncMap registered on tmpl. Kept as a field so tests
	// (and external callers) can render inline templates with the same
	// filter set without re-parsing.
	funcs template.FuncMap

	// bespoke relation item structs (UserPostsItem, ...) all land in ONE
	// Go package (response). Names must therefore be unique per SHAPE and
	// each struct declared exactly once, project-wide.
	bespokeNameBySig map[string]string // base|shape → final name
	bespokeSigByName map[string]string // final name → base|shape
	bespokeEmitted   map[string]bool   // names already written to a file
}

// New constructs a Generator that loads every .tmpl under templatesDir
// (a path on disk). For the embedded template tree use NewFS.
//
// Templates are addressed by their RELATIVE path from templatesDir, e.g.
func New(cfg *config.Config, templatesDir, outputDir string) (*Generator, error) {
	g, err := NewFS(cfg, os.DirFS(templatesDir), outputDir)
	if err != nil {
		return nil, err
	}
	g.TemplatesDir = templatesDir
	return g, nil
}

// NewFS constructs a Generator backed by any fs.FS of .tmpl templates —
// typically the tree embedded in the binary (yamlgen.Templates()).
// Templates are addressed by their path relative to the root of fsys.
func NewFS(cfg *config.Config, templates fs.FS, outputDir string) (*Generator, error) {
	// routes.go always imports the middleware package, so it must be generated
	// even when the config has no `middleware:` section.
	if cfg != nil && cfg.Middleware == nil {
		cfg.Middleware = &modules.Middleware{}
	}
	g := &Generator{
		Config:       cfg,
		TemplatesDir: "(embedded)",
		OutputDir:    outputDir,
		fsys:         templates,
		funcs:        nil, // populated in loadTemplates via FuncsMap()
	}
	if err := g.loadTemplates(); err != nil {
		return nil, fmt.Errorf("load templates: %w", err)
	}
	return g, nil
}

// FuncsMap returns the FuncMap (filters) the generator registered on its
// templates. Exposed so tests / external code can render inline Go
// templates with the same helper set.
func (g *Generator) FuncsMap() template.FuncMap {
	if g.funcs == nil {
		g.funcs = g.makeFuncs()
	}
	return g.funcs
}

// loadTemplates walks the template tree and parses every .tmpl file. The
// template NAME is the file's path with the .tmpl suffix stripped, so a
// file at `db/schema.sql.tmpl` becomes `db/schema.sql`.
func (g *Generator) loadTemplates() error {
	if g.funcs == nil {
		g.funcs = g.makeFuncs()
	}
	g.tmpl = template.New("root").Funcs(g.makeFuncs())
	return fs.WalkDir(g.fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".tmpl") {
			return nil
		}
		// name = path without .tmpl suffix (so db/schema.sql.tmpl -> db/schema.sql).
		// fs paths always use forward slashes, on every platform.
		name := strings.TrimSuffix(path, ".tmpl")
		body, err := fs.ReadFile(g.fsys, path)
		if err != nil {
			return fmt.Errorf("read template %s: %w", path, err)
		}
		if _, err := g.tmpl.New(name).Parse(string(body)); err != nil {
			return fmt.Errorf("parse template %s: %w", path, err)
		}
		return nil
	})
}

// funcs returns every template filter / function available to .tmpl files.
func (g *Generator) makeFuncs() template.FuncMap {
	return template.FuncMap{
		// ── runtime-only helpers ──
		// Raw (write-once) HTML templates call these in the generated app's own
		// engine. The generator still parses every template at start-up, so the
		// names must exist here; they are never executed by the generator.
		"safe": func(s string) string { return s },

		// ── case helpers ──
		"snake_case":  snakeCase,
		"camel_case":  pascalCase,
		"pascal_case": pascalCase,
		"go_field":    toGoFieldName,

		// ── type helpers ──
		"is_pointer":    isPointer,
		"strip_pointer": stripPointer,
		"to_go_type":    identity, // passthrough; types are already resolved
		"is_enum":       isKind(coercion.KindEnum),
		"is_struct":     isKindAny(coercion.KindJSONStruct, coercion.KindJSONStructList, coercion.KindEmbeddedStruct),
		"is_array":      isKind(coercion.KindArray),
		"is_json":       isKindAny(coercion.KindJSONRaw, coercion.KindJSONStruct, coercion.KindJSONStructList),
		"is_time":       isTimeField,
		"is_sensitive":  isSensitiveName,

		// ── SQL helpers ──
		"quote_ident": coercion.QuoteIdent,
		"sql_default": sqlDefaultLiteral,
		"param_name":  sqlcParam,
		"column_name": columnName,
		"sql_type":    sqlTypeOf,
		"sub":         func(a, b int) int { return a - b },

		// ── list helpers ──
		"join":        strings.Join,
		"contains":    strings.Contains,
		"has_prefix":  strings.HasPrefix,
		"has_suffix":  strings.HasSuffix,
		"trim":        strings.TrimSpace,
		"trim_prefix": strings.TrimPrefix,
		"trim_suffix": strings.TrimSuffix,
		"trim_space":  strings.TrimSpace,
		"lower":       strings.ToLower,
		"upper":       strings.ToUpper,
		"first":       first,
		"last":        last,
		// both aliases point at the same Go stdlib function.
		"hasPrefix":    strings.HasPrefix,
		"hasSuffix":    strings.HasSuffix,
		"contains_str": strings.Contains,

		// ── control flow ──
		"path_join":     pathJoin,
		"list":          func(ss ...string) []string { return ss },
		"dict":          dict,
		"capitalize":    capitalizeWord,
		"swag_path":     swagPath,
		"swag_info":     g.swagInfo,
		"title":         capitalizeWord, // Jinja str.title() stand-in — first letter upper, rest unchanged
		"or2":           or2,
		"int":           atoi,          // Jinja's int() cast — used for numeric defaults like max_requests
		"hasColumnKind": hasColumnKind, // checks whether any EmailColumn in a slice has the given Kind

		// ── Jinja-compat string filters ──
		"default":      jinjaDefault,
		"replace":      func(s, old, new string) string { return strings.ReplaceAll(s, old, new) },
		"route_call":   routeCall,
		"route_mw":     routeMiddleware,
		"mw_func":      middlewareFuncName,
		"route_mw_pre": routeMiddlewarePre,
	}
}

// or2 returns the first non-empty argument (a || b for strings) — the
// stand-in for Jinja's `or` in `{{ .Field or .Name }}` expressions.
func or2(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// atoi is the int() cast stand-in for Jinja templates that default a string
// field to a number (e.g. max_requests → 60). Returns 0 on parse failure
func atoi(s string) int {
	if s == "" {
		return 0
	}
	n := 0
	neg := false
	i := 0
	if s[0] == '-' {
		neg = true
		i = 1
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			break
		}
		n = n*10 + int(s[i]-'0')
	}
	if neg {
		return -n
	}
	return n
}

// hasColumnKind reports whether any EmailColumn in the slice has the given Kind
// ("scalar" | "time" | "json_raw"). Used by email_response.go.tmpl to decide
// whether the encoding/json or time imports are needed.
func hasColumnKind(cols []EmailColumn, kind string) bool {
	for _, c := range cols {
		if c.Kind == kind {
			return true
		}
	}
	return false
}

// jinjaDefault mirrors Jinja's `| default(x)`: empty string / nil → x.
func jinjaDefault(v interface{}, fallback string) string {
	if v == nil {
		return fallback
	}
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return fallback
}

// dict builds a map[string]any from alternating key/value args — the
// stand-in for passing multiple macro arguments to a {{ define }} block.
func dict(kv ...interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			out[k] = kv[i+1]
		}
	}
	return out
}

func capitalizeWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Render executes the named template with the given context and returns
// the rendered bytes. Used by tests and by RenderTo.
//
// Framework-aware: when project.framework is set to "gin" or "chi" (any
// non-"fiber" value), Render first looks up "<framework>/<name>" (e.g.
// "gin/cmd/server/main.go"); if found, that variant wins. If not, it
// falls back to the default "<name>" (e.g. "cmd/server/main.go") — which
// is the Fiber variant. This means framework-SPECIFIC templates live in
// templates/<framework>/<...>.tmpl and OVERRIDE the framework-agnostic
// defaults for the named path.
func (g *Generator) Render(name string, ctx interface{}) ([]byte, error) {
	var buf bytes.Buffer
	var t *template.Template
	// Try framework-specific variant first.
	fw := ""
	if g.Config != nil {
		fw = g.Config.Project.Framework
	}
	if fw == "" {
		fw = "fiber"
	}
	if !strings.HasSuffix(name, "shared/") || !strings.HasSuffix(name, "deploy/") {
		t = g.tmpl.Lookup(fw + "/" + name)
	}

	if t == nil {
		t = g.tmpl.Lookup(name)
	}
	if t == nil {
		// Hint the user with the framework-aware variant when one exists.
		if fw != "" && fw != "fiber" {
			return nil, fmt.Errorf("template %q (and framework variant %q) not found", name, fw+"/"+name)
		}
		return nil, fmt.Errorf("template %q not found", name)
	}
	if err := t.Execute(&buf, ctx); err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// RenderTo renders the named template and writes the result to outputPath
// (relative to OutputDir). Creates parent directories as needed. Files
// ran gofmt on its output; this keeps whitespace-trim artifacts in
// templates from leaking into the generated code).
func (g *Generator) RenderTo(name, relPath string, ctx interface{}) error {
	body, err := g.Render(name, ctx)
	if err != nil {
		return err
	}
	if strings.HasSuffix(relPath, ".go") {
		if formatted, ferr := format.Source(body); ferr == nil {
			body = formatted
		} else {
			// keep the unformatted body so the user can see the broken
			// output; template bugs surface faster that way
			fmt.Printf("  ⚠️  %s: not gofmt-able: %v\n", relPath, ferr)
		}
	}
	// sdir := ""
	// if sh := g.Config.Share; sh != nil && sh.Enabled {
	//      sdir = strings.Trim(sh.Dir, "/")
	//      if sdir == "" {
	//              sdir = "shared"
	//      }

	// } else {
	//      sdir = "theworldofunkowncoomut"
	// }
	// dir := ""
	// if g.Config != nil {
	//      dir = g.Config.Project.Dir
	// }
	// if dir != "" && !strings.HasPrefix(relPath, dir+"/") && !strings.HasPrefix(relPath, sdir+"/") && !strings.HasPrefix(relPath, "html/") && !strings.HasPrefix(relPath, "deploy/") {
	//      relPath = dir + "/" + relPath
	// }
	abs := filepath.Join(g.OutputDir, relPath)
	// A model with no response / DTO fields renders a file that holds only
	// `package x` + an import. The unused import is a compile error
	// ("imported and not used") and the file is useless, so don't emit
	// it (and drop a stale copy left by an earlier run).
	if strings.HasSuffix(relPath, ".go") && goSourceHasNoDecls(body) {
		_ = os.Remove(abs)
		fmt.Printf("  ⏭  %s (nothing to generate — skipped)\n", relPath)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return fmt.Errorf("mkdir for %s: %w", abs, err)
	}
	if err := os.WriteFile(abs, body, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", abs, err)
	}
	fmt.Printf("  ✅ %s\n", relPath)
	return nil
}

// ──────────────────────────────────────────────────────────────────────
// Context construction
// ──────────────────────────────────────────────────────────────────────

// Ctx is what every .tmpl file sees at the top level. We mirror the
// `{{ .Project.Module }}` OR `{{ .config.Project.Module }}`.
type Ctx struct {
	Config         *config.Config
	Project        *modules.Project
	Models         []modules.Model
	Enums          []modules.Enum
	Structs        []modules.Struct
	Authentication *modules.Authentication
	RBAC           *modules.RBAC
	Middleware     *modules.Middleware
	config         *config.Config
}

// NewCtx builds the per-run template context. ResolvedFields on each
// model are already populated by config.Load() via coercion.
func NewCtx(cfg *config.Config) Ctx {
	return Ctx{
		Config:         cfg,
		Project:        &cfg.Project,
		Models:         cfg.Models,
		Enums:          cfg.Enums,
		Structs:        cfg.Structs,
		Authentication: cfg.Authentication,
		RBAC:           cfg.RBAC,
		Middleware:     cfg.Middleware,
		config:         cfg,
	}
}

// ──────────────────────────────────────────────────────────────────────
// Filter implementations
// ──────────────────────────────────────────────────────────────────────

// snakeCase converts PascalCase / camelCase to snake_case.
func snakeCase(s string) string {
	if s == "" {
		return ""
	}
	// plural acronyms ("MentionIDs", "URLs") must stay one word:
	// MentionIDs → MentionIds → mention_ids (not mention_i_ds).
	s = pluralAcronymRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := pluralAcronymRe.FindStringSubmatch(m)
		return sub[1][:1] + strings.ToLower(sub[1][1:]) + "s" + sub[2]
	})
	re1 := regexp.MustCompile(`(.)([A-Z][a-z]+)`)
	re2 := regexp.MustCompile(`([a-z0-9])([A-Z])`)
	s = re1.ReplaceAllString(s, "${1}_${2}")
	s = re2.ReplaceAllString(s, "${1}_${2}")
	s = strings.ReplaceAll(s, "-", "_")
	return strings.ToLower(s)
}

// pascalCase converts snake_case / kebab-case to PascalCase (initialism-aware:
// "id" -> "ID", "url" -> "URL", "api" -> "API", "http" -> "HTTP").
func pascalCase(s string) string {
	if s == "" {
		return ""
	}
	initialisms := map[string]string{
		"id":   "ID",
		"url":  "URL",
		"api":  "API",
		"http": "HTTP",
	}
	words := strings.FieldsFunc(s, func(r rune) bool {
		return r == '_' || r == '-' || r == ' '
	})
	out := make([]string, 0, len(words))
	for _, w := range words {
		if w == "" {
			continue
		}
		if init, ok := initialisms[strings.ToLower(w)]; ok {
			out = append(out, init)
			continue
		}
		r := []rune(w)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		out = append(out, string(r))
	}
	return strings.Join(out, "")
}

// → PascalCase with the ID-suffix rule.
func toGoFieldName(name string) string {
	if name == "" {
		return name
	}
	goName := pascalCase(name)
	// Replace trailing "Id" with "ID" (initialism-aware already did this for full "id")
	if strings.HasSuffix(goName, "Id") {
		goName = strings.TrimSuffix(goName, "Id") + "ID"
	}
	return goName
}

func isPointer(t string) bool { return strings.HasPrefix(t, "*") }
func stripPointer(t string) string {
	if strings.HasPrefix(t, "*") {
		return t[1:]
	}
	return t
}
func identity(s string) string { return s }
func isKind(k coercion.Kind) func(*coercion.Field) bool {
	return func(f *coercion.Field) bool {
		return f != nil && f.Kind == k
	}
}
func isKindAny(ks ...coercion.Kind) func(*coercion.Field) bool {
	return func(f *coercion.Field) bool {
		if f == nil {
			return false
		}
		for _, k := range ks {
			if f.Kind == k {
				return true
			}
		}
		return false
	}
}

// isTimeField — true for time.Time / *time.Time / response time fields
// (which were coerced to string / *string but flagged is_time_field).
// In the loader, we only mark the original Go type as time, not the coerced
// string variant. Templates that need this can re-derive from the original
// type stored on the resolved field's YAMLType.
func isTimeField(f *coercion.Field) bool {
	if f == nil {
		return false
	}
	return f.YAMLType == "time.Time" || f.YAMLType == "*time.Time"
}

var sensitiveFieldNames = map[string]bool{
	"password": true, "passwordhash": true, "passworddigest": true,
	"token": true, "refreshtoken": true, "accesstoken": true,
	"secret": true, "confirmpassword": true, "salt": true,
	"apikey": true, "api_secret": true, "privatekey": true,
	"sessiontoken": true, "authtoken": true,
}

func isSensitiveName(name string) bool {
	return sensitiveFieldNames[strings.ToLower(strings.ReplaceAll(name, "_", ""))]
}

// sqlDefaultLiteral converts a YAML default value into a SQL DEFAULT
func sqlDefaultLiteral(raw interface{}) string {
	if raw == nil {
		return ""
	}
	// Use the same coercion logic — pass through a string rep.
	switch v := raw.(type) {
	case bool:
		if v {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", v)
	case int64:
		return fmt.Sprintf("%d", v)
	case float64:
		return fmt.Sprintf("%g", v)
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return ""
		}
		// SQL expression / function call
		if strings.Contains(s, "(") && strings.Contains(s, ")") {
			return s
		}
		if strings.HasPrefix(s, "'") && strings.HasSuffix(s, "'") {
			return s
		}
		switch strings.ToLower(s) {
		case "true", "false", "null":
			return strings.ToLower(s)
		}
		if regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(s) {
			return s
		}
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return fmt.Sprintf("%v", raw)
}

// sqlc's PascalCase param name (e.g. "user_id" -> "UserID").
// Already covered by toGoFieldName in our case, but kept separate so the
// template intent is clear.
func sqlcParam(arg string) string { return toGoFieldName(arg) }

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}
func last(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[len(s)-1]
}

// columnName mirrors coercion.db_column: explicit `column:` attr wins,
// otherwise snake_case(field.Name).
func columnName(f *coercion.Field) string {
	if f == nil {
		return ""
	}
	if f.Column != "" {
		return f.Column
	}
	return snakeCase(f.Name)
}

// sqlTypeOf returns the Postgres column type for a field:
// 1. explicit `sql_type:` attr (YAML)
// 2. inferred PGType set during coercion (BIGINT, TEXT, BOOLEAN, ...)
// 3. fallback TEXT
func sqlTypeOf(f *coercion.Field) string {
	if f == nil {
		return "TEXT"
	}
	if f.SQLType != "" {
		return f.SQLType
	}
	if f.PGType != "" {
		return f.PGType
	}
	return "TEXT"
}

// pathJoin joins URL path segments, collapsing duplicate slashes and
func pathJoin(parts ...string) string {
	out := "/" + strings.Join(parts, "/")
	for strings.Contains(out, "//") {
		out = strings.ReplaceAll(out, "//", "/")
	}
	// collapse duplicate consecutive segments
	seen := []string{}
	for _, p := range strings.Split(out, "/") {
		if p == "" {
			continue
		}
		if len(seen) > 0 && seen[len(seen)-1] == p {
			continue
		}
		seen = append(seen, p)
	}
	return "/" + strings.Join(seen, "/")
}

// goSourceHasNoDecls reports whether a Go source file declares nothing but
// its package clause and imports. Unparseable source returns false so a
// template bug stays visible instead of being silently skipped.
func goSourceHasNoDecls(src []byte) bool {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ParseComments)
	if err != nil {
		return false
	}
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			continue
		}
		return false
	}
	return true
}

// pluralAcronymRe matches an all-caps acronym followed by plural "s".
var pluralAcronymRe = regexp.MustCompile(`([A-Z]{2,})s($|[^a-z])`)

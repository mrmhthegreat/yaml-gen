// Package postgen runs the steps that follow code generation:
//
//  1. sqlc generate        (typed query code from the generated SQL)
//  2. format + fix imports (every generated .go file: unused imports are
//     removed, missing standard-library imports are added, gofmt applied)
//  3. goimports -w         (only when installed: it can also add third-party
//     imports, which the built-in fixer cannot know)
//  4. go mod tidy          (opt-in)
//
// Step 2 is built in, so it works on a machine that has neither goimports
// nor network access.
package postgen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Options selects the steps to run.
type Options struct {
	SQLC   bool
	Format bool
	Tidy   bool
	Out    io.Writer // progress output (default os.Stdout)
}

// Run executes the selected steps in order. Missing external tools are
// reported but never abort the run; only a real failure of the built-in
// formatter is returned as an error.
func Run(outputDir string, o Options) error {
	out := o.Out
	if out == nil {
		out = os.Stdout
	}
	abs, err := filepath.Abs(outputDir)
	if err != nil {
		return err
	}

	if o.SQLC {
		runSQLC(abs, out)
	}
	if o.Format {
		fixed, failed := FixTree(abs)
		logf(out, "  🧹  formatted %d Go files, fixed imports in %d\n", fixed.Files, fixed.Changed)
		for _, f := range failed {
			logf(out, "  ⚠️  %s\n", f)
		}
		if p, err := exec.LookPath("goimports"); err == nil {
			cmd := exec.Command(p, "-w", ".")
			cmd.Dir = abs
			if b, err := cmd.CombinedOutput(); err != nil {
				logf(out, "  ⚠️  goimports failed: %s\n", strings.TrimSpace(string(b)))
			} else {
				logln(out, "  🧹  goimports -w . done")
			}
		} else {
			logln(out, "  ℹ️  goimports not installed — built-in import fixer used (adds standard-library imports only)")
		}
	}
	if o.Tidy {
		runTidy(abs, out)
	}
	return nil
}

func runSQLC(abs string, out io.Writer) {
	if _, err := os.Stat(filepath.Join(abs, "sqlc.yaml")); err != nil {
		if _, err2 := os.Stat(filepath.Join(abs, "sqlc.yml")); err2 != nil {
			logln(out, "  ℹ️  no sqlc.yaml in output — skipping sqlc generate")
			return
		}
	}
	p, err := exec.LookPath("sqlc")
	if err != nil {
		logln(out, "  ⚠️  sqlc not installed — run `sqlc generate` yourself (https://docs.sqlc.dev/en/latest/overview/install.html)")
		return
	}
	logln(out, "  ⚙️  Running sqlc generate...")
	cmd := exec.Command(p, "generate")
	cmd.Dir = abs
	if b, err := cmd.CombinedOutput(); err != nil {
		logf(out, "  ⚠️  sqlc generate failed:\n%s\n", strings.TrimSpace(string(b)))
		return
	}
	logln(out, "  ✅  sqlc generate ok")
}

// runTidy runs `go mod tidy` in every module directory (a generated project
// is a go.work with several modules — there is no go.mod at the root).
func runTidy(abs string, out io.Writer) {
	var dirs []string
	_ = filepath.Walk(abs, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && info.Name() == "go.mod" {
			dirs = append(dirs, filepath.Dir(p))
		}
		return nil
	})
	sort.Strings(dirs)
	for _, d := range dirs {
		logf(out, "  ⚙️  go mod tidy (%s)\n", relOr(abs, d))
		cmd := exec.Command("go", "mod", "tidy")
		cmd.Dir = d
		if b, err := cmd.CombinedOutput(); err != nil {
			logf(out, "  ⚠️  go mod tidy failed (offline?): %s\n", firstLine(string(b)))
		}
	}
}

func relOr(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// Stats summarises a FixTree run.
type Stats struct{ Files, Changed int }

// FixTree formats every .go file under root and fixes its imports. Files
// that do not parse are left untouched and reported.
func FixTree(root string) (Stats, []string) {
	// package-level names per directory: a file may use `cfg`, `store` ...
	// declared in a sibling file; those must never be mistaken for packages.
	declared := map[string]map[string]bool{}
	var files []string
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	for _, p := range files {
		dir := filepath.Dir(p)
		if declared[dir] == nil {
			declared[dir] = map[string]bool{}
		}
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if f, err := parser.ParseFile(token.NewFileSet(), p, src, parser.SkipObjectResolution); err == nil {
			for name := range topLevelNames(f) {
				declared[dir][name] = true
			}
		}
	}

	var st Stats
	var failed []string
	for _, p := range files {
		src, err := os.ReadFile(p)
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", relOr(root, p), err))
			continue
		}
		out, err := FixSource(p, src, declared[filepath.Dir(p)])
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v (left unchanged)", relOr(root, p), err))
			continue
		}
		st.Files++
		if !bytes.Equal(out, src) {
			if err := os.WriteFile(p, out, 0o644); err != nil {
				failed = append(failed, fmt.Sprintf("%s: %v", relOr(root, p), err))
				continue
			}
			if importsChanged(src, out) {
				st.Changed++
			}
		}
	}
	return st, failed
}

func importsChanged(a, b []byte) bool {
	return !bytes.Equal(importBlock(a), importBlock(b))
}

func importBlock(src []byte) []byte {
	var b bytes.Buffer
	for _, l := range bytes.Split(src, []byte("\n")) {
		t := bytes.TrimSpace(l)
		if bytes.HasPrefix(t, []byte("import")) || bytes.HasPrefix(t, []byte(`"`)) ||
			(len(t) > 0 && bytes.Contains(t, []byte(` "`)) && !bytes.Contains(t, []byte("="))) {
			b.Write(t)
			b.WriteByte('\n')
		}
	}
	return b.Bytes()
}

func topLevelNames(f *ast.File) map[string]bool {
	m := map[string]bool{}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				m[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					m[s.Name.Name] = true
				case *ast.ValueSpec:
					for _, n := range s.Names {
						m[n.Name] = true
					}
				}
			}
		}
	}
	return m
}

// FixSource removes unused imports, adds missing standard-library imports
// and gofmt's the result. pkgDeclared are package-level names declared in
// the same package (never treated as import qualifiers).
func FixSource(filename string, src []byte, pkgDeclared map[string]bool) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	used := map[string]bool{} // identifiers used as `x.Sel` qualifiers and unresolved in this file
	unresolved := map[string]bool{}
	for _, id := range f.Unresolved {
		unresolved[id.Name] = true
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if se, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := se.X.(*ast.Ident); ok && id.Obj == nil && unresolved[id.Name] {
				used[id.Name] = true
			}
		}
		return true
	})
	// type names in signatures / composite literals are SelectorExprs too, so
	// the walk above already covers `pkg.Type`.

	type spec struct {
		s     *ast.ImportSpec
		path  string
		names []string // candidate qualifier names
		keep  bool
	}
	var specs []*spec
	have := map[string]bool{} // qualifier names provided by existing imports
	seenImport := map[string]bool{}
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		for _, s := range gd.Specs {
			is := s.(*ast.ImportSpec)
			p, _ := strconv.Unquote(is.Path.Value)
			sp := &spec{s: is, path: p}
			switch {
			case is.Name != nil && (is.Name.Name == "_" || is.Name.Name == "."):
				sp.keep = true
			case is.Name != nil:
				sp.names = []string{is.Name.Name}
			default:
				sp.names = candidateNames(p)
			}
			for _, n := range sp.names {
				have[n] = true
				if used[n] {
					sp.keep = true
				}
			}
			// the same path imported twice under the same name is a compile
			// error ("redeclared in this block"): keep the first only
			key := p + "|" + importName(is)
			if seenImport[key] {
				sp.keep = false
			} else {
				seenImport[key] = true
			}
			specs = append(specs, sp)
		}
	}

	// missing std imports
	var add []string
	for name := range used {
		if have[name] || pkgDeclared[name] {
			continue
		}
		if p, ok := stdPackages[name]; ok {
			if name == "rand" && usesIdent(f, "rand", "Read") {
				p = "crypto/rand"
			}
			add = append(add, p)
		}
	}
	sort.Strings(add)

	lines := strings.Split(string(src), "\n")
	drop := map[int]bool{} // 0-based line indexes to delete
	for _, sp := range specs {
		if sp.keep {
			continue
		}
		start := fset.Position(sp.s.Pos()).Line - 1
		end := fset.Position(sp.s.End()).Line - 1
		for i := start; i <= end; i++ {
			drop[i] = true
		}
	}
	var out []string
	for i, l := range lines {
		if !drop[i] {
			out = append(out, l)
		}
	}
	text := strings.Join(out, "\n")

	// drop import declarations that became empty: `import (\n)` / `import ()`
	text = emptyImportRe.ReplaceAllString(text, "")

	if len(add) > 0 {
		text = insertImports(text, add)
	}
	res, err := format.Source([]byte(text))
	if err != nil {
		return nil, fmt.Errorf("format after import fix: %w", err)
	}
	return res, nil
}

func usesIdent(f *ast.File, pkg, sel string) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if se, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := se.X.(*ast.Ident); ok && id.Name == pkg && se.Sel.Name == sel {
				found = true
			}
		}
		return !found
	})
	return found
}

// insertImports adds paths to the first parenthesised import block, or
// creates one right after the package clause.
func insertImports(text string, paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		b.WriteString("\t" + strconv.Quote(p) + "\n")
	}
	if i := importOpenRe.FindStringIndex(text); i != nil {
		return text[:i[1]] + b.String() + text[i[1]:]
	}
	// single-line `import "x"` declarations: keep them and add a block
	pk := packageRe.FindStringIndex(text)
	if pk == nil {
		return text
	}
	return text[:pk[1]] + "\n\nimport (\n" + b.String() + ")\n" + text[pk[1]:]
}

var (
	emptyImportRe = regexpMust(`(?m)^import \(\s*\)\s*\n`)
	importOpenRe  = regexpMust(`(?m)^import \(\n`)
	packageRe     = regexpMust(`(?m)^package [A-Za-z_][A-Za-z0-9_]*[^\n]*`)
)

// candidateNames returns the identifiers an import path may be referred to
// by when it has no explicit alias (the real package name is not knowable
// without loading the package, so every plausible spelling counts as a use —
// an import is only removed when none of them appears).
func candidateNames(path string) []string {
	if n, ok := stdPackageName[path]; ok {
		return []string{n}
	}
	parts := strings.Split(path, "/")
	last := parts[len(parts)-1]
	if len(last) >= 2 && last[0] == 'v' && isDigits(last[1:]) && len(parts) > 1 {
		last = parts[len(parts)-2] // .../jwt/v5 → jwt
	}
	set := map[string]bool{last: true}
	for _, trim := range []string{"go-", "-go", ".go", "golang-"} {
		set[strings.TrimPrefix(strings.TrimSuffix(last, trim), trim)] = true
	}
	// gopkg.in/yaml.v3 → yaml ; go-redis → redis ; x-y → x, y, xy
	for _, p := range strings.FieldsFunc(last, func(r rune) bool { return r == '-' || r == '.' || r == '_' }) {
		if p != "" && !isDigits(strings.TrimPrefix(p, "v")) {
			set[p] = true
		}
	}
	set[strings.NewReplacer("-", "", ".", "", "_", "").Replace(last)] = true
	var out []string
	for n := range set {
		if n != "" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// stdPackages maps the qualifier name to the import path for the standard
// library packages the generated code uses. Ambiguous names (template,
// rand → handled specially) are limited to the common choice.
var stdPackages = map[string]string{
	"bufio": "bufio", "bytes": "bytes", "context": "context", "errors": "errors",
	"fmt": "fmt", "io": "io", "log": "log", "math": "math", "os": "os",
	"path": "path", "reflect": "reflect", "regexp": "regexp", "runtime": "runtime",
	"sort": "sort", "strconv": "strconv", "strings": "strings", "sync": "sync",
	"time": "time", "unicode": "unicode", "slices": "slices", "maps": "maps",
	"json": "encoding/json", "base64": "encoding/base64", "hex": "encoding/hex",
	"csv": "encoding/csv", "xml": "encoding/xml", "binary": "encoding/binary",
	"http": "net/http", "url": "net/url", "net": "net", "httptest": "net/http/httptest",
	"filepath": "path/filepath", "multipart": "mime/multipart", "sql": "database/sql",
	"atomic": "sync/atomic", "rand": "math/rand", "utf8": "unicode/utf8",
	"hmac": "crypto/hmac", "sha256": "crypto/sha256", "sha1": "crypto/sha1",
	"md5": "crypto/md5", "tls": "crypto/tls", "x509": "crypto/x509",
	"signal": "os/signal", "syscall": "syscall", "big": "math/big", "cmp": "cmp",
	"tabwriter": "text/tabwriter", "mail": "net/mail", "smtp": "net/smtp",
	"textproto": "net/textproto", "pprof": "runtime/pprof", "flag": "flag",
	"embed": "embed", "flate": "compress/flate", "gzip": "compress/gzip", "iotest": "testing/iotest", "testing": "testing",
}

var stdPackageName = func() map[string]string {
	m := map[string]string{}
	for n, p := range stdPackages {
		m[p] = n
	}
	m["crypto/rand"] = "rand"
	m["math/rand/v2"] = "rand"
	m["html/template"] = "template"
	m["text/template"] = "template"
	return m
}()

func regexpMust(p string) *regexp.Regexp { return regexp.MustCompile(p) }

func importName(is *ast.ImportSpec) string {
	if is.Name != nil {
		return is.Name.Name
	}
	return ""
}

// logf and logln write progress output. A failed write to the progress stream
// (for example a closed pipe) must never abort generation, so errors are
// deliberately dropped in exactly one place.
func logf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
func logln(w io.Writer, args ...any)               { _, _ = fmt.Fprintln(w, args...) }

// Renders the generated Post dashboard pages with Go html/template, using a context like the
// real page handlers send, so the browser test can load them.
// Usage: render <html/templates dir> <out dir>
package main

import (
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: render <html/templates dir> <out dir>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(dir, out string) error {
	funcs := template.FuncMap{
		"dict": func(kv ...any) (map[string]any, error) {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				k, ok := kv[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict: key %v is not a string", kv[i])
				}
				m[k] = kv[i+1]
			}
			return m, nil
		},
		"safe":  func(s string) template.HTML { return template.HTML(s) },
		"lower": strings.ToLower,
		"upper": strings.ToUpper,
	}
	t := template.New("").Funcs(funcs)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".html") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if _, err := t.New(strings.TrimSuffix(rel, ".html")).Parse(string(b)); err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	ctx := map[string]any{
		"loginUser": map[string]any{"Fullname": "Ada", "Email": "ada@x.test", "Avatar": ""},
		"csrfToken": "csrf-123",
		"perms":     `{"post.list":true,"post.create":true,"post.update":true,"post.delete":true}`,
		"apiBase":   "/_data/dashboard/posts", "basePath": "/dashboard/posts",
		"trans": map[string]any{},
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, pg := range []string{"list", "create", "edit", "show"} {
		if err := renderPage(t, filepath.Join(out, pg+".html"), "dashboard/post/"+pg, ctx); err != nil {
			return fmt.Errorf("render %s: %w", pg, err)
		}
		fmt.Println("rendered", pg)
	}
	return nil
}

func renderPage(t *template.Template, path, name string, ctx any) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	return t.ExecuteTemplate(f, name, ctx)
}

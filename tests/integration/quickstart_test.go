package integration_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	yamlgen "github.com/mrmhthegreat/yaml-gen"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/generator"
)

// The config printed in the quickstart guide has no share, authentication or
// middleware section. It must generate on every framework.
func TestQuickstartDocGenerates(t *testing.T) {
	doc, err := os.ReadFile("../../docs/content/quickstart.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```yaml\n(.*?)```").FindSubmatch(doc)
	if m == nil {
		t.Fatal("no yaml block in quickstart.md")
	}
	for _, fw := range []string{"fiber", "gin", "chi"} {
		t.Run(fw, func(t *testing.T) {
			src := strings.Replace(string(m[1]), "framework: fiber", "framework: "+fw, 1)
			cfg, err := config.LoadBytes([]byte(src), "quickstart")
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			g, err := generator.NewFS(cfg, yamlgen.Templates(), out)
			if err != nil {
				t.Fatal(err)
			}
			if err := g.GenerateAll(); err != nil {
				t.Fatalf("quickstart config does not generate: %v", err)
			}
			work, _ := os.ReadFile(filepath.Join(out, "go.work"))
			if strings.Contains(string(work), "shared") {
				t.Errorf("go.work lists a shared module that was not generated:\n%s", work)
			}
			if _, err := os.Stat(filepath.Join(out, "backend/internal/api/middleware/middleware.go")); err != nil {
				t.Errorf("routes.go imports the middleware package, but it is missing: %v", err)
			}
		})
	}
}

func TestDuplicateNamesAreErrors(t *testing.T) {
	const head = "project: {module: a.b/c, dir: backend, user_model_name: User}\nmodels:\n"
	for name, tc := range map[string]struct{ yaml, code string }{
		"field": {head + "  - {name: User, table_name: users, fields: [{name: A, type: string}, {name: A, type: string}]}", "model.field_duplicate"},
		"model": {head + "  - {name: User, table_name: users, fields: [{name: A, type: string}]}\n  - {name: User, table_name: users, fields: [{name: A, type: string}]}", "model.duplicate"},
	} {
		cfg, err := config.LoadBytes([]byte(tc.yaml), name)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, e := range cfg.ValidationErrors.Items() {
			found = found || (e.Code == tc.code && e.IsHard())
		}
		if !found {
			t.Errorf("%s: expected hard error %s", name, tc.code)
		}
	}
}

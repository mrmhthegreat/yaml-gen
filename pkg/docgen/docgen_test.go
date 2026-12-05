package docgen_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/docgen"
)

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sections(t *testing.T) []docgen.Section {
	t.Helper()
	secs, err := docgen.Load([]byte(read(t, "../../m.yaml")), config.SectionTypes())
	if err != nil {
		t.Fatal(err)
	}
	return secs
}

// The committed reference must be exactly what m.yaml produces.
func TestReferenceIsUpToDate(t *testing.T) {
	got := docgen.RenderHTML(sections(t))
	if got != read(t, "../../web/docs.html") {
		t.Fatal("web/docs.html is out of date with m.yaml — run `make reference` and commit the result")
	}
}

// Every module the generator knows must have a section in m.yaml (so it appears in the reference)
// and a one-line description.
func TestEveryModuleIsDocumented(t *testing.T) {
	have := map[string]bool{}
	for _, s := range sections(t) {
		have[s.Name] = true
	}
	for _, m := range config.ModuleNames() {
		if !have[m] {
			t.Errorf("module %q has no section in m.yaml, so it is missing from the reference", m)
		}
		if !docgen.Curated()[m] {
			t.Errorf("module %q has no entry in pkg/docgen/curated.json (title, subtitle, overview)", m)
		}
	}
}

// Every command-line flag must be listed on the CLI reference page itself (docs/content/cli.md),
// not merely mentioned somewhere else.
func TestCLIFlagsAreDocumented(t *testing.T) {
	// matches flag.Bool("x", …) and flag.BoolVar(&v, "x", …)
	flagRe := regexp.MustCompile(`flag\.(?:String|Bool|Int|Duration)(?:Var)?\((?:&\w+,\s*)?"([a-z-]+)"`)
	cli := read(t, "../../docs/content/cli.md")
	for _, src := range []string{"../../cmd/generator/main.go", "../../cmd/server/main.go"} {
		found := flagRe.FindAllStringSubmatch(read(t, src), -1)
		if len(found) < 4 {
			t.Fatalf("flag parser found only %d flags in %s — update the regexp in this test", len(found), src)
		}
		for _, m := range found {
			if !strings.Contains(cli, "`--"+m[1]) {
				t.Errorf("flag --%s (%s) is not listed in docs/content/cli.md (write it as `--%s`)", m[1], src, m[1])
			}
		}
	}
}

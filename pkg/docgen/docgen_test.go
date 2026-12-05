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

// The sidebar, the overlay and the content area must be siblings inside the page wrapper; if the
// content ends up outside it, the browser drops it below the sidebar instead of beside it.
func TestReferenceLayoutNesting(t *testing.T) {
	page := read(t, "../../web/docs.html")
	body := page[strings.Index(page, "<body"):]
	tag := regexp.MustCompile(`(?s)<(/?)div\b[^>]*>`)
	depth, minDepth := 0, 0
	at := map[string]int{}
	var blockDepths []int
	for _, m := range tag.FindAllStringSubmatch(body, -1) {
		if m[1] == "/" {
			depth--
			if depth < minDepth {
				minDepth = depth
			}
			continue
		}
		for _, id := range []string{"sidebar", "scrim", "content"} {
			if strings.Contains(m[0], `id="`+id+`"`) {
				at[id] = depth
			}
		}
		if strings.Contains(m[0], `class="module-docs"`) {
			blockDepths = append(blockDepths, depth)
		}
		depth++
	}
	if len(at) != 3 {
		t.Fatalf("expected #sidebar, #scrim and #content in the page, found %v", at)
	}
	if at["sidebar"] != at["scrim"] || at["scrim"] != at["content"] {
		t.Fatalf("sidebar/scrim/content are not siblings (depths %v) — the content would render below the sidebar", at)
	}
	for _, d := range blockDepths {
		if d != at["content"]+1 {
			t.Fatalf("a module block is not a direct child of #content (depth %d, content at %d)", d, at["content"])
		}
	}
	if depth != 0 || minDepth < 0 {
		t.Fatalf("unbalanced <div> nesting (final depth %d, min %d)", depth, minDepth)
	}
}

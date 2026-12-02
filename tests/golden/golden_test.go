// Package golden pins the FULL generated output of a fixed master config
// (testdata/m.yaml) for all three frameworks. Any change to a template or
// to the generator that alters so much as one byte of the output fails
// here — turning template regressions into 10-second local catches
// instead of user bug reports.
//
// The golden trees are committed under testdata/golden/<framework>/.
// After an INTENTIONAL output change, regenerate them:
//
//	go test ./tests/golden -update
//
// then review the diff like any other code change before committing.
package golden

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	yamlgen "github.com/mrmhthegreat/yaml-gen"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/generator"
)

// update rewrites the golden trees. Run: go test ./tests/golden -update
var update = flag.Bool("update", false, "rewrite testdata/golden with the generated output")

var frameworks = []string{"fiber", "gin", "chi"}

// machineArtifacts lists files that no template emits but any go command
// run inside a golden workspace materializes: with a go.work at the root,
// `go build ./...` records dependency hashes into go.work.sum and
// `go mod tidy` writes per-module go.sum files. Their content depends on
// the machine's module cache and Go version, so they can never be stable
// goldens — and a stray copy committed to testdata/golden must not break
// CI. The .gitignore next to the golden trees keeps them out of git;
// this filter keeps them out of the diff even when one sneaks in anyway.
// Remove a name here if a template ever starts emitting it on purpose.
var machineArtifacts = map[string]bool{
	"go.work.sum": true,
	"go.sum":      true,
}

// frameworkLine matches the "framework:" line inside project: — the same
// edit the CI generate job makes with sed when it matrixes the frameworks.
var frameworkLine = regexp.MustCompile(`(?m)^  framework: .*$`)

// TestGolden generates testdata/m.yaml for every framework (through the
// embedded template tree, exactly like the released binary) and compares
// the output byte-for-byte against testdata/golden/<framework>.
func TestGolden(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "m.yaml"))
	if err != nil {
		t.Fatalf("read testdata/m.yaml: %v", err)
	}

	for _, fw := range frameworks {
		t.Run(fw, func(t *testing.T) {
			cfgPath := filepath.Join(t.TempDir(), "m.yaml")
			swapped := frameworkLine.ReplaceAllString(string(src), "  framework: "+fw)
			if err := os.WriteFile(cfgPath, []byte(swapped), 0o644); err != nil {
				t.Fatalf("write temp config: %v", err)
			}
			cfg, err := config.Load(cfgPath)
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			// The CLI refuses to generate configs with hard errors; a golden
			// config that stops generating is a config bug, not a diff to bless.
			if hard := countHardErrors(cfg); hard > 0 {
				t.Fatalf("golden config has %d hard validation error(s) — fix the config before regenerating", hard)
			}

			out := filepath.Join(t.TempDir(), "out")
			gen, err := generator.NewFS(cfg, yamlgen.Templates(), out)
			if err != nil {
				t.Fatalf("generator init: %v", err)
			}
			if err := gen.GenerateAll(); err != nil {
				t.Fatalf("generate: %v", err)
			}

			goldenRoot := filepath.Join("testdata", "golden", fw)
			if *update {
				if err := replaceTree(goldenRoot, out); err != nil {
					t.Fatalf("update goldens: %v", err)
				}
				n := countFiles(t, goldenRoot)
				t.Logf("golden tree rewritten: %s (%d files)", goldenRoot, n)
				return
			}
			diffTrees(t, goldenRoot, out)
		})
	}
}

// countHardErrors counts hard validation errors in the loaded config.
func countHardErrors(cfg *config.Config) int {
	n := 0
	for _, e := range cfg.ValidationErrors.Items() {
		if e.IsHard() {
			n++
		}
	}
	return n
}

// diffTrees asserts that got matches want byte-for-byte: same file set,
// same content. It reports every mismatch (up to a cap) so a template
// change shows its full blast radius, not just the first file.
func diffTrees(t *testing.T, wantRoot, gotRoot string) {
	t.Helper()
	if _, err := os.Stat(wantRoot); err != nil {
		t.Fatalf("golden tree %s missing — run: go test ./tests/golden -update", wantRoot)
	}
	want := listFiles(t, wantRoot)
	got := listFiles(t, gotRoot)

	wantSet := make(map[string]bool, len(want))
	for _, f := range want {
		wantSet[f] = true
	}
	gotSet := make(map[string]bool, len(got))
	for _, f := range got {
		gotSet[f] = true
	}

	const maxReport = 20
	reported := 0
	fail := false

	for _, f := range want {
		if !gotSet[f] {
			fail = true
			reported = report(t, &reported, maxReport, "missing (in golden, not generated): %s", f)
			continue
		}
		wantBody, err := os.ReadFile(filepath.Join(wantRoot, f))
		if err != nil {
			t.Fatalf("read golden %s: %v", f, err)
		}
		gotBody, err := os.ReadFile(filepath.Join(gotRoot, f))
		if err != nil {
			t.Fatalf("read generated %s: %v", f, err)
		}
		if !bytes.Equal(wantBody, gotBody) {
			fail = true
			line := firstDiffLine(wantBody, gotBody)
			reported = report(t, &reported, maxReport, "content differs: %s (first differing line %d):\n%s", f, line.n, line.text)
		}
	}
	for _, f := range got {
		if !wantSet[f] {
			fail = true
			reported = report(t, &reported, maxReport, "unexpected (generated, not in golden): %s", f)
		}
	}
	if fail {
		t.Errorf("generated output differs from testdata/golden — if the change is intentional, run: go test ./tests/golden -update")
	}
}

// report logs one failure line unless the cap is reached; returns the new count.
func report(t *testing.T, reported *int, max int, format string, args ...interface{}) int {
	t.Helper()
	if *reported < max {
		t.Errorf(format, args...)
	} else if *reported == max {
		t.Errorf("… more differences suppressed (%d shown)", max)
	}
	*reported++
	return *reported
}

// firstDiffLine returns the 1-based number and text of the first line that
// differs between a and b (empty string when only one file has it).
type diffLine struct {
	n    int
	text string
}

func firstDiffLine(a, b []byte) diffLine {
	as := strings.Split(string(a), "\n")
	bs := strings.Split(string(b), "\n")
	n := len(as)
	if len(bs) < n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		if as[i] != bs[i] {
			return diffLine{i + 1, fmt.Sprintf("  golden: %s\n  got:    %s", as[i], bs[i])}
		}
	}
	if len(as) > n {
		return diffLine{n + 1, fmt.Sprintf("  golden: %s\n  got:    <eof>", as[n])}
	}
	return diffLine{n + 1, fmt.Sprintf("  golden: <eof>\n  got:    %s", bs[n])}
}

// listFiles returns every regular file under root as a slash-separated
// path relative to root, sorted.
func listFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if machineArtifacts[d.Name()] {
			// side effect of running go inside the tree — see machineArtifacts
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	sort.Strings(files)
	return files
}

func countFiles(t *testing.T, root string) int {
	t.Helper()
	return len(listFiles(t, root))
}

// replaceTree makes dst an exact copy of src (removing dst first) so the
// -update run can never leave stale files behind.
func replaceTree(dst, src string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, body, 0o644)
	})
}

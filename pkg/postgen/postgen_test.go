package postgen

import (
	"strings"
	"testing"
)

func fix(t *testing.T, src string, declared ...string) string {
	t.Helper()
	d := map[string]bool{}
	for _, n := range declared {
		d[n] = true
	}
	out, err := FixSource("x.go", []byte(src), d)
	if err != nil {
		t.Fatalf("FixSource: %v", err)
	}
	return string(out)
}

func TestRemovesUnusedKeepsUsed(t *testing.T) {
	out := fix(t, `package p

import (
	"fmt"
	"os"
	"strings"
	errorspkg "example.com/app/pkg/errors"
	utilspkg "example.com/app/pkg/utils"
	"github.com/gofiber/fiber/v3"
)

func f(c fiber.Ctx) error {
	fmt.Println(strings.ToLower("A"))
	return errorspkg.SendError(c, 400, "x")
}
`)
	for _, gone := range []string{`"os"`, "utilspkg"} {
		if strings.Contains(out, gone) {
			t.Errorf("unused import %s not removed:\n%s", gone, out)
		}
	}
	for _, kept := range []string{`"fmt"`, `"strings"`, "errorspkg", `"github.com/gofiber/fiber/v3"`} {
		if !strings.Contains(out, kept) {
			t.Errorf("used import %s was removed:\n%s", kept, out)
		}
	}
}

func TestAddsMissingStdImports(t *testing.T) {
	out := fix(t, `package p

import "fmt"

func f() string {
	b, _ := json.Marshal(1)
	return fmt.Sprint(strings.ToUpper(string(b)), time.Now())
}
`)
	for _, want := range []string{`"encoding/json"`, `"strings"`, `"time"`, `"fmt"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing import %s:\n%s", want, out)
		}
	}
}

func TestNoImportBlockAndAllRemoved(t *testing.T) {
	out := fix(t, "package p\n\nfunc f() string { return strings.ToUpper(\"a\") }\n")
	if !strings.Contains(out, `"strings"`) || !strings.Contains(out, "import (") {
		t.Errorf("import block not created:\n%s", out)
	}
	out = fix(t, "package p\n\nimport (\n\t\"os\"\n)\n\nfunc f() {}\n")
	if strings.Contains(out, "import") {
		t.Errorf("empty import block left behind:\n%s", out)
	}
	out = fix(t, "package p\n\nimport \"os\"\n\nfunc f() {}\n")
	if strings.Contains(out, "import") {
		t.Errorf("single unused import left behind:\n%s", out)
	}
}

func TestKeepsBlankAndDotAndLocals(t *testing.T) {
	out := fix(t, `package p

import (
	_ "github.com/lib/pq"
	. "example.com/dot"
)

func f() {}
`)
	if !strings.Contains(out, `_ "github.com/lib/pq"`) || !strings.Contains(out, `. "example.com/dot"`) {
		t.Errorf("blank/dot import removed:\n%s", out)
	}
	// a local variable or a name declared in a sibling file is not a package
	out = fix(t, `package p

func f(url string) string { return url.Foo }
func g() { LOGGER.Info("x"); log.Println(1) }
`, "log")
	if strings.Contains(out, `"net/url"`) || strings.Contains(out, `"log"`) {
		t.Errorf("shadowed / package-level name treated as a package:\n%s", out)
	}
}

func TestVersionedAndDottedThirdParty(t *testing.T) {
	out := fix(t, `package p

import (
	"github.com/golang-jwt/jwt/v5"
	"gopkg.in/yaml.v3"
	"github.com/redis/go-redis/v9"
	"github.com/unused/lib"
)

func f() { _ = jwt.New; _ = yaml.Marshal; _ = redis.NewClient }
`)
	for _, kept := range []string{"jwt/v5", "yaml.v3", "go-redis/v9"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%s wrongly removed:\n%s", kept, out)
		}
	}
	if strings.Contains(out, "unused/lib") {
		t.Errorf("unused third-party import kept:\n%s", out)
	}
}

func TestDuplicateImportRemoved(t *testing.T) {
	out := fix(t, `package p

import (
	"net/http"

	"net/http"
)

func f() { _ = http.StatusOK }
`)
	if strings.Count(out, `"net/http"`) != 1 {
		t.Errorf("duplicate import not collapsed:\n%s", out)
	}
}

package studio

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	yamlgen "github.com/mrmhthegreat/yaml-gen"
)

// fakeGenerator writes a shell script that stands in for cmd/generator.
func fakeGenerator(t *testing.T, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	p := filepath.Join(t.TempDir(), "gen")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	oldBin, oldDir := generatorBin, sessionsDir
	generatorBin, sessionsDir = p, t.TempDir()
	t.Cleanup(func() { generatorBin, sessionsDir = oldBin, oldDir })
}

func do(h http.Handler, method, target, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "localhost:8080"
	for i := 0; i+1 < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
			continue
		}
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func exampleRequest(t *testing.T) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"yaml": string(yamlgen.Example())})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWorksOutsideACheckout(t *testing.T) {
	t.Chdir(t.TempDir())
	h := protect(newMux(""), true)
	for path, want := range map[string]string{
		"/":                      "yaml-gen Studio",
		"/docs":                  "<html",
		"/assets/js-yaml.min.js": "js-yaml",
		"/api/example":           "project:",
		"/api/schema":            `"sections"`,
		"/api/modules":           `"authentication"`,
	} {
		w := do(h, "GET", path, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("GET %s = %d, want 200 containing %q", path, w.Code, want)
		}
	}
}

func TestGenerateReportsFailure(t *testing.T) {
	fakeGenerator(t, "echo boom >&2\nexit 2\n")
	w := do(newMux(""), "POST", "/api/generate", exampleRequest(t))
	var res generateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusInternalServerError || res.Error == "" || res.SessionID != "" {
		t.Fatalf("a failed run must not look like a success: %d %+v", w.Code, res)
	}
	if len(res.Logs) != 1 || res.Logs[0] != "boom" {
		t.Fatalf("logs = %q, want the generator's output", res.Logs)
	}
}

func TestGenerateKeepsEveryLogLine(t *testing.T) {
	fakeGenerator(t, "i=0; while [ $i -lt 500 ]; do echo out$i; echo err$i >&2; i=$((i+1)); done\n")
	w := do(newMux(""), "POST", "/api/generate", exampleRequest(t))
	var res generateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || len(res.Logs) != 1000 {
		t.Fatalf("got %d with %d log lines, want 200 with 1000", w.Code, len(res.Logs))
	}
	if w := do(newMux(""), "GET", "/api/session/"+res.SessionID+"/file?path=m.yaml", ""); w.Code != http.StatusOK {
		t.Errorf("reading a generated file = %d", w.Code)
	}
	if w := do(newMux(""), "GET", "/api/session/"+res.SessionID+"/file?path=../../etc/passwd", ""); w.Code != http.StatusBadRequest {
		t.Errorf("path traversal = %d, want 400", w.Code)
	}
}

func TestProtect(t *testing.T) {
	const body = `{"yaml":"project: {}"}`
	open := protect(newMux(""), true)
	for _, c := range []struct {
		name   string
		header []string
		denied bool
	}{
		{"same origin", []string{"Origin", "http://localhost:8080"}, false},
		{"curl", nil, false},
		{"another site", []string{"Origin", "https://evil.example"}, true},
		{"another site, fetch metadata", []string{"Sec-Fetch-Site", "cross-site"}, true},
		{"rebound host", []string{"Host", "evil.example"}, true},
		{"IPv6 loopback", []string{"Host", "[::1]:8080"}, false},
	} {
		w := do(open, "POST", "/api/validate", body, c.header...)
		if got := w.Code == http.StatusForbidden; got != c.denied {
			t.Errorf("%s: denied = %v (%d), want %v", c.name, got, w.Code, c.denied)
		}
	}
	if w := do(open, "POST", "/api/validate", `{"yaml":"`+strings.Repeat("a", maxBodyBytes)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body = %d, want 413", w.Code)
	}
}

func TestAPIKey(t *testing.T) {
	h := newMux("s3cret")
	for key, want := range map[string]int{"": 401, "nope": 401, "s3cret": 200} {
		if w := do(h, "GET", "/api/modules", "", "X-API-Key", key); w.Code != want {
			t.Errorf("key %q = %d, want %d", key, w.Code, want)
		}
	}
}

func TestValidateReturnsCodes(t *testing.T) {
	yaml := strings.Replace(string(yamlgen.Example()), "module: ", "module: \"\" # ", 1)
	b, _ := json.Marshal(map[string]string{"yaml": yaml})
	w := do(newMux(""), "POST", "/api/validate", string(b))
	var res validateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) == 0 || res.Errors[0].Code == "" {
		t.Fatalf("want errors with a code, got %+v", res.Errors)
	}
}

// assetNames must list every shipped asset, and nothing else may be reachable.
func TestAssets(t *testing.T) {
	entries, err := fs.ReadDir(yamlgen.Web(), "assets")
	if err != nil {
		t.Fatal(err)
	}
	h := newMux("")
	for _, e := range entries {
		if w := do(h, "GET", "/assets/"+e.Name(), ""); w.Code != http.StatusOK {
			t.Errorf("GET /assets/%s = %d; add it to assetNames", e.Name(), w.Code)
		}
	}
	for _, p := range []string{"/assets/", "/assets/nope.js", "/assets/..%2findex.html", "/assets/..%2f..%2fgo.mod", "/assets/..%5c..%5cgo.mod"} {
		if w := do(h, "GET", p, ""); w.Code == http.StatusOK {
			t.Errorf("GET %s = 200, want it refused", p)
		}
	}
}

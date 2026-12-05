// Command server is a LOCAL HTTP server that hosts the YAML config GUI +
// a generate API. It SPAWNS the existing cmd/generator binary as a subprocess
// (via `go run ./cmd/generator` or the built binary path) — does NOT import
// pkg/generator directly. This keeps the server thin so the user can layer
// middleware (auth, rate-limit, logging, audit) on top later without
// touching the generator package.
//
// Endpoints:
//
//	GET  /                          — serves web/index.html (the GUI)
//	GET  /docs                      — serves web/docs.html (reference)
//	GET  /api/modules               — returns the list of modules
//	POST /api/validate              — validates the user's YAML (returns errors/warnings)
//	POST /api/generate              — spawns `cmd/generator` for the user's YAML + selected modules;
//	                                   streams stdout/stderr back live so the GUI terminal shows progress
//	GET  /api/session/{id}/files    — lists files in the session
//	GET  /api/session/{id}/file?path=... — fetches one file's content
//	GET  /api/session/{id}/zip      — downloads the entire session as a zip
//
// Auth: every /api/* endpoint requires X-API-Key header matching the API_KEY
// env var (unless API_KEY is unset — open mode for local dev). GET / and
// /docs are always public (so the GUI + docs load without auth).
//
// Usage:
//
//	API_KEY=secret ./server --port 8080 --generator-bin ./generator --templates templates
//	go run ./cmd/server --port 8080
//
// Then open http://localhost:8080/ in a browser.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	yamlgen "github.com/mrmhthegreat/yaml-gen" // embedded web assets
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/docgen"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
)

var (
	port         int
	templatesDir string
	sessionsDir  string
	generatorBin string
	verboseLog   bool

	// sessionMu protects the sessions map.
	sessionMu sync.RWMutex
	sessions  = map[string]*session{}
)

// session tracks one generation run: the on-disk dir + the API key that
// initiated it (so a request can only access its own session's files).
type session struct {
	ID        string
	Dir       string
	APIKey    string
	CreatedAt time.Time
}

func main() {
	flag.IntVar(&port, "port", 8080, "HTTP port to listen on")
	flag.StringVar(&templatesDir, "templates", "templates", "root of the .tmpl template tree (for the GUI's reference info)")
	flag.StringVar(&sessionsDir, "sessions", "", "directory to store generation sessions (default: temp dir)")
	flag.StringVar(&generatorBin, "generator-bin", "yaml-gen", "path to the cmd/generator binary (or use --go-run to invoke via `go run`)")
	flag.BoolVar(&verboseLog, "verbose", false, "log every request + the spawned subprocess command line")
	flag.Parse()

	if sessionsDir == "" {
		sessionsDir = filepath.Join(os.TempDir(), "yaml-gen-sessions")
	}
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "❌ mkdir sessions: %v\n", err)
		os.Exit(1)
	}

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		fmt.Println("⚠️  API_KEY env var not set — server running in OPEN mode (no auth).")
		fmt.Println("   Set API_KEY=secret to require X-API-Key: secret on every /api/* request.")
	} else {
		fmt.Println("🔑 API_KEY set — /api/* endpoints require X-API-Key header.")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", indexHandler)
	mux.HandleFunc("/docs", docsHandler)
	mux.HandleFunc("/legacy", legacyHandler)
	mux.HandleFunc("/mockup", mockupHandler)
	mux.HandleFunc("/api/example", withAuth(apiKey, exampleHandler))
	mux.HandleFunc("/api/schema", withAuth(apiKey, schemaHandler))
	mux.HandleFunc("/api/modules", withAuth(apiKey, modulesHandler))
	mux.HandleFunc("/api/validate", withAuth(apiKey, validateHandler))
	mux.HandleFunc("/api/generate", withAuth(apiKey, generateHandler))
	mux.HandleFunc("/api/session/", withAuth(apiKey, sessionHandler))

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("⬡ yaml-gen server listening on http://localhost%s/\n", addr)
	fmt.Printf("  GUI:        http://localhost%s/\n", addr)
	fmt.Printf("  Docs:       http://localhost%s/docs\n", addr)
	fmt.Printf("  Modules:    http://localhost%s/api/modules\n", addr)
	fmt.Printf("  Sessions:   %s\n", sessionsDir)
	fmt.Printf("  Generator:  %s\n", generatorBin)
	if apiKey != "" {
		fmt.Printf("  Auth:       X-API-Key required on /api/*\n")
	}
	fmt.Printf("  ⏸  Ctrl+C to stop\n")
	if err := http.ListenAndServe(addr, logRequests(mux)); err != nil {
		fmt.Fprintf(os.Stderr, "❌ listen: %v\n", err)
		os.Exit(1)
	}
}

// ─── Auth middleware ───────────────────────────────────────────────────────

// withAuth wraps a handler with X-API-Key auth. If apiKey is empty (open
// mode), the wrapper is a no-op. Otherwise, requests must include an
// X-API-Key header matching apiKey.
func withAuth(apiKey string, h http.HandlerFunc) http.HandlerFunc {
	if apiKey == "" {
		return h
	}
	return func(w http.ResponseWriter, r *http.Request) {
		supplied := r.Header.Get("X-API-Key")
		if supplied == "" || supplied != apiKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "missing or invalid X-API-Key header",
			})
			return
		}
		h(w, r)
	}
}

// ─── Static asset handlers ──────────────────────────────────────────────────

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	serveHTML(w, r, "web/index.html", "upload/fiber_config_gui.html")
}

// legacyHandler serves the previous single-page UI for anyone who prefers it.
func legacyHandler(w http.ResponseWriter, r *http.Request) {
	serveHTML(w, r, "web/legacy.html", "")
}

func docsHandler(w http.ResponseWriter, r *http.Request) {
	serveHTML(w, r, "web/docs.html", "")
}

func mockupHandler(w http.ResponseWriter, r *http.Request) {
	serveHTML(w, r, "upload/fiber_config_gui.html", "")
}

func serveHTML(w http.ResponseWriter, r *http.Request, candidates ...string) {
	for _, p := range candidates {
		if p == "" {
			continue
		}
		// A file on disk wins, so a checkout can override the shipped GUI
		// during development; otherwise fall back to the copy embedded in
		// the binary (web/index.html, web/docs.html) so the release needs
		// no web/ directory next to it.
		if strings.HasPrefix(p, "web/") {
			if abs := resolveAsset(p); abs != "" {
				if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
					http.ServeFile(w, r, abs)
					return
				}
			}
			rel := strings.TrimPrefix(p, "web/")
			if _, err := fs.Stat(yamlgen.Web(), rel); err == nil {
				http.ServeFileFS(w, r, yamlgen.Web(), rel)
				return
			}
			continue
		}
		abs := resolveAsset(p)
		if abs == "" {
			continue
		}
		if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
			http.ServeFile(w, r, abs)
			return
		}
	}
	http.Error(w, "Asset not found. Tried: "+strings.Join(candidates, ", "), http.StatusNotFound)
}

// resolveAsset tries multiple base directories to find the asset (file OR
// directory). Tries: (1) relative to CWD, (2) relative to each parent dir
// up to 4 levels.
// exampleHandler serves the bundled m.yaml so the GUI can start from a
// complete, valid configuration instead of an empty page.
func exampleHandler(w http.ResponseWriter, r *http.Request) {
	abs := resolveAsset("m.yaml")
	if abs == "" {
		writeJSONError(w, http.StatusNotFound, "m.yaml not found next to the server")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.ServeFile(w, r, abs)
}

// schemaHandler serves every option of every module (type, default, choices, description,
// required) so the GUI can render real settings editors, not just on/off switches.
func schemaHandler(w http.ResponseWriter, r *http.Request) {
	abs := resolveAsset("m.yaml")
	if abs == "" {
		writeJSONError(w, http.StatusNotFound, "m.yaml not found next to the server")
		return
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	secs, err := docgen.Load(src, config.SectionTypes())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"sections": docgen.Schema(secs)})
}

func resolveAsset(rel string) string {
	candidates := []string{rel}
	cwd, _ := os.Getwd()
	dir := cwd
	for i := 0; i < 4; i++ {
		candidates = append(candidates, filepath.Join(dir, rel))
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lrw := &loggingResponseWriter{ResponseWriter: w, status: 200}
		h.ServeHTTP(lrw, r)
		if verboseLog || strings.HasPrefix(r.URL.Path, "/api/") {
			fmt.Printf("  %s %s → %d %s %s\n", r.Method, r.URL.Path, lrw.status, r.RemoteAddr, time.Since(start))
		}
	})
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (l *loggingResponseWriter) WriteHeader(status int) {
	l.status = status
	l.ResponseWriter.WriteHeader(status)
}

// ─── API handlers ────────────────────────────────────────────────────────────

type modulesResponse struct {
	Modules []moduleInfo `json:"modules"`
}

type moduleInfo struct {
	Name        string   `json:"name"`
	Generator   string   `json:"generator"`
	Description string   `json:"description"`
	Prereqs     []string `json:"prerequisites"`
}

func modulesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	modules := []moduleInfo{
		{"project", "", "Project metadata + framework switch (fiber/gin/chi) + output dir", nil},
		{"session", "GenerateMiddleware", "Session middleware (cookie store)", []string{"middleware"}},
		{"email", "GenerateIMAP", "Email/SMTP helpers (sendMail.go)", []string{"authentication"}},
		{"i18n", "GenerateI18N", "Internationalization (translation strings)", nil},
		{"template_engine", "", "HTML template engine", nil},
		{"static_files", "", "Static file serving", nil},
		{"server", "", "HTTP server config (port, timeouts, json_encoder, logger_type)", nil},
		{"features", "", "Feature toggles (cron_jobs)", nil},
		{"database", "", "Postgres connection config (sqlc — NOT GORM)", nil},
		{"redis", "", "Redis cache + OTP storage", nil},
		{"swagger", "", "OpenAPI 2.0 spec + Swagger UI", nil},
		{"share", "", "Shared module path (separate go.mod)", nil},
		{"authentication", "GenerateAuth", "JWT + email/password + social + web auth + email verification", nil},
		{"middleware", "GenerateMiddleware", "CORS, CSRF, rate-limit, compression, logging, maintenance, definitions", []string{"authentication"}},
		{"rbac", "GenerateRBAC", "Roles + permissions + cache + dashboard + controller", []string{"authentication"}},
		{"enums", "", "Shared enum types", nil},
		{"structs", "", "Shared struct types", nil},
		{"models", "generateModel", "Per-model SQL schema + queries + DTOs + responses + handlers + dashboard", []string{"authentication"}},
		{"imap", "GenerateIMAP", "IMAP fetch service + REST + dashboard + admin HTML", []string{"authentication", "email"}},
		{"storage", "GenerateStorage", "File uploads (Supabase / S3 / local)", nil},
		{"chat", "GenerateChat", "Conversations + messages + WebSocket + admin HTML", []string{"authentication"}},
		{"fcm", "", "Firebase Cloud Messaging push notifications", []string{"authentication"}},
		{"notifications", "GenerateNotifications", "In-app notifications + websocket + push", []string{"authentication"}},
		{"websocket", "GenerateWebSocket", "WebSocket hub + pools + channels + events + presence", []string{"authentication"}},
		{"queue", "GenerateQueue", "Background job queue", nil},
		{"webhooks", "GenerateWebhooks", "Outbound webhook dispatcher", nil},
		{"sse", "GenerateSSE", "Server-Sent Events streaming", nil},
		{"seo", "GenerateUIKit", "SEO meta tags: title, description, canonical, Open Graph, Twitter, JSON-LD per page", nil},
		{"cron", "GenerateCron", "Scheduled jobs (dynamic DB OR fixed YAML) + manager", nil},
		{"ci", "GenerateCICD", "GitHub Actions / GitLab CI + pre-commit", nil},
		{"security", "GenerateSecurity", "Trivy + Gosec + Semgrep scanning configs", nil},
		{"deployment", "GenerateDeployment", "Dockerfile + docker-compose + nginx/Traefik", nil},
		{"observability", "GenerateObservability", "Prometheus metrics + OpenTelemetry tracing + audit", nil},
		{"payment", "GeneratePayment", "Stripe + PayPal payment gateway + manager + controller + webhooks", nil},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(modulesResponse{Modules: modules})
}

// ─── Validate ──────────────────────────────────────────────────────────────

type validateRequest struct {
	YAML string `json:"yaml"`
}

type validateResponse struct {
	OK       bool             `json:"ok"`
	Errors   []validationItem `json:"errors"`
	Warnings []validationItem `json:"warnings"`
	Cfg      map[string]any   `json:"config_summary,omitempty"`
}

type validationItem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func validateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req validateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "decode request: "+err.Error())
		return
	}
	cfg, loadErr := config.LoadBytes([]byte(req.YAML), "gui-upload")
	if verboseLog && loadErr != nil {
		fmt.Printf("  [debug] validate: req.YAML len=%d, loadErr=%v\n", len(req.YAML), loadErr)
	}
	var errList *errors.ErrorList
	if cfg != nil && cfg.ValidationErrors != nil {
		errList = cfg.ValidationErrors
	} else if loadErr != nil {
		// YAML failed to PARSE (not just validate). Surface the parse error
		// so the user can fix it. Previously this fell back to an empty list
		// which masked parse errors as "ok:true" — confusing.
		errList = errors.New()
		errList.AddError("yaml", "", "yaml.parse_failed", "%s", loadErr.Error())
	} else {
		errList = errors.New()
	}
	ok := !errList.HasHard()
	w.Header().Set("Content-Type", "application/json")
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = json.NewEncoder(w).Encode(validateResponse{
		OK:       ok,
		Errors:   toItems(errList.Hard()),
		Warnings: toItems(errList.Warnings()),
		Cfg:      summaryOf(cfg),
	})
}

func toItems(errs []errors.ValidationError) []validationItem {
	if len(errs) == 0 {
		return []validationItem{}
	}
	out := make([]validationItem, len(errs))
	for i, e := range errs {
		out[i] = validationItem{Path: e.Path, Message: e.Message}
	}
	return out
}

func summaryOf(cfg *config.Config) map[string]any {
	if cfg == nil {
		return nil
	}
	return map[string]any{
		"project_module":  cfg.Project.Module,
		"user_model_name": cfg.Project.UserModelName,
		"framework":       cfg.Project.Framework,
		"output_dir":      cfg.Project.Dir,
		"num_models":      len(cfg.Models),
		"authentication":  cfg.Authentication != nil && cfg.Authentication.Enabled,
		"rbac":            cfg.RBAC != nil && cfg.RBAC.Enabled,
		"middleware":      cfg.Middleware != nil,
		"redis":           cfg.Redis != nil && cfg.Redis.Enabled,
		"email":           cfg.Email != nil && cfg.Email.Enabled,
		"imap":            cfg.IMAP != nil && cfg.IMAP.Enabled,
		"chat":            cfg.Chat != nil && cfg.Chat.Enabled,
		"websocket":       cfg.WebSocket != nil && cfg.WebSocket.Enabled,
		"fcm":             cfg.FCM != nil && cfg.FCM.Enabled,
		"storage":         cfg.Storage != nil && cfg.Storage.Enabled,
		"notifications":   cfg.Notifications != nil && cfg.Notifications.Enabled,
		"queue":           cfg.Queue != nil && cfg.Queue.Enabled,
		"webhooks":        cfg.Webhooks != nil && cfg.Webhooks.Enabled,
		"sse":             cfg.SSE != nil && cfg.SSE.Enabled,
		"seo":             cfg.SEO != nil && cfg.SEO.Enabled,
		"cron":            cfg.Cron != nil && cfg.Cron.Enabled,
		"payment":         cfg.Payment != nil && cfg.Payment.Enabled,
		"observability":   cfg.Observability != nil && cfg.Observability.Enabled,
		"security":        cfg.Security != nil && cfg.Security.Scanning != nil && cfg.Security.Scanning.Enabled,
		"deployment":      cfg.Deployment != nil && (cfg.Deployment.Docker != nil || cfg.Deployment.Kubernetes != nil),
		"k8s":             cfg.Deployment != nil && cfg.Deployment.Kubernetes != nil && cfg.Deployment.Kubernetes.Enabled,
	}
}

// ─── Generate (SUBPROCESS — spawns cmd/generator binary) ────────────────────

type generateRequest struct {
	YAML    string   `json:"yaml"`
	Modules []string `json:"modules,omitempty"` // empty/nil = all modules
	APIKey  string   `json:"-"`                 // populated from request header
}

type generateResponse struct {
	SessionID string           `json:"session_id"`
	OutputDir string           `json:"output_dir"`
	Files     []sessionFile    `json:"files"`
	Logs      []string         `json:"logs"` // captured stdout+stderr lines
	Errors    []validationItem `json:"errors,omitempty"`
}

type sessionFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// generateHandler SPAWNS the cmd/generator binary as a subprocess. The
// generator's stdout + stderr are captured line-by-line + returned in the
// response so the GUI can show them in a terminal-styled viewer.
//
// If the user selected specific modules (instead of "all"), we use the
// --module flag (single module) OR write a small wrapper that runs each
// selected module's Generate* via the existing --module flag — one
// subprocess per module.
//
// NOTE: the generator binary's --module flag currently accepts ONE module
// name. For "all modules" we just run `--generate` without --module.
// For multiple selected modules, we run multiple subprocesses (one per
// module) and concatenate the logs.
func generateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req generateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "decode request: "+err.Error())
		return
	}
	if strings.TrimSpace(req.YAML) == "" {
		writeJSONError(w, http.StatusBadRequest, "yaml is required")
		return
	}
	req.APIKey = r.Header.Get("X-API-Key")

	// 1. Validate the YAML first (cheap — uses pkg/config, not the generator).
	cfg, loadErr := config.LoadBytes([]byte(req.YAML), "gui-generate")
	if verboseLog {
		fmt.Printf("  [debug] generate: req.YAML len=%d, cfg=%v, loadErr=%v\n", len(req.YAML), cfg != nil, loadErr)
		if cfg != nil {
			fmt.Printf("  [debug] generate: cfg.ValidationErrors=%v, HasHard=%v\n", cfg.ValidationErrors != nil, cfg.ValidationErrors != nil && cfg.ValidationErrors.HasHard())
		}
	}
	var errList *errors.ErrorList
	if cfg != nil && cfg.ValidationErrors != nil {
		errList = cfg.ValidationErrors
	} else {
		// Include the actual parse error in the response so the user can see WHY
		// the YAML failed to parse (instead of a generic "see /api/validate").
		msg := "YAML failed to parse — see /api/validate for details"
		if loadErr != nil {
			msg = "YAML failed to parse: " + loadErr.Error()
		}
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	if errList.HasHard() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(generateResponse{
			Errors: toItems(errList.Hard()),
		})
		return
	}

	// 2. Allocate a session directory + write the YAML there.
	sessionID := newSessionID()
	outDir := filepath.Join(sessionsDir, sessionID)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "mkdir session: "+err.Error())
		return
	}
	yamlPath := filepath.Join(outDir, "m.yaml")
	if err := os.WriteFile(yamlPath, []byte(req.YAML), 0o644); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "write m.yaml: "+err.Error())
		return
	}
	registerSession(sessionID, &session{ID: sessionID, Dir: outDir, APIKey: req.APIKey, CreatedAt: time.Now()})

	// 3. Resolve the generator binary. If generatorBin is "yaml-gen" (the
	// default) and it's not on PATH, fall back to `go run ./cmd/generator`
	// in the current working directory (which assumes the user is running
	// the server from the project root).
	genBin := generatorBin
	useGoRun := false
	if _, err := exec.LookPath(genBin); err != nil {
		// Try `go run ./cmd/generator` from CWD.
		if _, err := os.Stat("cmd/generator"); err == nil {
			useGoRun = true
		}
	}

	// 4. Build the command: either the binary with --generate --output outDir,
	//    or `go run ./cmd/generator` with the same flags.
	//    For multiple selected modules, we'd run N subprocesses — but for
	//    now, if modules is non-empty AND not ["models"], we run a single
	//    `--generate` for the WHOLE config (the generator's --module flag
	//    only accepts one module name; multi-module selection needs the
	//    generator to be extended OR we spawn N subprocesses).
	var logs []string
	runOne := func(extraArgs ...string) error {
		var cmd *exec.Cmd
		if useGoRun {
			args := append([]string{"run", "./cmd/generator", "--config", yamlPath, "--generate", "--output", outDir}, extraArgs...)
			cmd = exec.Command("go", args...)
		} else {
			args := append([]string{"--config", yamlPath, "--generate", "--output", outDir}, extraArgs...)
			cmd = exec.Command(genBin, args...)
		}
		// Capture stdout + stderr line-by-line.
		stdoutPipe, _ := cmd.StdoutPipe()
		stderrPipe, _ := cmd.StderrPipe()
		cmd.Dir, _ = os.Getwd()
		if verboseLog {
			fmt.Printf("  → spawning: %s %v\n", cmd.Path, cmd.Args)
		}
		if err := cmd.Start(); err != nil {
			logs = append(logs, fmt.Sprintf("❌ spawn failed: %v", err))
			return err
		}
		// Stream stdout + stderr into the logs slice + the response writer
		// (live — the GUI terminal shows progress as the generator runs).
		go scanLines(stdoutPipe, &logs)
		go scanLines(stderrPipe, &logs)
		err := cmd.Wait()
		return err
	}

	var genErr error
	if len(req.Modules) == 0 {
		// All modules — single subprocess.
		genErr = runOne()
	} else {
		// Selected modules — run one subprocess per module (the
		// generator's --module flag accepts ONE name).
		for _, m := range req.Modules {
			logs = append(logs, fmt.Sprintf("── Generating module: %s ──", m))
			if err := runOne("--module", m); err != nil {
				genErr = err
				break
			}
		}
	}
	if genErr != nil {
		logs = append(logs, fmt.Sprintf("❌ generator exited with error: %v", genErr))
	}

	// 5. Walk the output dir + list every file.
	files, _ := walkSession(outDir)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(generateResponse{
		SessionID: sessionID,
		OutputDir: outDir,
		Files:     files,
		Logs:      logs,
	})
}

// scanLines reads from r line-by-line + appends each line to *logs.
func scanLines(r io.Reader, logs *[]string) {
	if r == nil {
		return
	}
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 1024)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			for {
				idx := bytes.IndexByte(buf, '\n')
				if idx < 0 {
					break
				}
				line := string(buf[:idx])
				buf = buf[idx+1:]
				*logs = append(*logs, line)
				fmt.Println(line)
			}
		}
		if err != nil {
			break
		}
	}
	if len(buf) > 0 {
		*logs = append(*logs, string(buf))
		fmt.Println(string(buf))
	}
}

// ─── Session handlers ───────────────────────────────────────────────────────

func sessionHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/session/"), "/")
	if len(parts) < 2 {
		http.Error(w, "bad session URL", http.StatusBadRequest)
		return
	}
	id := parts[0]
	action := parts[1]
	s := lookupSession(id)
	if s == nil {
		http.Error(w, "session not found (try regenerating)", http.StatusNotFound)
		return
	}
	// Optional: enforce that the request's X-API-Key matches the session's
	// API key (so one user can't browse another's session).
	reqKey := r.Header.Get("X-API-Key")
	if s.APIKey != "" && reqKey != s.APIKey {
		http.Error(w, "session api key mismatch", http.StatusForbidden)
		return
	}
	switch action {
	case "files":
		files, err := walkSession(s.Dir)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"session_id": id,
			"files":      files,
		})
	case "file":
		rel := r.URL.Query().Get("path")
		if rel == "" {
			http.Error(w, "path query is required", http.StatusBadRequest)
			return
		}
		abs := filepath.Join(s.Dir, rel)
		if !strings.HasPrefix(abs, s.Dir) {
			http.Error(w, "path escapes session dir", http.StatusBadRequest)
			return
		}
		body, err := os.ReadFile(abs)
		if err != nil {
			http.Error(w, "read: "+err.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(body)
	case "zip":
		zipBytes, err := zipSession(s.Dir)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "zip: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=yaml-gen-%s.zip", id))
		_, _ = w.Write(zipBytes)
	default:
		http.Error(w, "unknown session action: "+action, http.StatusBadRequest)
	}
}

func walkSession(dir string) ([]sessionFile, error) {
	var files []sessionFile
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		info, _ := d.Info()
		files = append(files, sessionFile{
			Path: filepath.ToSlash(rel),
			Size: info.Size(),
		})
		return nil
	})
	return files, err
}

func zipSession(dir string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		w, err := zw.Create(rel)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = io.Copy(w, f)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ─── Session helpers ──────────────────────────────────────────────────────────

func newSessionID() string {
	return time.Now().UTC().Format("20060102-150405.000")
}

func registerSession(id string, s *session) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	sessions[id] = s
}

func lookupSession(id string) *session {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	if s, ok := sessions[id]; ok {
		return s
	}
	// Fallback: check the sessions dir on disk (server restart case).
	candidate := filepath.Join(sessionsDir, id)
	if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
		return &session{ID: id, Dir: candidate, APIKey: ""}
	}
	return nil
}

// ─── Misc helpers ────────────────────────────────────────────────────────────

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

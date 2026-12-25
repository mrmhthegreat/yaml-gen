// Package studio is a LOCAL HTTP server that hosts the YAML config GUI +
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
//	                                   returns its captured output and the list of files
//	GET  /api/session/{id}/files    — lists files in the session
//	GET  /api/session/{id}/file?path=... — fetches one file's content
//	GET  /api/session/{id}/zip      — downloads the entire session as a zip
//
// Auth: every /api/* endpoint requires X-API-Key header matching the API_KEY
// env var (unless API_KEY is unset — open mode for local dev). GET / and
// /docs are always public (so the GUI + docs load without auth).
//
// The server listens on 127.0.0.1 unless --host says otherwise, and refuses
// cross-site requests: in open mode any web page could otherwise drive it.
//
// Usage:
//
//	API_KEY=secret ./server --port 8080 --generator-bin ./generator --templates templates
//	go run ./cmd/server --port 8080
//
// Then open http://localhost:8080/ in a browser.
package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	stderrors "errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	yamlgen "github.com/mrmhthegreat/yaml-gen" // embedded web assets
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/docgen"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
)

const (
	maxBodyBytes    = 10 << 20 // an m.yaml is ~160 KB; this is only a safety net
	generateTimeout = 5 * time.Minute
)

var (
	host         string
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

// Main runs Studio with the given command-line arguments and does not return
// until the server stops. self is the path of a binary that is also the
// generator (yaml-gen itself): Studio then needs no second binary. Pass "" to
// look the generator up by name.
func Main(args []string, self string) {
	flag := flag.NewFlagSet("yaml-gen studio", flag.ExitOnError)
	defaultGen := "yaml-gen"
	if self != "" {
		defaultGen = self
	}
	flag.StringVar(&host, "host", "127.0.0.1", "address to listen on (use 0.0.0.0 to accept other machines, e.g. in Docker — set API_KEY too)")
	flag.IntVar(&port, "port", 8080, "HTTP port to listen on")
	flag.StringVar(&templatesDir, "templates", "templates", "root of the .tmpl template tree (for the GUI's reference info)")
	flag.StringVar(&sessionsDir, "sessions", "", "directory to store generation sessions (default: temp dir)")
	flag.StringVar(&generatorBin, "generator-bin", defaultGen, "generator binary: a path or a name. Looked up next to this server, then on PATH, then `go run ./cmd/generator`")
	flag.BoolVar(&verboseLog, "verbose", false, "log every request + the spawned subprocess command line")
	_ = flag.Parse(args)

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

	if !isLoopback(host) && apiKey == "" {
		fmt.Printf("⚠️  Listening on %q without API_KEY: anyone who can reach this port can run the generator.\n", host)
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort(host, strconv.Itoa(port)),
		Handler:           logRequests(protect(newMux(apiKey), isLoopback(host) && apiKey == "")),
		ReadHeaderTimeout: 10 * time.Second,
	}
	url := "http://" + net.JoinHostPort(displayHost(host), strconv.Itoa(port))
	fmt.Printf("⬡ yaml-gen Studio: %s/\n", url)
	fmt.Printf("  Docs:       %s/docs\n", url)
	fmt.Printf("  Sessions:   %s\n", sessionsDir)
	if name, args, err := generatorCommand(); err != nil {
		fmt.Printf("  Generator:  ❌ %v\n", err)
	} else {
		fmt.Printf("  Generator:  %s\n", strings.Join(append([]string{name}, args...), " "))
	}
	fmt.Printf("  ⏸  Ctrl+C to stop\n")
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "❌ listen: %v\n", err)
		os.Exit(1)
	}
}

func newMux(apiKey string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", indexHandler)
	mux.HandleFunc("/docs", docsHandler)
	mux.HandleFunc("/legacy", legacyHandler)
	mux.HandleFunc("/assets/{name}", assetHandler)
	mux.HandleFunc("/api/example", withAuth(apiKey, exampleHandler))
	mux.HandleFunc("/api/schema", withAuth(apiKey, schemaHandler))
	mux.HandleFunc("/api/modules", withAuth(apiKey, modulesHandler))
	mux.HandleFunc("/api/validate", withAuth(apiKey, validateHandler))
	mux.HandleFunc("/api/generate", withAuth(apiKey, generateHandler))
	mux.HandleFunc("/api/session/", withAuth(apiKey, sessionHandler))

	return mux
}

// ─── Request protection ─────────────────────────────────────────────────────

// protect limits request bodies and refuses cross-site requests. With localOnly
// it also refuses unknown Host headers, which is how a DNS-rebinding page would
// reach a server that listens on loopback.
func protect(next http.Handler, localOnly bool) http.Handler {
	h := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if localOnly {
			name := r.Host
			if hostOnly, _, err := net.SplitHostPort(r.Host); err == nil {
				name = hostOnly
			}
			if !isLoopback(strings.Trim(name, "[]")) {
				http.Error(w, "unknown host "+strconv.Quote(r.Host)+": open Studio as http://localhost, or set API_KEY", http.StatusForbidden)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		h.ServeHTTP(w, r)
	})
}

func isLoopback(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// displayHost turns a listen address into one a browser can open.
func displayHost(h string) string {
	if ip := net.ParseIP(h); h == "" || isLoopback(h) || (ip != nil && ip.IsUnspecified()) {
		return "localhost"
	}
	return h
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
		if subtle.ConstantTimeCompare([]byte(supplied), []byte(apiKey)) != 1 {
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
	serveWeb(w, r, "web/index.html")
}

// legacyHandler serves the previous single-page UI for anyone who prefers it.
func legacyHandler(w http.ResponseWriter, r *http.Request) {
	serveWeb(w, r, "web/legacy.html")
}

func docsHandler(w http.ResponseWriter, r *http.Request) {
	serveWeb(w, r, "web/docs.html")
}

// assetNames lists what GET /assets/{name} serves. The request only picks an
// entry, so no part of a URL ever becomes part of a file path.
var assetNames = []string{"js-yaml.min.js", "logo.svg", "studio.css", "studio.js"}

func assetHandler(w http.ResponseWriter, r *http.Request) {
	for _, name := range assetNames {
		if name == r.PathValue("name") {
			serveWeb(w, r, "web/assets/"+name)
			return
		}
	}
	http.NotFound(w, r)
}

// serveWeb serves a file from web/. Callers pass a fixed page, never text from
// the request. A file on disk wins, so a checkout can
// override the shipped GUI during development; otherwise the copy embedded in
// the binary is used, so a release needs no web/ directory next to it.
func serveWeb(w http.ResponseWriter, r *http.Request, page string) {
	if abs := resolveAsset(page); abs != "" {
		if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
			http.ServeFile(w, r, abs)
			return
		}
	}
	http.ServeFileFS(w, r, yamlgen.Web(), strings.TrimPrefix(page, "web/"))
}

// exampleHandler serves the starting configuration: an m.yaml on disk if the
// server was started next to one, otherwise the copy embedded in the binary.
func exampleHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if abs := resolveAsset("m.yaml"); abs != "" {
		http.ServeFile(w, r, abs)
		return
	}
	_, _ = w.Write(yamlgen.Example())
}

// schemaHandler serves every option of every module (type, default, choices, description,
// required) so the GUI can render real settings editors, not just on/off switches. It
// always reads the embedded m.yaml: its comments are the descriptions, and a user's own
// m.yaml in the working directory has none.
func schemaHandler(w http.ResponseWriter, _ *http.Request) {
	secs, err := docgen.Load(yamlgen.Example(), config.SectionTypes())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"sections": docgen.Schema(secs)})
}

// resolveAsset finds a file relative to the working directory or one of its
// first few parents. It returns "" when there is none.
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
	Code    string `json:"code,omitempty"` // stable id, e.g. "auth.requires_email"
	Message string `json:"message"`
}

func validateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req validateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDecodeError(w, err)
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
		out[i] = validationItem{Path: e.Path, Code: e.Code, Message: e.Message}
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
	Error     string           `json:"error,omitempty"` // set when the generator failed
}

type sessionFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// generateHandler runs the cmd/generator binary as a subprocess and returns its
// output with the list of generated files. A generator failure is a 500 that
// still carries the log, so the GUI can show what went wrong.
//
// The generator's --module flag accepts one name, so a request that selects
// several modules runs the generator once per module.
func generateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req generateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDecodeError(w, err)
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

	// 3. Run the generator. Using one writer for stdout and stderr makes os/exec
	//    copy both from a single goroutine and finish before Run returns.
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(r.Context(), generateTimeout)
	defer cancel()
	runOne := func(extraArgs ...string) error {
		name, args, err := generatorCommand()
		if err != nil {
			return err
		}
		args = append(args, "--config", yamlPath, "--generate", "--output", outDir)
		cmd := exec.CommandContext(ctx, name, append(args, extraArgs...)...)
		cmd.Stdout, cmd.Stderr = &out, &out
		if verboseLog {
			fmt.Printf("  → spawning: %v\n", cmd.Args)
		}
		return cmd.Run()
	}

	var genErr error
	if len(req.Modules) == 0 {
		genErr = runOne()
	}
	for _, m := range req.Modules {
		fmt.Fprintf(&out, "── Generating module: %s ──\n", m)
		if genErr = runOne("--module", m); genErr != nil {
			break
		}
	}
	if verboseLog {
		_, _ = os.Stdout.Write(out.Bytes())
	}
	logs := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")

	if genErr != nil {
		fmt.Printf("  ❌ generator failed: %v\n", genErr)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(generateResponse{
			Logs:  logs,
			Error: "The generator failed: " + genErr.Error(),
		})
		return
	}

	// 4. Walk the output dir + list every file.
	files, err := walkSession(outDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "list files: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(generateResponse{
		SessionID: sessionID,
		OutputDir: outDir,
		Files:     files,
		Logs:      logs,
	})
}

// generatorCommand resolves --generator-bin. Release archives ship both
// binaries in one folder that is usually not on PATH, so the server's own
// directory comes first; a source checkout falls back to `go run`.
func generatorCommand() (name string, args []string, err error) {
	if !strings.ContainsAny(generatorBin, `/\`) {
		if exe, err := os.Executable(); err == nil {
			if p, err := exec.LookPath(filepath.Join(filepath.Dir(exe), generatorBin)); err == nil {
				return p, nil, nil
			}
		}
	}
	p, lookErr := exec.LookPath(generatorBin)
	if lookErr == nil {
		return p, nil, nil
	}
	if fi, err := os.Stat("cmd/generator"); err == nil && fi.IsDir() {
		return "go", []string{"run", "./cmd/generator"}, nil
	}
	return "", nil, fmt.Errorf("%q not found next to the server or on PATH; pass --generator-bin", generatorBin)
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
	if !isSafeSessionID(id) {
		http.Error(w, "invalid session id", http.StatusBadRequest)
		return
	}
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
		rel = filepath.FromSlash(rel)
		if !filepath.IsLocal(rel) {
			http.Error(w, "path escapes session dir", http.StatusBadRequest)
			return
		}
		abs := filepath.Join(s.Dir, rel)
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

// newSessionID sorts by time and ends in random text, so two runs never share a
// directory and an ID cannot be guessed.
func newSessionID() string {
	return time.Now().UTC().Format("20060102-150405-") + strings.ToLower(rand.Text())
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
	if !isSafeSessionID(id) {
		return nil
	}
	// Fallback: check the sessions dir on disk (server restart case).
	candidate := filepath.Join(sessionsDir, id)
	if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
		return &session{ID: id, Dir: candidate, APIKey: ""}
	}
	return nil
}

// ─── Misc helpers ────────────────────────────────────────────────────────────

func isSafeSessionID(id string) bool {
	if id == "" {
		return false
	}
	if strings.Contains(id, "/") || strings.Contains(id, "\\") || strings.Contains(id, "..") {
		return false
	}
	return filepath.IsLocal(id)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	if stderrors.As(err, &tooBig) {
		writeJSONError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("the request is larger than %d MB", tooBig.Limit>>20))
		return
	}
	writeJSONError(w, http.StatusBadRequest, "decode request: "+err.Error())
}

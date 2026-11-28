package generator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

var obsDurUnits = map[string]float64{
	"ns": 1e-9, "us": 1e-6, "ms": 1e-3, "s": 1.0, "m": 60.0, "h": 3600.0,
}

var obsDurGoUnits = map[string]float64{
	"Nanosecond": 1e-9, "Microsecond": 1e-6, "Millisecond": 1e-3,
	"Second": 1.0, "Minute": 60.0, "Hour": 3600.0,
}

var durPartRE = regexp.MustCompile(`(\d+(?:\.\d+)?)(ns|us|ms|s|m|h)`)

var goExprRE = regexp.MustCompile(`^\s*(\d+(?:\.\d+)?)\s*\*\s*time\.(\w+)\s*$`)

var eventRE = regexp.MustCompile(`^([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)$`)

var envNameReObs = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

var identifierRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var autoActions = map[string]bool{"created": true, "updated": true, "deleted": true}

// parseDurationObs — '30s' | '5m' | '1h30m' | 30 (seconds) | '30 * time.Minute' → seconds.
func parseDurationObs(value interface{}, field string) (float64, error) {
	switch v := value.(type) {
	case bool:
		return 0, fmt.Errorf("%s: invalid duration %v", field, value)
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case float64:
		return v, nil
	case string:
		text := strings.TrimSpace(v)
		if m := goExprRE.FindStringSubmatch(text); m != nil {
			if unit, ok := obsDurGoUnits[m[2]]; ok {
				n, err := parseFloat(m[1])
				if err != nil {
					return 0, fmt.Errorf("%s: invalid number %q in Go duration", field, m[1])
				}
				return n * unit, nil
			}
		}
		// Parse "30s", "5m", "1h30m"
		parts := durPartRE.FindAllStringSubmatch(text, -1)
		if len(parts) == 0 {
			return 0, fmt.Errorf("%s: invalid duration %q (use e.g. 30s, 5m, 1h30m)", field, value)
		}
		// Validate that the parts cover the entire string (no leftover chars).
		reconstructed := ""
		for _, p := range parts {
			reconstructed += p[1] + p[2]
		}
		if reconstructed != strings.ReplaceAll(text, " ", "") {
			return 0, fmt.Errorf("%s: invalid duration %q (use e.g. 30s, 5m, 1h30m)", field, value)
		}
		total := 0.0
		for _, p := range parts {
			n, err := parseFloat(p[1])
			if err != nil {
				return 0, fmt.Errorf("%s: invalid number %q in duration", field, p[1])
			}
			if unit, ok := obsDurUnits[p[2]]; ok {
				total += n * unit
			} else {
				return 0, fmt.Errorf("%s: unknown unit %q in duration", field, p[2])
			}
		}
		return total, nil
	case nil:
		return 0, nil
	}
	return 0, fmt.Errorf("%s: invalid duration %v", field, value)
}

func parseFloat(s string) (float64, error) {
	var n float64
	var sign float64 = 1
	i := 0
	if i < len(s) && s[i] == '-' {
		sign = -1
		i++
	}
	intPart := 0.0
	hasDigits := false
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		intPart = intPart*10 + float64(s[i]-'0')
		hasDigits = true
	}
	if i < len(s) && s[i] == '.' {
		i++
		fracPart := 0.0
		div := 0.1
		for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
			fracPart += float64(s[i]-'0') * div
			div /= 10
			hasDigits = true
		}
		n = intPart + fracPart
	} else {
		n = intPart
	}
	if !hasDigits {
		return 0, fmt.Errorf("no digits in %q", s)
	}
	return n * sign, nil
}

// goDurationObs — seconds → readable Go expression ("30 * time.Second").
func goDurationObs(secs float64) string {
	// Use float64 modulo so fractional seconds don't get truncated to 0 (which
	// would falsely match the %3600==0 branch).
	if secs > 0 && float64(int64(secs)) == secs && int64(secs)%3600 == 0 {
		return fmt.Sprintf("%d * time.Hour", int64(secs)/3600)
	}
	if secs > 0 && float64(int64(secs)) == secs && int64(secs)%60 == 0 {
		return fmt.Sprintf("%d * time.Minute", int64(secs)/60)
	}
	if secs == float64(int64(secs)) {
		return fmt.Sprintf("%d * time.Second", int64(secs))
	}
	return fmt.Sprintf("%d * time.Millisecond", int64(secs*1000))
}

func pathsNormalizeObs(values []string) []string {
	out := []string{}
	for _, v := range values {
		p := strings.TrimSpace(v)
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		p = strings.TrimRight(p, "/")
		if p == "" {
			p = "/"
		}
		out = append(out, p)
	}
	return out
}

// positiveIntObs — must be >= 1.
func positiveIntObs(value int, field string) (int, error) {
	if value < 1 {
		return 0, fmt.Errorf("%s: must be >= 1 (got %d)", field, value)
	}
	return value, nil
}

// dnsNameObs — slugify a string to a DNS-safe identifier (lower, dots/dashes/underscores → _).
func dnsNameObs(s, fallback string) string {
	if s == "" {
		s = fallback
	}
	if s == "" {
		return "app"
	}
	out := strings.ToLower(s)
	out = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		if r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, out)
	if out == "" {
		return "app"
	}
	return out
}

// ObservabilityContext is the per-run template context.
type ObservabilityContext struct {
	Config  *config.Config
	Project *modules.Project
	Paths   PathsInfo
	Obs     *modules.Observability

	// ── App-level derived fields ──
	AppName  string // last segment of project.module, lowercased
	Module   string // project.module
	Prefix   string // cache prefix (slugified)
	Redis    bool   // global redis.enabled
	Warnings []string
	Features []string // {"request_id","recover","helmet",...} subset that's enabled

	// ── Health (paths shared with k8s probes + Docker HEALTHCHECK) ──
	LivePath  string
	ReadyPath string

	// ── Audit-specific (computed) ──
	AuditEventsList   []modules.AuditEvent
	AuditManualEvents []string
	AuditHooked       map[string][]string
}

func (g *Generator) buildObservabilityContext() *ObservabilityContext {
	cfg := g.Config
	if cfg.Observability == nil {
		return nil
	}
	obs := cfg.Observability
	if !obs.Enabled {
		return nil
	}

	// Nil-safe defaults so the templates don't nil-deref on optional sub-blocks.
	if obs.RequestID == nil {
		obs.RequestID = &modules.RequestID{Enabled: true, Header: "X-Request-ID"}
	}
	if obs.Recover == nil {
		obs.Recover = &modules.Recover{Enabled: true, StackTrace: true}
	}
	if obs.Helmet == nil {
		obs.Helmet = &modules.Helmet{Enabled: true, HSTSMaxAge: 31536000, CrossOriginResourcePolicy: "cross-origin"}
	}
	if obs.Health == nil {
		obs.Health = &modules.Health{Enabled: true}
	}
	if obs.LoadShed == nil {
		obs.LoadShed = &modules.LoadShed{Enabled: false}
	}
	if obs.Monitor == nil {
		obs.Monitor = &modules.Monitor{Enabled: false}
	}
	if obs.Cache == nil {
		obs.Cache = &modules.Cache{Enabled: false}
	}
	if obs.Idempotency == nil {
		obs.Idempotency = &modules.Idempotency{Enabled: false}
	}
	if obs.CircuitBreaker == nil {
		obs.CircuitBreaker = &modules.CircuitBreaker{Enabled: false}
	}
	if obs.Audit == nil {
		obs.Audit = &modules.Audit{Enabled: false}
	}

	ctx := &ObservabilityContext{
		Config:  cfg,
		Project: &cfg.Project,
		Paths:   g.resolvePaths(),
		Obs:     obs,
		Module:  cfg.Project.Module,
	}

	// App name (last segment of module, lowercased).
	name := cfg.Project.Module
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	ctx.AppName = strings.ToLower(name)

	// Redis flag.
	ctx.Redis = cfg.Redis != nil && cfg.Redis.Enabled

	// Multi-pod detection (k8s.replicas > 1 OR hpa.enabled with max_replicas > 1).
	// Used by the multi-pod + cache/idempotency warnings below.
	multiPod := false
	if cfg.Deployment != nil && cfg.Deployment.Kubernetes != nil && cfg.Deployment.Kubernetes.Enabled {
		k := cfg.Deployment.Kubernetes
		if k.Replicas > 1 {
			multiPod = true
		}
		if k.HPA != nil && k.HPA.Enabled && k.HPA.MaxReplicas > 1 {
			multiPod = true
		}
	}

	warnings := []string{}

	// ── request_id / recover / helmet ──
	rid := obs.RequestID
	if rid.Header = strings.TrimSpace(rid.Header); rid.Header == "" {
		rid.Header = "X-Request-ID"
	}

	helmet := obs.Helmet
	if helmet.ContentSecurityPolicy == "" {
	}

	// ── health (paths shared with k8s probes + Docker HEALTHCHECK) ──
	health := obs.Health
	livePath := "/live"
	readyPath := "/ready"
	if health.LivePath != "" {
		livePath = health.LivePath
	}
	if health.ReadyPath != "" {
		readyPath = health.ReadyPath
	}
	if health.Path != "" {
		// Some configs use a single `path:` key for both probes — only
		// when they're not separately configured.
		if health.LivePath == "" {
			livePath = health.Path
		}
		if health.ReadyPath == "" {
			readyPath = health.Path
		}
	}
	if health.Enabled && livePath == readyPath {
		// Not a hard error here — we'll surface it as a warning. The
		// Go. We leave the runtime behaviour (separate endpoints) intact
		// by forcing readyPath to differ.
		warnings = append(warnings, fmt.Sprintf(
			"observability.health: live_path and ready_path are both '%s'; the healthcheck middleware needs two different endpoints (e.g. /livez and /readyz)", livePath))
	}
	health.LivePath = livePath
	health.ReadyPath = readyPath
	health.CheckRedis = health.CheckRedis && ctx.Redis
	ctx.LivePath = livePath
	ctx.ReadyPath = readyPath

	// ── loadshed ──
	ls := obs.LoadShed
	if ls.Enabled {
		lo := ls.LowerThreshold
		up := ls.UpperThreshold
		if lo <= 0 || lo >= up || up > 1 {
			warnings = append(warnings, "observability.loadshed: need 0 < lower_threshold < upper_threshold <= 1 (fractions, e.g. 0.80 / 0.95)")
		}
		intervalSecs, err := parseDurationObs(ls.Interval, "loadshed.interval")
		if err != nil {
			warnings = append(warnings, err.Error())
		} else {
			ls.Interval = goDurationObs(intervalSecs)
		}
		if n, err := positiveIntObs(ls.RetryAfter, "loadshed.retry_after"); err == nil {
			ls.RetryAfter = n
		} else {
			ls.RetryAfter = 5
		}
		if obs.CircuitBreaker != nil && cfg.Deployment != nil && cfg.Deployment.Kubernetes != nil &&
			cfg.Deployment.Kubernetes.HPA != nil && cfg.Deployment.Kubernetes.HPA.Enabled &&
			lo*100 <= float64(cfg.Deployment.Kubernetes.HPA.TargetCPU) {
			warnings = append(warnings, fmt.Sprintf(
				"loadshed.lower_threshold (%.0f%%) <= HPA target_cpu (%d%%): pods will shed traffic before the autoscaler adds capacity; raise lower_threshold",
				lo*100, cfg.Deployment.Kubernetes.HPA.TargetCPU))
		}
		ls.IntervalGo = ls.Interval
	}

	// ── monitor ──
	mon := obs.Monitor
	if mon.Enabled {
		if mon.Path == "" {
			mon.Path = "/_monitor"
		}
		mon.Path = pathsNormalizeObs([]string{mon.Path})[0]
		if mon.UsernameEnv == "" {
			mon.UsernameEnv = "MONITOR_USER"
		}
		if mon.PasswordEnv == "" {
			mon.PasswordEnv = "MONITOR_PASSWORD"
		}
		if !envNameReObs.MatchString(mon.UsernameEnv) {
			warnings = append(warnings, fmt.Sprintf("observability.monitor.username_env %q must be an UPPER_CASE env var name", mon.UsernameEnv))
		}
		if !envNameReObs.MatchString(mon.PasswordEnv) {
			warnings = append(warnings, fmt.Sprintf("observability.monitor.password_env %q must be an UPPER_CASE env var name", mon.PasswordEnv))
		}
		if mon.Path == "/metrics" {
			warnings = append(warnings, "monitor.path '/metrics' clashes with the Prometheus /metrics route; use /_monitor")
		}
	}

	// ── cache ──
	cache := obs.Cache
	ctx.Prefix = strings.ReplaceAll(dnsNameObs(cache.Prefix, ctx.AppName), "-", "_")
	if cache.Enabled {
		ttlSecs, err := parseDurationObs(cache.TTL, "cache.ttl")
		if err != nil {
			warnings = append(warnings, err.Error())
			cache.TTLGo = "5 * time.Minute"
		} else {
			cache.TTLGo = goDurationObs(ttlSecs)
		}
		cache.PathsNorm = pathsNormalizeObs(cache.Paths)
		cache.ExcludeNorm = pathsNormalizeObs(cache.ExcludePaths)
		vary := []string{}
		for _, h := range cache.VaryBy {
			h = strings.TrimSpace(h)
			if h != "" {
				vary = append(vary, h)
			}
		}
		cache.VaryByNorm = vary
		if len(cache.PathsNorm) == 0 {
			warnings = append(warnings, "cache.enabled but cache.paths is empty: nothing will be cached. List the path prefixes that are safe to cache (e.g. [/api/public]); it is an allow-list on purpose")
		}
		if len(cache.VaryByNorm) == 0 {
			warnings = append(warnings, "cache.vary_by is empty: cached responses are shared between ALL users; only do this for fully public endpoints")
		}
	}

	// ── idempotency ──
	idem := obs.Idempotency
	if idem.Enabled {
		ttlSecs, err := parseDurationObs(idem.TTL, "idempotency.ttl")
		if err != nil {
			warnings = append(warnings, err.Error())
			idem.TTLGo = "30 * time.Minute"
		} else {
			idem.TTLGo = goDurationObs(ttlSecs)
		}
		idem.PathsNorm = pathsNormalizeObs(idem.Paths)
		if len(idem.PathsNorm) == 0 {
			idem.PathsNorm = []string{"/"}
		}
		idem.HeaderNorm = strings.TrimSpace(idem.Header)
		// CORS warning when idempotency header is not in CORS allow_headers.
		if cfg.Middleware != nil && cfg.Middleware.CORS.Enabled {
			allowHeaders := strings.ToLower(cfg.Middleware.CORS.AllowHeaders)
			if idem.HeaderNorm != "" && !strings.Contains(allowHeaders, strings.ToLower(idem.HeaderNorm)) {
				warnings = append(warnings, fmt.Sprintf(
					"cors.allow_headers does not list '%s': browsers will block that header on cross-origin requests", idem.HeaderNorm))
			}
		}
	}

	// ── circuit_breaker ──
	cb := obs.CircuitBreaker
	if cb.Enabled {
		if n, err := positiveIntObs(cb.FailureThreshold, "circuit_breaker.failure_threshold"); err == nil {
			cb.FailureThreshold = n
		}
		if n, err := positiveIntObs(cb.SuccessThreshold, "circuit_breaker.success_threshold"); err == nil {
			cb.SuccessThreshold = n
		}
		if n, err := positiveIntObs(cb.HalfOpenRequests, "circuit_breaker.half_open_requests"); err == nil {
			cb.HalfOpenRequests = n
		}
		timeoutSecs, err := parseDurationObs(cb.Timeout, "circuit_breaker.timeout")
		if err != nil {
			warnings = append(warnings, err.Error())
			cb.Timeout = "30 * time.Second"
			cb.TimeoutSeconds = 30
		} else {
			cb.Timeout = goDurationObs(timeoutSecs)
			cb.TimeoutSeconds = int(timeoutSecs)
			if cb.TimeoutSeconds < 1 {
				cb.TimeoutSeconds = 1
			}
			if timeoutSecs > 600 {
				warnings = append(warnings, fmt.Sprintf(
					"circuit_breaker.timeout is %g min: the breaker would reject traffic that long after tripping; seconds are usual (e.g. 30s)", timeoutSecs/60))
			}
		}
		// Normalize apply_to: each entry gets a guaranteed path + a unique slug name.
		breakers := []modules.CBApplyTarget{}
		seen := map[string]bool{}
		for i, item := range cb.ApplyTo {
			path := ""
			name := ""
			if item.Path != "" {
				path = item.Path
			}
			if item.Name != "" {
				name = item.Name
			}
			if path == "" {
				warnings = append(warnings, fmt.Sprintf("circuit_breaker.apply_to[%d]: 'path' is required; entry skipped", i))
				continue
			}
			pathsNorm := pathsNormalizeObs([]string{path})
			if len(pathsNorm) == 0 {
				warnings = append(warnings, fmt.Sprintf("circuit_breaker.apply_to[%d]: 'path' is required; entry skipped", i))
				continue
			}
			path = pathsNorm[0]
			if name == "" {
				name = path
			}
			name = strings.ReplaceAll(dnsNameObs(name, fmt.Sprintf("breaker-%d", i)), "-", "_")
			if seen[name] {
				warnings = append(warnings, fmt.Sprintf("circuit_breaker.apply_to: duplicate breaker name '%s' (entry %d skipped)", name, i))
				continue
			}
			seen[name] = true
			breakers = append(breakers, modules.CBApplyTarget{Path: path, Name: name})
		}
		cb.Breakers = breakers
		if len(breakers) == 0 {
			warnings = append(warnings, "circuit_breaker.enabled but apply_to is empty: no route is protected. Add apply_to: [{path: /api/payments, name: payment}]. (A global breaker is avoided on purpose: one failing route would trip it for the whole API)")
		}
	} else {
		cb.Breakers = []modules.CBApplyTarget{}
	}

	// ── audit ──
	audit := obs.Audit
	if audit.Enabled {
		if audit.RetainedDays < 0 {
			warnings = append(warnings, "audit.retained_days must be >= 0 (0 = keep forever)")
		}
		// Normalize redact_fields: lower, no _ or -.
		redactedSet := map[string]bool{}
		for _, f := range audit.RedactFields {
			f = strings.TrimSpace(f)
			if f == "" {
				continue
			}
			f = strings.ToLower(f)
			f = strings.ReplaceAll(f, "_", "")
			f = strings.ReplaceAll(f, "-", "")
			redactedSet[f] = true
		}
		audit.Redacted = []string{}
		for f := range redactedSet {
			audit.Redacted = append(audit.Redacted, f)
		}
		sort.Strings(audit.Redacted)

		// Validate actor_local_key identifier.
		if !identifierRe.MatchString(audit.ActorLocalKey) {
			warnings = append(warnings, fmt.Sprintf("audit.actor_local_key %q must be a simple identifier; defaulting to 'user_id'", audit.ActorLocalKey))
			audit.ActorLocalKey = "user_id"
		}

		// Parse events into structured list.
		eventsList := []modules.AuditEvent{}
		manual := []string{}
		hooked := map[string][]string{}
		for _, name := range audit.Events {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			m := eventRE.FindStringSubmatch(name)
			if m == nil {
				warnings = append(warnings, fmt.Sprintf("audit.events: '%s' must look like entity.action (e.g. user.created); skipped", name))
				continue
			}
			entity, action := m[1], m[2]
			constName := ""
			for _, p := range strings.FieldsFunc(name, func(r rune) bool { return r == '.' || r == '_' }) {
				constName += strings.ToUpper(p[:1]) + p[1:]
			}
			isAuto := autoActions[action]
			eventsList = append(eventsList, modules.AuditEvent{
				Name:   name,
				Const:  constName,
				Entity: entity,
				Action: action,
				Auto:   isAuto,
			})
			if isAuto {
				hooked[entity] = append(hooked[entity], action)
			} else {
				manual = append(manual, name)
			}
		}
		audit.EventsList = eventsList
		audit.ManualEvents = manual
		// Dedupe + sort hooked actions per entity.
		hookedSorted := map[string][]string{}
		for entity, actions := range hooked {
			seen := map[string]bool{}
			out := []string{}
			for _, a := range actions {
				if seen[a] {
					continue
				}
				seen[a] = true
				out = append(out, a)
			}
			sort.Strings(out)
			hookedSorted[entity] = out
		}
		audit.Hooked = hookedSorted
		ctx.AuditEventsList = eventsList
		ctx.AuditManualEvents = manual
		ctx.AuditHooked = hookedSorted

		if len(eventsList) == 0 {
			warnings = append(warnings, "audit.enabled but audit.events is empty: nothing will be recorded")
		}
		if audit.LogChanges && audit.RetainedDays == 0 {
			warnings = append(warnings, "audit.retained_days is 0 with log_changes on: the audit table grows forever and holds personal data (GDPR retention)")
		}
	}

	// ── shared-state warnings ──
	if multiPod && !ctx.Redis {
		for _, feat := range []string{"cache", "idempotency"} {
			f := false
			switch feat {
			case "cache":
				f = obs.Cache.Enabled
			case "idempotency":
				f = obs.Idempotency.Enabled
			}
			if f {
				warnings = append(warnings, fmt.Sprintf(
					"%s is enabled with several pods but redis.enabled is false: state is per pod (cache hit-rate drops; idempotency can be bypassed via another pod)", feat))
			}
		}
	}
	if ctx.Redis && obs.Idempotency.Enabled {
		warnings = append(warnings, "idempotency: Fiber's lock is in-memory; two simultaneous duplicates landing on different pods can both execute (sequential retries are de-duplicated correctly)")
	}

	// ── features list ──
	features := []string{}
	for _, name := range []string{"request_id", "recover", "helmet", "health", "loadshed", "monitor",
		"cache", "idempotency", "circuit_breaker", "audit"} {
		switch name {
		case "request_id":
			if obs.RequestID.Enabled {
				features = append(features, name)
			}
		case "recover":
			if obs.Recover.Enabled {
				features = append(features, name)
			}
		case "helmet":
			if obs.Helmet.Enabled {
				features = append(features, name)
			}
		case "health":
			if obs.Health.Enabled {
				features = append(features, name)
			}
		case "loadshed":
			if obs.LoadShed.Enabled {
				features = append(features, name)
			}
		case "monitor":
			if obs.Monitor.Enabled {
				features = append(features, name)
			}
		case "cache":
			if obs.Cache.Enabled {
				features = append(features, name)
			}
		case "idempotency":
			if obs.Idempotency.Enabled {
				features = append(features, name)
			}
		case "circuit_breaker":
			if obs.CircuitBreaker.Enabled {
				features = append(features, name)
			}
		case "audit":
			if obs.Audit.Enabled {
				features = append(features, name)
			}
		}
	}
	ctx.Features = features
	ctx.Warnings = warnings
	return ctx
}

// GenerateObservability emits the observability middleware (always when
// enabled) and the audit package (when audit.enabled).
//
// Emits into <output>/<project.dir>/internal/api/middleware/ and
// layout). When audit is enabled, also emits the SQL schema for the audit_logs
// table under internal/db/schema/audit.sql (sqlc-native — the user runs sqlc
// to generate the typed queries).
func (g *Generator) GenerateObservability() error {
	ctx := g.buildObservabilityContext()
	if ctx == nil {
		return nil
	}

	// Print warnings.
	for _, w := range ctx.Warnings {
		fmt.Printf("  ⚠️  %s\n", w)
	}

	dir := ctx.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// Fiber uses its built-in middleware; gin and chi share one net/http core
	// (internal/httpobs) that their observability.go wires up.
	if err := g.RenderTo("observability/observability.go",
		prefix+"internal/api/middleware/observability.go", ctx); err != nil {
		return err
	}
	if g.frameworkName() != "fiber" {
		if err := g.RenderTo("shared/observability/httpmw.go",
			prefix+"internal/httpobs/httpobs.go", ctx); err != nil {
			return err
		}
	}

	// Emit audit package when audit.enabled.
	if ctx.Obs.Audit.Enabled {
		if err := g.RenderTo("shared/observability/audit.go",
			prefix+"internal/audit/audit.go", ctx); err != nil {
			return err
		}
		// Emit the audit_logs schema (sqlc-native).
		if err := g.RenderTo("shared/db/audit_schema.sql",
			g.resolvePaths().DBDir+"/schema/audit.sql", ctx); err != nil {
			return err
		}
		// Emit the audit queries (sqlc-native).
		if err := g.RenderTo("shared/db/audit_queries.sql",
			g.resolvePaths().DBDir+"/queries/audit.sql", ctx); err != nil {
			return err
		}
	}

	return nil
}

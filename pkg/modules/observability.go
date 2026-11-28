package modules

import (
        "fmt"
)

// Observability — cache / circuit breaker / audit / idempotency / load shed /
// helmet / monitor / metrics / recover / request-id / health.
type Observability struct {
        Enabled        bool                `yaml:"enabled"`
        Cache          *Cache             `yaml:"cache,omitempty"`
        CircuitBreaker *CircuitBreaker    `yaml:"circuit_breaker,omitempty"`
        Audit          *Audit             `yaml:"audit,omitempty"`
        Idempotency    *Idempotency        `yaml:"idempotency,omitempty"`
        LoadShed       *LoadShed          `yaml:"loadshed,omitempty"`
        Helmet         *Helmet            `yaml:"helmet,omitempty"`
        Monitor        *Monitor           `yaml:"monitor,omitempty"`
        Metrics        *Metrics           `yaml:"metrics,omitempty"`
        Recover        *Recover           `yaml:"recover,omitempty"`
        RequestID      *RequestID         `yaml:"request_id,omitempty"`
        Health         *Health            `yaml:"health,omitempty"`
}

// Cache — Fiber cache middleware.
type Cache struct {
        Enabled      bool     `yaml:"enabled"`
        TTL          string   `yaml:"ttl,omitempty"`
        Prefix       string   `yaml:"prefix,omitempty"`
        Paths        []string `yaml:"paths,omitempty"`
        ExcludePaths []string `yaml:"exclude_paths,omitempty"`
        VaryBy       []string `yaml:"vary_by,omitempty"`

        // ── Computed by the generator's buildObservabilityContext() ──
        TTLGo       string   `yaml:"-"` // "5 * time.Minute"
        PathsNorm   []string `yaml:"-"` // leading-slash, no trailing-slash
        ExcludeNorm []string `yaml:"-"` // ditto
        VaryByNorm  []string `yaml:"-"` // trimmed, no empties
}

// CircuitBreaker — fiber/contrib circuitbreaker.
type CircuitBreaker struct {
        Enabled          bool              `yaml:"enabled"`
        FailureThreshold int               `yaml:"failure_threshold,omitempty"`
        HalfOpenRequests int               `yaml:"half_open_requests,omitempty"`
        SuccessThreshold int               `yaml:"success_threshold,omitempty"`
        Timeout          string            `yaml:"timeout,omitempty"`
        ApplyTo          []CBApplyTarget   `yaml:"apply_to,omitempty"`

        // ── Computed by the generator's buildObservabilityContext() ──
        TimeoutSeconds int             `yaml:"-"`
        Breakers       []CBApplyTarget `yaml:"-"` // normalized list (path guaranteed, name slugified)
}

// CBApplyTarget — one path the breaker protects.
type CBApplyTarget struct {
        Path string `yaml:"path"`
        Name string `yaml:"name,omitempty"`
}

// Audit — audit logging.
type Audit struct {
        Enabled       bool     `yaml:"enabled"`
        LogChanges    bool     `yaml:"log_changes,omitempty"`
        RetainedDays  int      `yaml:"retained_days,omitempty"`
        Events        []string `yaml:"events,omitempty"`
        RedactFields  []string `yaml:"redact_fields,omitempty"`
        ActorLocalKey string   `yaml:"actor_local_key,omitempty"`

        // ── Computed by the generator's buildObservabilityContext() ──
        EventsList    []AuditEvent `yaml:"-"`
        ManualEvents  []string     `yaml:"-"`
        Hooked        map[string][]string `yaml:"-"`
        Redacted      []string     `yaml:"-"` // normalized: lower, no _ or -
}

// AuditEvent — one parsed entry from observability.audit.events.
type AuditEvent struct {
        Name   string // "user.created"
        Const  string // "UserCreated" — Go const name
        Entity string // "user"
        Action string // "created"
        Auto   bool   // true for created/updated/deleted (auto-hookable)
}

// Idempotency — idempotency-key middleware.
type Idempotency struct {
        Enabled bool     `yaml:"enabled"`
        Header  string   `yaml:"header,omitempty"`
        TTL     string   `yaml:"ttl,omitempty"`
        Paths   []string `yaml:"paths,omitempty"`

        // ── Computed by the generator's buildObservabilityContext() ──
        TTLGo     string   `yaml:"-"` // "30 * time.Minute"
        PathsNorm []string `yaml:"-"` // leading-slash, no trailing-slash
        HeaderNorm string  `yaml:"-"` // trimmed
}

// LoadShed — load shedding.
type LoadShed struct {
        Enabled         bool   `yaml:"enabled"`
        LowerThreshold  float64 `yaml:"lower_threshold,omitempty"`
        UpperThreshold  float64 `yaml:"upper_threshold,omitempty"`
        Interval        string `yaml:"interval,omitempty"`
        RetryAfter      int    `yaml:"retry_after,omitempty"`

        // ── Computed by the generator's buildObservabilityContext() ──
        IntervalGo string `yaml:"-"` // "10 * time.Second"
}

// Helmet — security headers.
type Helmet struct {
        Enabled                bool   `yaml:"enabled"`
        HSTSMaxAge              int    `yaml:"hsts_max_age,omitempty"`
        ContentSecurityPolicy   string `yaml:"content_security_policy,omitempty"`
        CrossOriginResourcePolicy string `yaml:"cross_origin_resource_policy,omitempty"`
}

// Monitor — fiber/contrib monitor.
type Monitor struct {
        Enabled      bool   `yaml:"enabled"`
        Path         string `yaml:"path,omitempty"`
        UsernameEnv  string `yaml:"username_env,omitempty"`
        PasswordEnv  string `yaml:"password_env,omitempty"`
}

// Metrics — Prometheus metrics.
type Metrics struct {
        Enabled bool   `yaml:"enabled"`
        Port    int    `yaml:"port,omitempty"`
        Path    string `yaml:"path,omitempty"`
        Prefix  string `yaml:"prefix,omitempty"`
}

// Recover — panic recovery.
type Recover struct {
        Enabled     bool `yaml:"enabled"`
        StackTrace  bool `yaml:"stack_trace,omitempty"`
}

// RequestID — request-id propagation.
type RequestID struct {
        Enabled bool   `yaml:"enabled"`
        Header  string `yaml:"header,omitempty"`
}

// Health — health check endpoints.
type Health struct {
        Enabled     bool   `yaml:"enabled"`
        CheckRedis  bool   `yaml:"check_redis,omitempty"`
        Path        string `yaml:"path,omitempty"`
        ReadyPath   string `yaml:"ready_path,omitempty"`
        LivePath    string `yaml:"live_path,omitempty"`
}

// Validate — circuit_breaker needs apply_to entries with both path and name.
func (o *Observability) Validate(_ *Config) []ValidationError {
        var out []ValidationError
        if !o.Enabled {
                return out
        }
        if o.CircuitBreaker != nil && o.CircuitBreaker.Enabled {
                for i, t := range o.CircuitBreaker.ApplyTo {
                        if t.Path == "" || t.Name == "" {
                                out = append(out, ValidationError{
                                        Severity: SeverityWarning,
                                        Module:   "observability",
                                        Path:     "observability.circuit_breaker.apply_to[" + itoa(i) + "]",
                                        Code:     "cb.apply_to_incomplete",
                                        Message:  fmt.Sprintf("circuit_breaker.apply_to[%d] needs both path and name — entry will be ignored.", i),
                                })
                        }
                }
        }
        if o.LoadShed != nil && o.LoadShed.Enabled {
                if o.LoadShed.LowerThreshold >= o.LoadShed.UpperThreshold {
                        out = append(out, ValidationError{
                                Severity: SeverityError,
                                Module:   "observability",
                                Path:     "observability.loadshed",
                                Code:     "loadshed.bad_thresholds",
                                Message:  fmt.Sprintf("loadshed.lower_threshold (%v) must be < upper_threshold (%v).", o.LoadShed.LowerThreshold, o.LoadShed.UpperThreshold),
                        })
                }
        }
        return out
}

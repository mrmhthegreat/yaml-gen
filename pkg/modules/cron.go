package modules

import (
	"fmt"
)

// Cron — dynamic cron-job scheduler.
//
// Two modes (cron.dynamic):
//   - false (default): jobs defined in YAML, hardcoded in the binary. Pause/Resume
//     apply in-memory only (lost on restart).
//   - true: jobs stored in the cron_jobs DB table; can be added/modified/paused/
//     resumed/stopped from the frontend at runtime. The fixed YAML jobs are
//     seeded into the DB on first boot and become editable from there.
//
// Built-in jobs auto-register when their module is on:
//   - imap_email_fetch (when imap.enabled + imap.fetch_interval != "")
//   - imap_inbox_sync  (when imap.enabled + imap.fetch_sent)
//
// Each job's `function` field references a function the user's workers
// registered with cron.Register("name", fn). The cron manager resolves the
// string at runtime — no compile-time wiring.
type Cron struct {
	Enabled        bool      `yaml:"enabled"`
	Dynamic        bool      `yaml:"dynamic,omitempty"`
	Timezone       string    `yaml:"timezone,omitempty"`
	BuiltinJobs    []CronJob `yaml:"builtin_jobs,omitempty"`
	Jobs           []CronJob `yaml:"jobs,omitempty"`
	Controller     *CronController `yaml:"controller,omitempty"`
}

// CronJob — one scheduled job. Used for both builtin_jobs (auto-registered)
// and user jobs (defined under cron.jobs).
type CronJob struct {
	Name        string `yaml:"name"`
	Schedule    string `yaml:"schedule"`
	Function    string `yaml:"function"`
	Timezone    string `yaml:"timezone,omitempty"`
	Paused      bool   `yaml:"paused,omitempty"`
	Description string `yaml:"description,omitempty"`
	// Tags is a free-form list (use cases: route by category in UI).
	Tags        []string `yaml:"tags,omitempty"`
}

// CronController — REST API endpoints. Mounted at /api/cron by default.
// Only emits when cron.dynamic = true (fixed mode is read-only from the
// binary's point of view — the API would just reflect YAML state).
type CronController struct {
	Enabled      bool     `yaml:"enabled"`
	BasePath     string   `yaml:"base_path,omitempty"`
	Middleware   []string `yaml:"middleware,omitempty"`
}

// Validate — cron requires cron jobs to have name + schedule + function.
// Schedule is validated at runtime (robfig/cron accepts 5-field or
// 6-field with seconds). The `function` must be a registered name (runtime
// check; the registry is empty at config-load time).
func (c *Cron) Validate(cfg *Config) []ValidationError {
	var out []ValidationError
	if !c.Enabled {
		return nil
	}

	// Timezone default = UTC. Validate if set.
	if c.Timezone != "" {
		if !validTimezone(c.Timezone) {
			out = append(out, ValidationError{
				Severity: SeverityWarning,
				Module:   "cron",
				Path:     "cron.timezone",
				Code:     "cron.bad_tz",
				Message:  fmt.Sprintf("cron.timezone %q is not a known IANA timezone (defaults to UTC).", c.Timezone),
			})
		}
	}

	// Each job needs name + schedule + function.
	for i, j := range c.Jobs {
		if j.Name == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "cron",
				Path:     fmt.Sprintf("cron.jobs[%d]", i),
				Code:     "cron.job_no_name",
				Message:  fmt.Sprintf("cron.jobs[%d] requires a `name`.", i),
			})
		}
		if j.Schedule == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "cron",
				Path:     fmt.Sprintf("cron.jobs[%d].schedule", i),
				Code:     "cron.job_no_schedule",
				Message:  fmt.Sprintf("cron.jobs[%d] (%q) requires a `schedule` (e.g. '0 2 * * *' for daily at 2am).", i, j.Name),
			})
		}
		if j.Function == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "cron",
				Path:     fmt.Sprintf("cron.jobs[%d].function", i),
				Code:     "cron.job_no_function",
				Message:  fmt.Sprintf("cron.jobs[%d] (%q) requires a `function` (a name registered with cron.Register at boot).", i, j.Name),
			})
		}
	}

	// Cron controller enabled but dynamic is false — warn (the controller
	// is read-only for fixed jobs; the user probably wants dynamic = true).
	if c.Controller != nil && c.Controller.Enabled && !c.Dynamic {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "cron",
			Path:     "cron.controller",
			Code:     "cron.controller_needs_dynamic",
			Message:  "cron.controller.enabled=true but cron.dynamic=false: the controller will be read-only (no add/remove/pause/resume persistence). Set cron.dynamic=true to enable runtime management.",
		})
	}

	return out
}

// validTimezone is a small-but-correct IANA check. The full tz database is
// 400+ zones; we accept anything that looks like Area/Location and the
// common short-cuts ("UTC", "Local").
func validTimezone(tz string) bool {
	if tz == "" || tz == "UTC" || tz == "Local" {
		return true
	}
	// Common single-word zones Go accepts.
	switch tz {
	case "EST", "MST", "PST", "CET":
		return true
	}
	hasSlash := false
	for _, c := range tz {
		if c == '/' {
			hasSlash = true
			break
		}
	}
	return hasSlash
}

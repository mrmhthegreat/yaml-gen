package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// cron.go — Dynamic cron-job scheduler generator.
//
// Emits a robfig/cron v3-backed manager that supports TWO modes:
//   - FIXED (cron.dynamic = false): jobs defined in YAML are hardcoded; pause/
//     resume applies in-memory only (lost on restart).
//   - DYNAMIC (cron.dynamic = true): jobs live in the cron_jobs DB table; can
//     be added / paused / resumed / stopped from the frontend at runtime.
//
// Built-in jobs auto-register when their module is on:
//   - imap_email_fetch  (when imap.enabled + imap.fetch_interval != "")
//   - imap_inbox_sync   (when imap.enabled + imap.fetch_sent)
//
// Each job's `function` field references a name the user registered with
// cron.Register("name", fn func(ctx) error). The cron manager resolves the
// string to a Go function pointer at runtime — no compile-time wiring.
//
// All values are normalized + validated HERE so the templates stay
// logic-free.

// CronContext is the per-run template context for cron generation.
type CronContext struct {
	Config  *config.Config
	Project *modules.Project
	Paths   PathsInfo
	Cron    *modules.Cron
	Module  string

	// Derived / normalized fields.
	Timezone       string
	Dynamic        bool
	HasController  bool
	ControllerPath string
	Jobs           []CronJobInfo
	BuiltinJobs    []CronJobInfo
	// HasIMAP gates the built-in email_fetch + inbox_sync emission.
	HasIMAP bool
}

// CronJobInfo is one job's normalized form for the template.
type CronJobInfo struct {
	Name        string
	Schedule    string
	Function    string
	Timezone    string
	Paused      bool
	Description string
	Tags        []string
}

// normalizeTimezone defaults to UTC + uppercases well-known short-cuts.
func normalizeTimezone(tz string) string {
	if tz == "" {
		return "UTC"
	}
	return tz
}

// normalizeJob converts a modules.CronJob to CronJobInfo, defaulting timezone
// and trimming whitespace.
func normalizeJob(j modules.CronJob, fallbackTZ string) CronJobInfo {
	return CronJobInfo{
		Name:        strings.TrimSpace(j.Name),
		Schedule:    strings.TrimSpace(j.Schedule),
		Function:    strings.TrimSpace(j.Function),
		Timezone:    normalizeTimezone(or2(j.Timezone, fallbackTZ)),
		Paused:      j.Paused,
		Description: strings.TrimSpace(j.Description),
		Tags:        j.Tags,
	}
}

// builtinEmailFetchJob returns the auto-on email_fetch job spec.
func builtinEmailFetchJob(fallbackTZ string) CronJobInfo {
	return CronJobInfo{
		Name:        "imap_email_fetch",
		Schedule:    "*/5 * * * *",
		Function:    "imap.FetchInbox",
		Timezone:    normalizeTimezone(fallbackTZ),
		Description: "Auto-on when imap.enabled + imap.fetch_interval != \"\"",
		Tags:        []string{"imap", "builtin"},
	}
}

// builtinInboxSyncJob returns the auto-on inbox_sync job spec.
func builtinInboxSyncJob(fallbackTZ string) CronJobInfo {
	return CronJobInfo{
		Name:        "imap_inbox_sync",
		Schedule:    "0 * * * *",
		Function:    "imap.SyncInbox",
		Timezone:    normalizeTimezone(fallbackTZ),
		Description: "Auto-on when imap.enabled + imap.fetch_sent",
		Tags:        []string{"imap", "builtin"},
	}
}

func (g *Generator) buildCronContext() *CronContext {
	cfg := g.Config
	if cfg.Cron == nil || !cfg.Cron.Enabled {
		return nil
	}

	c := cfg.Cron
	ctx := &CronContext{
		Config:   cfg,
		Project:  &cfg.Project,
		Paths:    g.resolvePaths(),
		Cron:     c,
		Module:   cfg.Project.Module,
		Timezone: normalizeTimezone(c.Timezone),
		Dynamic:  c.Dynamic,
	}

	// Build the builtin jobs list:
	//   1. If user explicitly listed builtin_jobs in YAML, use them verbatim
	//      (override schedules).
	//   2. Otherwise auto-on the relevant ones based on imap.enabled + flags.
	hasIMAP := cfg.IMAP != nil && cfg.IMAP.Enabled
	ctx.HasIMAP = hasIMAP
	if len(c.BuiltinJobs) > 0 {
		for _, j := range c.BuiltinJobs {
			ctx.BuiltinJobs = append(ctx.BuiltinJobs, normalizeJob(j, ctx.Timezone))
		}
	} else {
		// Auto-on based on imap state.
		if hasIMAP {
			if cfg.IMAP.FetchInterval != "" {
				ctx.BuiltinJobs = append(ctx.BuiltinJobs, builtinEmailFetchJob(ctx.Timezone))
			}
			if cfg.IMAP.FetchSent {
				ctx.BuiltinJobs = append(ctx.BuiltinJobs, builtinInboxSyncJob(ctx.Timezone))
			}
		}
	}

	// Normalize user jobs.
	for _, j := range c.Jobs {
		ctx.Jobs = append(ctx.Jobs, normalizeJob(j, ctx.Timezone))
	}

	// Controller.
	if c.Controller != nil && c.Controller.Enabled {
		ctx.HasController = true
		base := strings.TrimSpace(c.Controller.BasePath)
		if base == "" {
			base = "/api/cron"
		}
		// Strip trailing slash.
		base = strings.TrimRight(base, "/")
		ctx.ControllerPath = base
	}

	return ctx
}

// GenerateCron emits the cron scheduler + REST API when cron.enabled = true.
//
// Emits into <output>/<project.dir>/pkg/cron/ and
// <output>/<project.dir>/internal/api/handlers/cron.go when controller.enabled.
// Also emits internal/db/schema/cron_jobs.sql + internal/db/queries/cron_jobs.sql
// (sqlc-native — user runs `sqlc generate`).
func (g *Generator) GenerateCron() error {
	ctx := g.buildCronContext()
	if ctx == nil {
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	// pkg/cron/registry.go — function registry (Register / Resolve).
	if err := g.RenderTo("shared/pkg/cron/registry.go",
		g.resolvePaths().CornDir+"/registry.go", ctx); err != nil {
		return err
	}

	// pkg/cron/manager.go — robfig/cron v3-backed Manager with Pause/Resume/Stop/Add/Remove.
	if err := g.RenderTo("shared/pkg/cron/manager.go",
		g.resolvePaths().CornDir+"/manager.go", ctx); err != nil {
		return err
	}

	// pkg/cron/store.go — DB-backed store (sqlc) when dynamic = true.
	if ctx.Dynamic {
		if err := g.RenderTo("shared/pkg/cron/store.go",
			g.resolvePaths().CornDir+"/store.go", ctx); err != nil {
			return err
		}
	}

	// REST API handler when controller.enabled.
	if ctx.HasController {
		if err := g.RenderTo("internal/api/handlers/corn_handlers.go",
			prefix+"internal/api/handlers/cron.go", ctx); err != nil {
			return err
		}
	}

	// SQL schema + queries (always emit when cron.enabled — the schema is
	// referenced by both dynamic and fixed modes; fixed mode just doesn't
	// write to it at runtime).
	if err := g.RenderTo("shared/db/cron_jobs_schema.sql",
		g.resolvePaths().DBDir+"/schema/cron_jobs.sql", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/db/cron_jobs_queries.sql",
		g.resolvePaths().DBDir+"/queries/cron_jobs.sql", ctx); err != nil {
		return err
	}

	// builtin email_fetch / inbox_sync function placeholders — emitted when
	// imap.enabled so the user can wire their IMAP logic into them.
	if ctx.HasIMAP {
		if err := g.RenderTo("shared/pkg/cron/builtin_imap.go",
			g.resolvePaths().CornDir+"/builtin_imap.go", ctx); err != nil {
			return err
		}
	}

	return nil
}

// formatCronJobForLog is a small helper used by the generator's log output.
// Not currently called from the template — kept for future use.
func (j CronJobInfo) formatCronJobForLog() string {
	tags := ""
	if len(j.Tags) > 0 {
		tags = fmt.Sprintf(" [%s]", strings.Join(j.Tags, ","))
	}
	paused := ""
	if j.Paused {
		paused = " (paused)"
	}
	return fmt.Sprintf("%s %s -> %s%s%s", j.Schedule, j.Name, j.Function, tags, paused)
}

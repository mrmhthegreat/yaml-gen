package generator

import (
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// QueueContext is the per-run template context for queue generation.
type QueueContext struct {
	Config  *config.Config
	Project *modules.Project
	Queue   *modules.Queue
	Module  string
	Paths   PathsInfo

	// Derived / normalized fields.
	Workers      int       // default 10 when zero
	RetryDelayGo string    // "10 * time.Second" — defaults to 10s
	Jobs         []JobInfo // normalized list

	// WorkersImport — import path of the generated handlers package
	// (sandbox/<dir>/pkg/workers). Empty when there are no jobs.
	WorkersImport string

	// WorkersPkg — the package name of the generated handlers stubs
	// ("workers" unless every handler ref says otherwise).
	WorkersPkg string
}

// JobInfo is one job's normalized form for the template.
type JobInfo struct {
	Name    string
	Handler string // as written in YAML ("workers.SendEmailHandler")
	Pkg     string // package qualifier ("workers") — used in worker.go
	Func    string // handler func name ("SendEmailHandler") — used in worker.go + stubs
}

func (g *Generator) buildQueueContext() *QueueContext {
	cfg := g.Config
	if cfg.Queue == nil || !cfg.Queue.Enabled {
		return nil
	}

	q := cfg.Queue
	ctx := &QueueContext{
		Config:  cfg,
		Paths:   g.resolvePaths(),
		Project: &cfg.Project,
		Queue:   q,
		Module:  cfg.Project.Module,
		Workers: q.Workers,
	}

	if ctx.Workers <= 0 {
		ctx.Workers = 10
	}

	// Normalize retry_delay: "10s" / "5m" / 10 (seconds) → "10 * time.Second".
	retryDelay := strings.TrimSpace(q.RetryDelay)
	if retryDelay == "" {
		retryDelay = "10s"
	}
	secs, err := parseDurationObs(retryDelay, "queue.retry_delay")
	if err != nil {
		ctx.RetryDelayGo = "10 * time.Second"
	} else {
		ctx.RetryDelayGo = goDurationObs(secs)
	}

	// Normalize jobs: name (required), handler (default = <Name>Handler).
	// Handler refs are "pkg.Func" (e.g. "workers.SendEmailHandler"); a bare
	// "SendEmailHandler" defaults to the "workers" package. The generator
	// emits a matching stub file (pkg/workers) so the project compiles — the
	// user fills the stubs in.
	jobs := []JobInfo{}
	for _, j := range q.Jobs {
		handler := or2(j.Handler, j.Name+"Handler")
		pkg, fn := "workers", handler
		if i := strings.LastIndex(handler, "."); i > 0 {
			pkg = handler[:i]
			fn = handler[i+1:]
		}
		jobs = append(jobs, JobInfo{
			Name:    j.Name,
			Handler: handler,
			Pkg:     pkg,
			Func:    fn,
		})
	}
	ctx.Jobs = jobs
	paths := g.resolvePaths()
	ctx.WorkersImport = paths.Workers
	ctx.WorkersPkg = "workers"
	if len(jobs) > 0 {
		ctx.WorkersPkg = jobs[0].Pkg
	}
	return ctx
}

// GenerateQueue emits the worker package when queue.enabled is true.
// It also emits the handlers stub package (pkg/workers) referenced by
// queue.jobs[].handler — without it the generated worker.go references
// functions that exist nowhere ("undefined: workers").
func (g *Generator) GenerateQueue() error {
	ctx := g.buildQueueContext()
	if ctx == nil {
		return nil
	}

	if err := g.RenderTo("shared/queue/worker.go",
		g.resolvePaths().WorkerDir+"/worker.go", ctx); err != nil {
		return err
	}

	return g.RenderTo("shared/queue/handlers.go",
		g.resolvePaths().WorkersDir+"/workers.go", ctx)
}

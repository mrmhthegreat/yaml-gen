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
}

// JobInfo is one job's normalized form for the template.
type JobInfo struct {
	Name    string
	Handler string // defaults to <Name>Handler when empty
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
	jobs := []JobInfo{}
	for _, j := range q.Jobs {
		jobs = append(jobs, JobInfo{
			Name:    j.Name,
			Handler: or2(j.Handler, j.Name+"Handler"),
		})
	}
	ctx.Jobs = jobs
	return ctx
}

// GenerateQueue emits the worker package when queue.enabled is true.
func (g *Generator) GenerateQueue() error {
	ctx := g.buildQueueContext()
	if ctx == nil {
		return nil
	}

	return g.RenderTo("shared/queue/worker.go",
		g.resolvePaths().WorkerDir+"/worker.go", ctx)
}

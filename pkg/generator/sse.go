package generator

import (
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// SSEContext is the per-run template context for SSE generation.
type SSEContext struct {
	Config  *config.Config
	Project *modules.Project
	SSE     *modules.SSE
	Module  string
	Paths   PathsInfo

	// Derived / normalized fields.
	Endpoint string
	Events   []string
}

func (g *Generator) buildSSEContext() *SSEContext {
	cfg := g.Config
	if cfg.SSE == nil || !cfg.SSE.Enabled {
		return nil
	}
	s := cfg.SSE
	endpoint := s.Endpoint
	if endpoint == "" {
		endpoint = "/api/events/stream"
	}
	return &SSEContext{
		Config:   cfg,
		Project:  &cfg.Project,
		SSE:      s,
		Paths:    g.resolvePaths(),
		Module:   cfg.Project.Module,
		Endpoint: endpoint,
		Events:   s.Events,
	}
}

// GenerateSSE emits the SSE handler file when sse.enabled = true.
//
// Emits into <output>/<project.dir>/internal/api/handlers/sse.go.
func (g *Generator) GenerateSSE() error {
	ctx := g.buildSSEContext()
	if ctx == nil {
		return nil
	}

	dir := ctx.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	return g.RenderTo("internal/api/handlers/sse_handlers.go",
		prefix+"internal/api/handlers/sse.go", ctx)
}

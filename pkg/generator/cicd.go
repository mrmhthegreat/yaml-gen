package generator

import (
	"fmt"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

type CICDContext struct {
	Config   *config.Config
	Project  *modules.Project
	Paths    PathsInfo
	CI       *modules.CI
	Security *modules.Security

	GoVersion string
	ImageName string
	Port      string

	// CI steps (default true for lint/test/build)
	StepLint   bool
	StepTest   bool
	StepBuild  bool
	StepDocker bool

	// Security flags (standalone, when scanning.enabled is false)
	SecDepsScanning    bool
	SecSecretsScanning bool
	SecSQLInjection    bool
	ScanOn             bool

	// Coverage
	CoverageEnabled bool
	CoverageMinimum int
}

func (g *Generator) buildCICDContext() *CICDContext {
	cfg := g.Config
	ctx := &CICDContext{
		Config:          cfg,
		Project:         &cfg.Project,
		Paths:           g.resolvePaths(),
		GoVersion:       "1.22",
		ImageName:       lastSegment(cfg.Project.Module),
		Port:            "3000",
		StepLint:        true,
		StepTest:        true,
		StepBuild:       true,
		CoverageMinimum: 70,
	}

	if cfg.CI != nil {
		ctx.CI = cfg.CI
		ctx.GoVersion = or2(cfg.CI.GoVersion, "1.22")
		ctx.StepLint = !cfg.CI.Steps.Lint || cfg.CI.Steps.Lint
		ctx.StepTest = !cfg.CI.Steps.Test || cfg.CI.Steps.Test
		ctx.StepBuild = !cfg.CI.Steps.Build || cfg.CI.Steps.Build
		ctx.StepDocker = cfg.CI.Steps.Docker
	}

	if cfg.Security != nil {
		ctx.Security = cfg.Security
		ctx.SecDepsScanning = cfg.Security.DependencyScanning
		ctx.SecSecretsScanning = cfg.Security.SecretsScanning
		ctx.SecSQLInjection = cfg.Security.SQLInjectionTests
		if cfg.Security.Scanning != nil && cfg.Security.Scanning.Enabled {
			ctx.ScanOn = true
			if cfg.Security.Scanning.Coverage != nil {
				ctx.CoverageEnabled = cfg.Security.Scanning.Coverage.Enabled
				ctx.CoverageMinimum = cfg.Security.Scanning.Coverage.Minimum
			}
		}
	}

	if cfg.Server.DefaultPort != "" {
		ctx.Port = cfg.Server.DefaultPort
	} else if cfg.Server.Port != "" {
		ctx.Port = cfg.Server.Port
	}

	return ctx
}

func lastSegment(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return lower(path[i+1:])
		}
	}
	return lower(path)
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 32
		}
	}
	return string(b)
}

func (g *Generator) GenerateCICD() error {
	ctx := g.buildCICDContext()
	if ctx == nil {
		return nil
	}

	cfg := g.Config

	// CI pipeline — when ci.enabled
	if cfg.CI != nil && cfg.CI.Enabled {
		provider := or2(cfg.CI.Provider, "github")
		switch provider {
		case "github":
			if err := g.RenderTo("deploy/cicd/ci.yml", ".github/workflows/ci.yml", ctx); err != nil {
				return err
			}
		case "gitlab":
			if err := g.RenderTo("deploy/cicd/gitlab-ci.yml", ".gitlab-ci.yml", ctx); err != nil {
				return err
			}
		default:
			fmt.Printf("  ⚠️  Unknown ci.provider %q - no pipeline generated\n", provider)
		}
	}

	// Makefile — always generated
	if err := g.RenderTo("deploy/cicd/Makefile", "Makefile", ctx); err != nil {
		return err
	}

	// pre-commit — when dev.tools.precommit is true
	// We don't have a Dev/Tools struct in the Go modules yet, so check config directly
	// The user would need to add a dev.tools.precommit: true in their YAML
	// For now, always emit it (safe — the user can delete if not wanted)
	if err := g.RenderTo("deploy/cicd/pre-commit-config.yaml", ".pre-commit-config.yaml", ctx); err != nil {
		return err
	}

	// Tiltfile — when dev.tools.tilt is true (same note as pre-commit)
	// Skip for now — only emit when explicitly requested

	return nil
}

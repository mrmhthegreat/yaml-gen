package generator

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// generatedGoVersion is the `go` line of every generated go.mod and go.work. CI and
// Docker must use at least this version: setup-go and the golang images do not
// download a newer toolchain, so an older one fails before compiling anything.
const generatedGoVersion = "1.26.10"

// atLeastGenerated returns v, or generatedGoVersion when v is empty or older.
func atLeastGenerated(v string) string {
	parse := func(s string) (n [3]int) {
		for i, part := range strings.SplitN(s, ".", 3) {
			n[i], _ = strconv.Atoi(part)
		}
		return n
	}
	have, need := parse(v), parse(generatedGoVersion)
	for i := range need {
		if have[i] != need[i] {
			if have[i] > need[i] {
				return v
			}
			return generatedGoVersion
		}
	}
	return v
}

// goPackages is the package pattern for every generated module. The project root
// holds only go.work, so a plain ./... there matches nothing and fails.
func (g *Generator) goPackages() string {
	pkgs := "./" + or2(g.Config.Project.Dir, ".") + "/..."
	if p := g.resolvePaths(); p.SharedEnabled && p.SharedModule != "" {
		pkgs += " ./" + p.SharedDir + "/..."
	}
	return pkgs
}

// ciStep reports whether ci.steps.<name> is on. A step the YAML does not mention
// is on; only an explicit `false` turns it off.
func (g *Generator) ciStep(name string) bool {
	ci, _ := g.Config.Raw["ci"].(map[string]interface{})
	steps, _ := ci["steps"].(map[string]interface{})
	on, set := steps[name].(bool)
	return !set || on
}

type CICDContext struct {
	Packages  string
	SharedDir string // "" when there is no separate shared module
	Compose   bool
	SwagOn    bool
	SwagDirs  string
	Config    *config.Config
	Project   *modules.Project
	Paths     PathsInfo
	CI        *modules.CI
	Security  *modules.Security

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
		GoVersion:       generatedGoVersion,
		ImageName:       lastSegment(cfg.Project.Module),
		Port:            "3000",
		StepLint:        true,
		StepTest:        true,
		StepBuild:       true,
		CoverageMinimum: 70,
	}

	ctx.Packages = g.goPackages()
	if ctx.Paths.SharedEnabled && ctx.Paths.SharedModule != "" {
		ctx.SharedDir = ctx.Paths.SharedDir
	}
	ctx.Compose = cfg.Deployment != nil && cfg.Deployment.LoadBalancer != nil && cfg.Deployment.LoadBalancer.Type != "" // same rule as GenerateDeployment
	ctx.SwagOn = cfg.Swagger != nil && cfg.Swagger.Enabled
	ctx.SwagDirs = strings.ReplaceAll(g.swagDirs(), ",", " ")

	if cfg.CI != nil {
		ctx.CI = cfg.CI
		ctx.GoVersion = atLeastGenerated(cfg.CI.GoVersion)
		ctx.StepLint = g.ciStep("lint")
		ctx.StepTest = g.ciStep("test")
		ctx.StepBuild = g.ciStep("build")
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

	if ctx.SwagOn {
		if err := g.writeOnce(or2(cfg.Project.Dir, ".")+"/.swaggo", swagOverrides); err != nil {
			return err
		}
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

package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// Produces CI pipelines (security.yml) and Make targets (Makefile.security)
// for SCA, SAST, secrets, container, IaC scanning.
// Also emits tool config files (trivy.yaml, .gosec.json, .semgrep.yml,
// sonar-project.properties) when the matching tools are enabled.

var securityToolCategories = []string{"sca", "sast", "secrets", "container", "iac"}
var securitySeverityOrder = []string{"UNKNOWN", "LOW", "MEDIUM", "HIGH", "CRITICAL"}
var securitySBOMFormats = map[string]string{
	"cyclonedx": "cyclonedx-json",
	"spdx":      "spdx-json",
}

func normalizeSeverity(value string) string {
	if value == "" {
		value = "HIGH"
	}
	parts := []string{}
	for _, p := range strings.Split(value, ",") {
		p = strings.ToUpper(strings.TrimSpace(p))
		if p != "" {
			parts = append(parts, p)
		}
	}
	valid := []string{}
	for _, p := range parts {
		for _, s := range securitySeverityOrder {
			if p == s {
				valid = append(valid, p)
				break
			}
		}
	}
	if len(valid) == 0 {
		valid = []string{"HIGH"}
	}
	lowest := len(securitySeverityOrder)
	for _, p := range valid {
		for i, s := range securitySeverityOrder {
			if p == s && i < lowest {
				lowest = i
			}
		}
	}
	return strings.Join(securitySeverityOrder[lowest:], ",")
}

type SecurityContext struct {
	Packages string
	Config   *config.Config
	Project  *modules.Project
	Scanning *modules.Scanning
	Paths    PathsInfo

	// Resolved/normalized fields
	ContainerThreshold string
	SBOMFormat         string
	EnabledTools       []string
	GoVersion          string
	ImageName          string
}

func (g *Generator) buildSecurityContext() *SecurityContext {
	cfg := g.Config
	if cfg.Security == nil || cfg.Security.Scanning == nil || !cfg.Security.Scanning.Enabled {
		return nil
	}

	scan := cfg.Security.Scanning
	ctx := &SecurityContext{
		Config:   cfg,
		Project:  &cfg.Project,
		Scanning: scan,
		Paths:    g.resolvePaths(),
	}

	// Container severity threshold
	ctx.ContainerThreshold = "HIGH,CRITICAL"
	if scan.Container != nil {
		ctx.ContainerThreshold = normalizeSeverity(scan.Container.SeverityThreshold)
	}

	// SBOM format
	ctx.SBOMFormat = "cyclonedx-json"
	if scan.SBOM != nil && scan.SBOM.Format != "" {
		f := scan.SBOM.Format
		if mapped, ok := securitySBOMFormats[f]; ok {
			ctx.SBOMFormat = mapped
		} else {
			ctx.SBOMFormat = f
		}
	}

	// Enabled tools across all categories
	for _, cat := range securityToolCategories {
		var domain *modules.ScanningDomain
		switch cat {
		case "sca":
			domain = scan.SCA
		case "sast":
			domain = scan.SAST
		case "secrets":
			// SecretsScanning has its own type — extract tools
			if scan.Secrets != nil && scan.Secrets.Enabled {
				ctx.EnabledTools = append(ctx.EnabledTools, scan.Secrets.Tools...)
			}
			continue
		case "container":
			domain = scan.Container
		case "iac":
			domain = scan.IAC
		}
		if domain != nil && domain.Enabled {
			ctx.EnabledTools = append(ctx.EnabledTools, domain.Tools...)
		}
	}

	// Go version from CI config
	ctx.GoVersion = generatedGoVersion
	ctx.Packages = g.goPackages()
	if cfg.CI != nil && cfg.CI.GoVersion != "" {
		ctx.GoVersion = atLeastGenerated(cfg.CI.GoVersion)
	}

	// Image name = last segment of module path, lowercased
	modulePath := cfg.Project.Module
	if idx := strings.LastIndex(modulePath, "/"); idx >= 0 {
		ctx.ImageName = strings.ToLower(modulePath[idx+1:])
	} else {
		ctx.ImageName = strings.ToLower(modulePath)
	}

	return ctx
}

func (g *Generator) GenerateSecurity() error {
	ctx := g.buildSecurityContext()
	if ctx == nil {
		return nil
	}

	// GitHub Actions workflow
	ciProvider := "github"
	if g.Config.CI != nil && g.Config.CI.Provider != "" {
		ciProvider = g.Config.CI.Provider
	}
	if ciProvider == "github" {
		if err := g.RenderTo("deploy/security/security.yml",
			".github/workflows/security.yml", ctx); err != nil {
			return err
		}
	} else {
		fmt.Printf("  ⚠️  CI provider %q has no security pipeline template\n", ciProvider)
	}

	// Makefile.security
	if err := g.RenderTo("deploy/security/Makefile.security",
		"infra/security/Makefile.security", ctx); err != nil {
		return err
	}

	// Tool config files
	for _, tool := range ctx.EnabledTools {
		switch tool {
		case "trivy":
			if err := g.RenderTo("deploy/security/trivy.yaml",
				"infra/security/trivy.yaml", ctx); err != nil {
				return err
			}
		case "gosec":
			if err := g.RenderTo("deploy/security/.gosec.json",
				"infra/security/.gosec.json", ctx); err != nil {
				return err
			}
		case "semgrep":
			if err := g.RenderTo("deploy/security/.semgrep.yml",
				"infra/security/.semgrep.yml", ctx); err != nil {
				return err
			}
		}
	}

	// SonarQube
	if ctx.Scanning.SonarQube != nil && ctx.Scanning.SonarQube.Enabled {
		if err := g.RenderTo("deploy/security/sonar-project.properties",
			"sonar-project.properties", ctx); err != nil {
			return err
		}
	}

	return nil
}

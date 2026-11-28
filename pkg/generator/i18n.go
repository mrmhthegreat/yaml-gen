package generator

import (
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// i18n.go is the Go port of the user's i18n template — emits pkg/i18n/i18n.go
// with DetectLanguage / Translate / TranslateS / TranslateMap / MergeMaps
// helpers. The file is tiny and static (only the default_lang string is
// substituted from the YAML config).
//
// Files emitted:
//   - pkg/i18n/i18n.go — when i18n.enabled

// I18NContext is the per-run template context for the i18n template.
type I18NContext struct {
	Config *config.Config
	I18N   *modules.I18N
	// DefaultLang — I18N.DefaultLang with "en" fallback applied.
	DefaultLang string
}

// buildI18NContext returns nil when i18n is disabled.
func (g *Generator) buildI18NContext() *I18NContext {
	cfg := g.Config
	if cfg.I18N == nil || !cfg.I18N.Enabled {
		return nil
	}
	dl := cfg.I18N.DefaultLang
	if dl == "" {
		dl = "en"
	}
	return &I18NContext{
		Config:      cfg,
		I18N:        cfg.I18N,
		DefaultLang: dl,
	}
}

// GenerateI18N emits pkg/i18n/i18n.go with the language helpers.
// No-op when i18n is disabled.
func (g *Generator) GenerateI18N() error {
	ctx := g.buildI18NContext()
	if ctx == nil {
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	return g.RenderTo("pkg/i18n/i18n.go", prefix+"pkg/i18n/i18n.go", ctx)
}

// WebKitContext is the template context of the shared net/http web kit.
type WebKitContext struct {
	Config *config.Config
	// I18N is nil when i18n is disabled (the i18n half of the kit is then not generated).
	I18N *modules.I18N
}

// GenerateWebKit emits pkg/webkit/webkit.go for gin and chi: template rendering, body
// binding and i18n on plain net/http. Fiber has built-in equivalents, so it is skipped.
func (g *Generator) GenerateWebKit() error {
	if g.frameworkName() == "fiber" {
		return nil
	}
	cfg := g.Config
	// always generated for gin / chi: BindBody (used by the API handlers) lives here too
	ctx := &WebKitContext{Config: cfg}
	if cfg.I18N != nil && cfg.I18N.Enabled {
		ctx.I18N = cfg.I18N
	}
	prefix := ""
	if dir := cfg.Project.Dir; dir != "" {
		prefix = dir + "/"
	}
	return g.RenderTo("shared/pkg/webkit/webkit.go", prefix+"pkg/webkit/webkit.go", ctx)
}

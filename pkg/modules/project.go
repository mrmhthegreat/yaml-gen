package modules

import "fmt"

// Project — SECTION 1 (globals). The project block controls the Go module
// path and which model "owns its own record" for ownership scoping.
type Project struct {
	Module         string `yaml:"module"`          // [C] Go module path
	Dir            string `yaml:"dir,omitempty"`   // [O] output sub-directory
	UserModelName  string `yaml:"user_model_name"` // [C] MUST match a model name
	RepositoryName string `yaml:"repository_name,omitempty"`

	// Framework — the HTTP framework the generated service uses. The
	// generator ships templates for fiber (v3), gin and chi; "net/http"
	// is accepted (validated) but ships no templates (the generator
	// falls back to the fiber variants at render time). Default "fiber"
	// when unset.
	Framework string `yaml:"framework,omitempty"`
}

// supportedFrameworks — the HTTP frameworks the config validates. The
// generator only emits Fiber v3 templates today; "gin", "net/http",
// "chi" are accepted so the user can wire their own template set later.
var supportedFrameworks = map[string]bool{
	"fiber":    true,
	"gin":      true,
	"net/http": true,
	"chi":      true,
}

// Helpers — utility helper packages. Each is a feature toggle.
type Helpers struct {
	MathHelpers       bool `yaml:"math_helpers"`
	StringHelpers     bool `yaml:"string_helpers"`
	RandomHelpers     bool `yaml:"random_helpers"`
	TimeHelpers       bool `yaml:"time_helpers"`
	ValidationHelpers bool `yaml:"validation_helpers"`
}

// Validate ensures module + user_model_name are set (hard errors) — these
// are the gates the rest of the generator depends on.
//
// Framework validation:
//   - empty  → defaults to "fiber" (no error emitted).
//   - "fiber", "gin", "chi" → happy path (templates ship for all three).
//   - "net/http" → accepted; the generator falls back to the fiber
//     template variants at render time (with a warning per missing file).
//   - anything else → hard error.
func (p *Project) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if p.Module == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "project",
			Path:     "project.module",
			Code:     "project.module_required",
			Message:  "project.module is required (Go module path).",
		})
	}
	if p.UserModelName == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "project",
			Path:     "project.user_model_name",
			Code:     "project.user_model_required",
			Message:  "project.user_model_name is required (must match a model under models:).",
		})
	}

	// Default framework to fiber when unset.
	fw := p.Framework
	if fw == "" {
		fw = "fiber"
	}
	if !supportedFrameworks[fw] {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "project",
			Path:     "project.framework",
			Code:     "project.framework_unknown",
			Message:  fmt.Sprintf("project.framework %q is not supported. Valid: fiber, gin, net/http, chi.", p.Framework),
		})
	}
	// Note: gin/chi templates now ship alongside fiber; the "no templates
	// shipped" warning is gone. When a framework-specific template is
	// missing, the generator falls back to the fiber variant + logs a
	// warning at render time so the user knows to port the missing one.
	return out
}

package modules

import (
	"fmt"
)

// CI — CI/CD config.
type CI struct {
	Enabled   bool    `yaml:"enabled"`
	Provider  string  `yaml:"provider,omitempty"` // github | gitlab
	GoVersion string  `yaml:"go_version,omitempty"`
	Steps     CISteps `yaml:"steps,omitempty"`
}

// CISteps — which CI steps to enable.
type CISteps struct {
	Lint   bool `yaml:"lint,omitempty"`
	Test   bool `yaml:"test,omitempty"`
	Build  bool `yaml:"build,omitempty"`
	Docker bool `yaml:"docker,omitempty"`
	Deploy bool `yaml:"deploy,omitempty"`
}

// Validate — provider must be github or gitlab.
func (c *CI) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !c.Enabled {
		return out
	}
	if c.Provider != "" && c.Provider != "github" && c.Provider != "gitlab" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "ci",
			Path:     "ci.provider",
			Code:     "ci.provider_invalid",
			Message:  fmt.Sprintf("ci.provider %q is not supported (use github or gitlab).", c.Provider),
		})
	}
	if c.GoVersion == "" {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "ci",
			Path:     "ci.go_version",
			Code:     "ci.go_version_defaulted",
			Message:  "ci.go_version is empty — defaulting to the Go version of the generated go.mod.",
		})
	}
	return out
}

package modules

import (
	"fmt"
)

// Swagger — OpenAPI doc generation.
type Swagger struct {
	Enabled     bool           `yaml:"enabled"`
	Title       string         `yaml:"title,omitempty"`
	Description string         `yaml:"description,omitempty"`
	Version     string         `yaml:"version,omitempty"`
	Host        string         `yaml:"host,omitempty"`
	BasePath    string         `yaml:"base_path,omitempty"`
	Schemes     []string       `yaml:"schemes,omitempty"`
	Contact     SwaggerContact `yaml:"contact,omitempty"`
	License     SwaggerLicense `yaml:"license,omitempty"`
}

// SwaggerContact — contact info block.
type SwaggerContact struct {
	Name  string `yaml:"name,omitempty"`
	Email string `yaml:"email,omitempty"`
}

// SwaggerLicense — license info block.
type SwaggerLicense struct {
	Name string `yaml:"name,omitempty"`
	URL  string `yaml:"url,omitempty"`
}

// Validate — Schemes must be http and/or https.
func (s *Swagger) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !s.Enabled {
		return out
	}
	for _, sc := range s.Schemes {
		if sc != "http" && sc != "https" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "swagger",
				Path:     "swagger.schemes",
				Code:     "swagger.scheme_invalid",
				Message:  fmt.Sprintf("swagger.schemes entry %q must be http or https.", sc),
			})
		}
	}
	return out
}

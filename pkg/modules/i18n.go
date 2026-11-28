package modules

import (
        "fmt"
)

// I18N — internationalisation (language codes).
type I18N struct {
        Enabled     bool       `yaml:"enabled"`
        RootPath    string     `yaml:"root_path,omitempty"`
        DefaultLang string     `yaml:"default_lang,omitempty"`
        Languages   []Language `yaml:"languages,omitempty"`
}

// Language — one activated language.
type Language struct {
        Name string `yaml:"name"`
        Code string `yaml:"code"`
}

// TemplateEngine — server-rendered template engine.
type TemplateEngine struct {
        Enabled    bool   `yaml:"enabled"`
        Extension  string `yaml:"extension,omitempty"`
        Reload     bool   `yaml:"reload,omitempty"`
        TimeFormat string `yaml:"time_format,omitempty"`
}

// StaticFiles — static asset serving.
type StaticFiles struct {
        Enabled bool   `yaml:"enabled"`
        Route   string `yaml:"route,omitempty"`
}

// Validate — I18N languages must have both name + code.
func (i *I18N) Validate(_ *Config) []ValidationError {
        var out []ValidationError
        if !i.Enabled {
                return out
        }
        for idx, l := range i.Languages {
                if l.Code == "" {
                        out = append(out, ValidationError{
                                Severity: SeverityError,
                                Module:  "i18n",
                                Path:    "i18n.languages[" + l.Name + "]",
                                Code:    "i18n.language_code_required",
                                Message: fmt.Sprintf("i18n.languages[%d]: language code is required.", idx),
                        })
                }
        }
        return out
}

// Validate — TemplateEngine needs an extension when enabled.
func (t *TemplateEngine) Validate(_ *Config) []ValidationError {
        var out []ValidationError
        if t.Enabled && t.Extension == "" {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "template_engine",
                        Path:     "template_engine.extension",
                        Code:     "template_engine.extension_defaulted",
                        Message:  "template_engine.extension is empty — defaulting to .html.",
                })
        }
        return out
}

// Validate — StaticFiles needs a route when enabled.
func (s *StaticFiles) Validate(_ *Config) []ValidationError {
        var out []ValidationError
        if s.Enabled && s.Route == "" {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "static_files",
                        Path:     "static_files.route",
                        Code:     "static_files.route_defaulted",
                        Message:  "static_files.route is empty — defaulting to /static.",
                })
        }
        return out
}

package modules

import (
	"fmt"
)

// Share — cross-service shared code generation. When enabled, the listed
// layers go to <output>/<dir>/<layer>; with `module:` set they become
// their own Go module.
type Share struct {
	Enabled bool     `yaml:"enabled"`
	Dir     string   `yaml:"dir,omitempty"`
	Module  string   `yaml:"module,omitempty"`
	Layers  []string `yaml:"layers,omitempty"`
}

// validShareLayers — every layer name the loader recognises. A bad name
// is a hard error so the user sees the typo immediately.
var validShareLayers = map[string]bool{
	"domain": true, "repository": true, "dto": true, "response": true,
	"db": true, "types": true,
	"rbac": true, "email": true, "notification": true, "fcm": true,
	"jwt": true, "storage": true, "config": true, "corn": true, "payment": true, "worker": true,
}

// Layers that import the types package — when `module:` is set (separate
// Go module), `types` must ALSO be in the list (otherwise the shared
// module can't reach into a service's internal/types).
var needsTypesLayers = map[string]bool{
	"db": true, "dto": true, "response": true,
}

// Layers that import the sqlc db package — `db` must be shared alongside
// any of these when `module:` is set.
var needsDBLayers = map[string]bool{
	"repository": true, "dto": true, "response": true,
	"rbac": true, "email": true, "notification": true, "fcm": true, "config": true, "payment": true,
}

// Validate — every layer name must be known; cross-module import rules
// apply only when `module:` is set (separate Go module).
//
// 'config' is REFUSED in share.layers — it's service-specific (the
// service's name, port, DB URL, etc. live there). Sharing it would force
// every service to use the same config, which defeats the purpose of
// having one service per binary.
func (s *Share) Validate(c *Config) []ValidationError {
	var out []ValidationError
	if !s.Enabled {
		return out
	}
	has := map[string]bool{}
	for _, l := range s.Layers {
		if !validShareLayers[l] {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "share",
				Path:     "share.layers",
				Code:     "share.layer_unknown",
				Message:  fmt.Sprintf("share.layers entry %q is not a known layer. Valid: %s.", l, joinShareKeys()),
			})
			continue
		}
		if l == "config" {
			// config is service-specific — refuse to share it.
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "share",
				Path:     "share.layers",
				Code:     "share.config_not_shareable",
				Message:  "share.layers cannot include 'config' — config is service-specific (the service's name, port, DB URL, etc. live there). Remove 'config' from share.layers.",
			})
			continue
		}
		has[l] = true
	}
	if s.Module != "" {
		for l := range needsTypesLayers {
			if has[l] && !has["types"] {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "share",
					Path:     "share.layers",
					Code:     "share.needs_types",
					Message:  fmt.Sprintf("share: %q imports the types package; with a separate share.module, 'types' must also be shared.", l),
				})
			}
		}
		for l := range needsDBLayers {
			if has[l] && !has["db"] {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "share",
					Path:     "share.layers",
					Code:     "share.needs_db",
					Message:  fmt.Sprintf("share: %q imports the sqlc db package; with a separate share.module, 'db' must also be shared.", l),
				})
			}
		}
	}
	return out
}

func joinShareKeys() string {
	keys := make([]string, 0, len(validShareLayers))
	for k := range validShareLayers {
		keys = append(keys, k)
	}
	// no determinism needed; this is for an error message
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ", "
		}
		out += k
	}
	return out
}

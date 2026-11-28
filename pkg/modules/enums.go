package modules

import (
	"fmt"
)

// Enum — one shared enum type declared at the top level (SECTION 5).
type Enum struct {
	Name    string   `yaml:"name"`
	Values  []string `yaml:"values"`
	Default string   `yaml:"default,omitempty"`
}

// StructField — one field inside a JSON / embedded struct.
// Kept as a generic map (not a typed Field) because struct fields accept
// the same YAML keys as model fields, including the legacy `gorm:` tag,
// and the coercion layer needs to see them as RawFields.
type StructField = map[string]any

// Struct — one shared struct type declared at the top level.
type Struct struct {
	Name   string         `yaml:"name"`
	Fields []StructField `yaml:"fields"`
}

// Validate — enum needs name + non-empty values; default must be in values.
func (e *Enum) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if e.Name == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "enums",
			Path:     "enums[]",
			Code:     "enum.name_required",
			Message:  "enum needs a `name`.",
		})
	}
	if len(e.Values) == 0 {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "enums",
			Path:     "enums[" + e.Name + "].values",
			Code:     "enum.values_required",
			Message:  fmt.Sprintf("enum %q needs a non-empty `values:` list.", e.Name),
		})
	}
	if e.Default != "" {
		found := false
		for _, v := range e.Values {
			if v == e.Default {
				found = true
				break
			}
		}
		if !found {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "enums",
				Path:     "enums[" + e.Name + "].default",
				Code:     "enum.default_not_in_values",
				Message:  fmt.Sprintf("enum %q default %q is not in values.", e.Name, e.Default),
			})
		}
	}
	return out
}

// Validate — struct needs name + non-empty fields.
func (s *Struct) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if s.Name == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "structs",
			Path:     "structs[]",
			Code:     "struct.name_required",
			Message:  "struct needs a `name`.",
		})
	}
	if len(s.Fields) == 0 {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "structs",
			Path:     "structs[" + s.Name + "].fields",
			Code:     "struct.fields_required",
			Message:  fmt.Sprintf("struct %q needs a non-empty `fields:` list.", s.Name),
		})
	}
	return out
}

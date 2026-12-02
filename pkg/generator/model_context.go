package generator

import (
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// model_context.go builds the base per-model context (fields, flags) that
// the SQL builder extends.

// modelContext is the base per-model template context.
type modelContext struct {
	Config          *config.Config
	Model           *modules.Model
	ModelLower      string
	Fields          []*coercion.Field
	PKField         *coercion.Field
	VisibleFields   []*coercion.Field
	HasFileUpload   bool
	HasTimeField    bool
	HasEnumOrStruct bool
}

// buildModelContext resolves the base flags every template needs.
func buildModelContext(cfg *config.Config, m *modules.Model) modelContext {
	mc := modelContext{
		Config:     cfg,
		Model:      m,
		ModelLower: strings.ToLower(m.Name),
		Fields:     m.ResolvedFields,
	}
	for _, f := range m.ResolvedFields {
		if f.Primary {
			mc.PKField = f
		}
		if !isSensitiveName(f.Name) && f.JSON != "-" {
			mc.VisibleFields = append(mc.VisibleFields, f)
		}
		if f.YAMLType == "time.Time" || f.YAMLType == "*time.Time" {
			mc.HasTimeField = true
		}
		switch f.Kind {
		case coercion.KindEnum, coercion.KindJSONStruct, coercion.KindJSONStructList, coercion.KindEmbeddedStruct:
			mc.HasEnumOrStruct = true
		}
	}
	for _, d := range m.DTOs {
		if !d.Enabled {
			continue
		}
		for _, kind := range d.FileFields {
			if kind == "file" {
				mc.HasFileUpload = true
			}
		}
	}
	return mc
}

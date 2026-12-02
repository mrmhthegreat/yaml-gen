package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// responses.go ports the endpoint_responses collection: every enabled
// controller endpoint / custom getter with an explicit response block
// contributes ONE response struct (deduped by struct name, same as the
// computed in resolveEndpointResponse (controllers.go); this file only
// collects + dedupes and resolves field metadata.

// buildEndpointResponses fills ctx.EndpointResponses + ctx.BespokeStructs.
func (g *Generator) buildEndpointResponses(ctx *SQLModelContext, eps []*CtrlEndpoint) {
	seen := map[string]bool{}
	if g.bespokeEmitted == nil {
		g.bespokeEmitted = map[string]bool{}
	}

	var addBespoke func(rels []ResponseRelation)
	addBespoke = func(rels []ResponseRelation) {
		for _, r := range rels {
			// g.bespokeEmitted is project-wide: a struct already declared
			// by another model's response file must not be declared again
			// ("UserPostsItem redeclared in this block").
			if r.Bespoke && !seen[r.ResponseStruct] && !g.bespokeEmitted[r.ResponseStruct] {
				seen[r.ResponseStruct] = true
				g.bespokeEmitted[r.ResponseStruct] = true
				ctx.BespokeStructs = append(ctx.BespokeStructs, BespokeStruct{
					Name:    r.ResponseStruct,
					RelName: r.Name,
					Fields:  r.TypedFields,
					Nested:  r.Nested,
				})
			}
			addBespoke(r.Nested)
		}
	}

	for _, ep := range eps {
		r := ep.Response
		if r == nil || !r.Enabled || !r.IsExplicit {
			continue
		}
		if seen[r.Struct] {
			continue
		}
		seen[r.Struct] = true
		er := EndpointResponse{
			Struct:            r.Struct,
			Converter:         r.Converter,
			ConverterListName: r.ConverterListName,
			RowType:           r.RowType,
			Fields:            r.Fields,
			Relations:         r.Relations,
		}
		for _, f := range er.Fields {
			if f.IsTimeField {
				er.HasTime = true
			}
			if f.NeedsUnmarshal {
				er.NeedsJSON = true
			}
		}
		if len(er.Relations) > 0 {
			// every relation touches encoding/json: passthrough relations
			// expose json.RawMessage fields, bespoke relations Unmarshal the
			// raw bytes into typed structs in the converter.
			er.NeedsJSON = true
		}
		addBespoke(er.Relations)
		ctx.EndpointResponses = append(ctx.EndpointResponses, er)
	}

	// project-wide flags
	for _, er := range ctx.EndpointResponses {
		if er.HasTime {
			ctx.HasAnyTimeField = true
		}
		if er.NeedsJSON {
			ctx.NeedsJSONImport = true
		}
		for _, f := range er.Fields {
			if usesTypesPkg(f.Type) {
				ctx.NeedsTypesImport = true
			}
		}
	}
	for _, s := range ctx.BespokeStructs {
		for _, f := range s.Fields {
			if usesTypesPkg(f.Type) {
				ctx.NeedsTypesImport = true
			}
		}
	}
}

// usesTypesPkg reports whether a generated field type references the shared
// types package ("types.Visibility", "*types.PostConfig", ...). Those types
// are qualified with the `types.` prefix by resolveDTOType, so the file must
// import the types module.
func usesTypesPkg(t string) bool {
	t = strings.TrimPrefix(t, "*")
	t = strings.TrimPrefix(t, "[]")
	return strings.HasPrefix(t, "types.")
}

// responseFields maps YAML field names → ResponseField entries. Exact port
// of resolve_response_fields: time fields become string/*string, int→int64
// (sqlc BIGINT), timestamps only when includeTS (get/create/update) or
// explicitly requested, DeletedAt only with soft delete.
func (g *Generator) responseFields(ctx *SQLModelContext, names []string, includeTS bool) []ResponseField {
	m := ctx.Model
	out := []ResponseField{}
	requestedTS := map[string]bool{}

	for _, fn := range names {
		goName := toGoFieldName(fn)
		var f *coercion.Field
		for _, rf := range m.ResolvedFields {
			if strings.EqualFold(rf.Name, fn) || strings.EqualFold(rf.Name, goName) ||
				strings.EqualFold(snakeCase(rf.Name), fn) {
				f = rf
				break
			}
		}
		if f == nil {
			switch goName {
			case "CreatedAt", "UpdatedAt", "DeletedAt":
				if m.Timestamps {
					requestedTS[goName] = true
				}
			}
			continue
		}
		if isSensitiveName(f.Name) || f.JSON == "-" {
			continue
		}
		jn := f.JSON
		if jn == "" {
			jn = snakeCase(f.Name)
		}
		isTime := f.YAMLType == "time.Time" || f.YAMLType == "*time.Time"
		t := f.DTOType
		if t == "" {
			t = f.Type
		}
		if isTime {
			if strings.HasPrefix(f.YAMLType, "*") {
				t = "*string"
			} else {
				t = "string"
			}
		}
		// sqlc never generates int — BIGINT columns are int64
		switch t {
		case "int":
			t = "int64"
		case "*int":
			t = "*int64"
		}
		out = append(out, ResponseField{
			Name: f.Name, Type: t, JSONName: jn, FromField: f.Name,
			OmitEmpty: strings.HasPrefix(f.Type, "*"), IsTimeField: isTime,
			OriginalType: f.YAMLType, Kind: string(f.Kind),
			NeedsUnmarshal: f.Kind == coercion.KindJSONRaw,
			Ptr:            strings.HasPrefix(t, "*"),
		})
	}

	if (includeTS || len(requestedTS) > 0) && m.Timestamps {
		if includeTS || requestedTS["CreatedAt"] {
			if !hasResponseField(out, "CreatedAt") {
				out = append(out, ResponseField{
					Name: "CreatedAt", Type: "string", JSONName: "created_at", FromField: "CreatedAt",
					IsTimeField: true, OriginalType: "time.Time",
				})
			}
		}
		if includeTS || requestedTS["UpdatedAt"] {
			if !hasResponseField(out, "UpdatedAt") {
				out = append(out, ResponseField{
					Name: "UpdatedAt", Type: "string", JSONName: "updated_at", FromField: "UpdatedAt",
					IsTimeField: true, OriginalType: "time.Time",
				})
			}
		}
		if softDeleteEnabled(m) && (includeTS || requestedTS["DeletedAt"]) {
			if !hasResponseField(out, "DeletedAt") {
				out = append(out, ResponseField{
					Name: "DeletedAt", Type: "*string", JSONName: "deleted_at", FromField: "DeletedAt",
					OmitEmpty: true, IsTimeField: true, OriginalType: "*time.Time",
				})
			}
		}
	}
	return out
}

func hasResponseField(fs []ResponseField, name string) bool {
	for _, f := range fs {
		if f.Name == name {
			return true
		}
	}
	return false
}

// resolveRelations maps include_relations YAML → ResponseRelation list
// (bespoke when select_fields given). Port of resolve_response_relations.
func (g *Generator) resolveRelations(m *modules.Model, include []modules.IncludeRelation) []ResponseRelation {
	out := []ResponseRelation{}
	for _, inc := range include {
		rel := findRelation(m, inc.Name)
		if rel == nil {
			continue
		}
		rm := g.findModel(rel.Model)
		isList := rel.Type == "has_many" || rel.Type == "many_to_many"
		rr := ResponseRelation{
			Name:     inc.Name,
			RelType:  map[bool]string{true: "list", false: "single"}[isList],
			JSONName: snakeCase(inc.Name),
		}
		if len(inc.SelectFields) > 0 && rm != nil {
			rr.Bespoke = true
			rr.ResponseStruct = m.Name + inc.Name + "Item"
			rr.TypedFields = g.typedFields(rm, inc.SelectFields)
		} else if rm != nil {
			rr.ResponseStruct = rm.Name + "ListItem"
		}
		rr.SortBy = inc.SortBy
		rr.Limit = inc.Limit
		rr.Nested = g.resolveRelations(rm, inc.NestedRelations)
		if rr.Bespoke {
			rr.ResponseStruct = g.uniqueBespokeName(rr)
		}
		out = append(out, rr)
	}
	return out
}

// typedFields ports build_typed_fields_from_model.
func (g *Generator) typedFields(rm *modules.Model, selectFields []string) []ResponseField {
	out := []ResponseField{}
	for _, sf := range selectFields {
		goName := toGoFieldName(sf)
		var f *coercion.Field
		for _, rf := range rm.ResolvedFields {
			if strings.EqualFold(rf.Name, goName) || strings.EqualFold(rf.Name, strings.ReplaceAll(sf, "_", "")) {
				f = rf
				break
			}
		}
		if f != nil {
			if isSensitiveName(f.Name) || f.JSON == "-" {
				continue
			}
			t := f.DTOType
			if t == "" {
				t = f.Type
			}
			isTime := f.YAMLType == "time.Time" || f.YAMLType == "*time.Time"
			if isTime {
				if strings.HasPrefix(f.YAMLType, "*") {
					t = "*string"
				} else {
					t = "string"
				}
			}
			switch t {
			case "int":
				t = "int64"
			case "*int":
				t = "*int64"
			}
			out = append(out, ResponseField{
				Name: f.Name, Type: t, JSONName: f.JSON, FromField: f.Name,
				OmitEmpty: strings.HasPrefix(f.Type, "*"), IsTimeField: isTime,
				OriginalType: f.YAMLType, Kind: string(f.Kind),
			})
			continue
		}
		low := strings.ToLower(sf)
		switch low {
		case "created_at", "updated_at":
			out = append(out, ResponseField{Name: goName, Type: "string", JSONName: low, FromField: goName, IsTimeField: true, OriginalType: "time.Time"})
		case "deleted_at":
			out = append(out, ResponseField{Name: goName, Type: "*string", JSONName: low, FromField: goName, OmitEmpty: true, IsTimeField: true, OriginalType: "*time.Time"})
		case "id":
			out = append(out, ResponseField{Name: "ID", Type: "int64", JSONName: "id", FromField: "ID"})
		default:
			out = append(out, ResponseField{Name: goName, Type: "string", JSONName: low, FromField: goName})
		}
	}
	return out
}

// uniqueBespokeName returns the final Go name of a bespoke relation struct.
//
// The default name is <Model><Relation>Item, but the SAME model/relation can
// be projected with different select_fields or nested relations in
// different places (User.Posts with a nested Author vs. Post.Author with a
// nested Posts, ...). Those are different Go types, so:
//   - a struct with nested relations gets them in its name
//     (UserPostsWithAuthorItem);
//   - an identical shape always maps to the identical name (so it is
//     declared once and reused);
//   - any remaining clash gets a numeric suffix.
func (g *Generator) uniqueBespokeName(rr ResponseRelation) string {
	if g.bespokeNameBySig == nil {
		g.bespokeNameBySig = map[string]string{}
		g.bespokeSigByName = map[string]string{}
	}
	base := rr.ResponseStruct
	if len(rr.Nested) > 0 {
		parts := make([]string, 0, len(rr.Nested))
		for _, n := range rr.Nested {
			parts = append(parts, n.Name)
		}
		base = strings.TrimSuffix(base, "Item") + "With" + strings.Join(parts, "And") + "Item"
	}
	var sb strings.Builder
	sb.WriteString(base)
	for _, f := range rr.TypedFields {
		sb.WriteString("|" + f.Name + ":" + f.Type + ":" + f.JSONName)
	}
	for _, n := range rr.Nested {
		sb.WriteString("|>" + n.Name + ":" + n.RelType + ":" + n.ResponseStruct)
	}
	sig := sb.String()
	if name, ok := g.bespokeNameBySig[sig]; ok {
		return name
	}
	name := base
	for i := 2; g.bespokeSigByName[name] != ""; i++ {
		name = fmt.Sprintf("%s%d", strings.TrimSuffix(base, "Item"), i) + "Item"
	}
	g.bespokeNameBySig[sig] = name
	g.bespokeSigByName[name] = sig
	return name
}

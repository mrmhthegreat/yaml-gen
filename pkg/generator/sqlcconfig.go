package generator

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
)

// SQLCGoType is one go_type spec in an override rule.
type SQLCGoType struct {
	Import  string // e.g. github.com/x/y/internal/types
	Package string // e.g. types
	Type    string // e.g. PostStatus | RawMessage | Time
	Pointer bool
}

// SQLCOverrideRule is one overrides[] entry.
type SQLCOverrideRule struct {
	DBType      string // db_type: key ("" when Column is set)
	Column      string // column: table.col ("" when DBType is set)
	Nullable    bool   // rule applies to nullable columns of that type
	GoType      SQLCGoType
	GoStructTag string // go_struct_tag (json:"...") — column rules only
}

// SQLCRename is one rename{} entry.
type SQLCRename struct {
	Column string
	Go     string
}

// SQLCConfigContext is what db/sqlc.yaml.tmpl receives.
type SQLCConfigContext struct {
	SchemaDir  string
	QueriesDir string
	OutDir     string
	Renames    []SQLCRename
	Rules      []SQLCOverrideRule
}

// buildSQLCConfig assembles the rename map + override rules across every
func (g *Generator) buildSQLCConfig() *SQLCConfigContext {
	ctx := &SQLCConfigContext{
		SchemaDir:  g.resolvePaths().DBDir + "/schema/",
		QueriesDir: g.resolvePaths().DBDir + "/queries",
		OutDir:     g.resolvePaths().DBDir,
	}

	// buildSQL() leaves TypesImportPath empty (per_model.go fills it in
	// afterwards), and sqlc rejects `go_type: package: types` without an
	// import path ("package name requires an import path").
	typesImport := g.resolvePaths().Types
	if typesImport == "" {
		typesImport = g.typesImportPath()
	}

	seenEnumType := map[string]bool{}
	colOver := map[string]*SQLCOverrideRule{} // table.col → column rule

	addTypeRule := func(dbType string, nullable bool, gt SQLCGoType) {
		ctx.Rules = append(ctx.Rules, SQLCOverrideRule{
			DBType: dbType, Nullable: nullable, GoType: gt,
		})
	}

	for i := range g.Config.Models {
		m := &g.Config.Models[i]
		mc := buildModelContext(g.Config, m)
		sctx := g.buildSQL(&mc)

		for _, c := range sctx.SQLColumns {
			// rename: sqlc's own param name → model field name
			if c.Param != c.GoName {
				ctx.Renames = append(ctx.Renames, SQLCRename{Column: c.Column, Go: c.GoName})
			}
			key := sctx.TableName + "." + c.Column
			switch {
			case c.Enum && isTextualSQLType(c.SQLType):
				// The enum is stored in a plain TEXT/VARCHAR column. A
				// db_type override would retype EVERY text column in
				// the project, so bind it to this one column only.
				rule := colOver[key]
				if rule == nil {
					rule = &SQLCOverrideRule{Column: key}
					colOver[key] = rule
				}
				rule.GoType = SQLCGoType{
					Import: typesImport, Package: "types", Type: c.EnumGo,
					Pointer: c.Nullable,
				}
			case c.Enum:
				// a real Postgres ENUM type → db_type override is correct
				if !seenEnumType[c.SQLType] {
					seenEnumType[c.SQLType] = true
					gt := SQLCGoType{Import: typesImport, Package: "types", Type: c.EnumGo}
					addTypeRule(c.SQLType, false, gt)
					addTypeRule(c.SQLType, true, SQLCGoType{Import: gt.Import, Package: gt.Package, Type: gt.Type, Pointer: true})
				}
			case c.Kind == coercion.KindJSONStruct || c.Kind == coercion.KindJSONStructList || c.Kind == coercion.KindEmbeddedStruct:
				rule := colOver[key]
				if rule == nil {
					rule = &SQLCOverrideRule{Column: key}
					colOver[key] = rule
				}
				rule.GoType = SQLCGoType{
					Import: typesImport, Package: "types", Type: c.GoBase,
					Pointer: c.Nullable && c.Kind != coercion.KindJSONStructList,
				}
			}
			// json tag overrides
			if c.Hidden {
				rule := colOver[key]
				if rule == nil {
					rule = &SQLCOverrideRule{Column: key}
					colOver[key] = rule
				}
				rule.GoStructTag = `json:"-"`
			} else if c.JSON != "" && c.JSON != c.Column {
				rule := colOver[key]
				if rule == nil {
					rule = &SQLCOverrideRule{Column: key}
					colOver[key] = rule
				}
				rule.GoStructTag = fmt.Sprintf("json:%q", c.JSON)
			}
		}
	}

	// overrides += column-level rules last)
	keys := make([]string, 0, len(colOver))
	for k := range colOver {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ctx.Rules = append(ctx.Rules, *colOver[k])
	}

	// Feature tables (email / chat / notifications) are not models, so the
	// loop above never sees their columns. sqlc's default naming only
	// upper-cases "id" (is_html → IsHtml, action_url → ActionUrl) while the
	// generated dto / response / service code uses the declared field names
	// (IsHTML, ActionURL) — "unknown field IsHTML in struct literal".
	haveRename := map[string]bool{}
	for _, r := range ctx.Renames {
		haveRename[r.Column] = true
	}
	addFeatureRenames := func(t *EmailTable) {
		if t == nil {
			return
		}
		for _, c := range t.SQLColumns {
			if c.Column == "" || c.Name == "" || haveRename[c.Column] {
				continue
			}
			if sqlcDefaultFieldName(c.Column) != c.Name {
				haveRename[c.Column] = true
				ctx.Renames = append(ctx.Renames, SQLCRename{Column: c.Column, Go: c.Name})
			}
		}
	}
	if cc := g.buildChatContext(); cc != nil {
		addFeatureRenames(cc.ConversationTable)
		addFeatureRenames(cc.MessageTable)
	}
	if nc := g.buildNotificationContext(); nc != nil {
		addFeatureRenames(nc.NotificationTable)
	}
	if ic := g.buildIMAPContext(); ic != nil {
		addFeatureRenames(ic.Table)
	}

	// uuid → string. With sql_package pgx/v5 sqlc would otherwise emit
	// pgtype.UUID, but every generated handler / DTO / JWT helper treats
	// ids as plain strings.
	strT := SQLCGoType{Type: "string"}
	addTypeRule("uuid", false, strT)
	addTypeRule("uuid", true, SQLCGoType{Type: "string", Pointer: true})

	// global type rules: json/jsonb → RawMessage, timestamptz → time.Time
	rawMsg := SQLCGoType{Import: "encoding/json", Type: "RawMessage"}
	addTypeRule("json", false, rawMsg)
	addTypeRule("json", true, rawMsg)
	addTypeRule("jsonb", false, rawMsg)
	addTypeRule("jsonb", true, rawMsg)
	addTypeRule("timestamptz", false, SQLCGoType{Import: "time", Type: "Time"})
	addTypeRule("timestamptz", true, SQLCGoType{Import: "time", Type: "Time", Pointer: true})

	return ctx
}

// enumSQLStatements — CREATE TYPE for every registered enum (project-wide,
// sorted, deduped) — prepended to the combined schema.
func (g *Generator) enumSQLStatements() []string {
	names := make([]string, 0, len(g.Config.Registry.Enums))
	for name := range g.Config.Registry.Enums {
		names = append(names, name)
	}
	sort.Strings(names)
	out := []string{}
	for _, name := range names {
		e := g.Config.Registry.Enums[name]
		if e == nil {
			continue
		}
		vals := make([]string, 0, len(e.Values))
		for _, v := range e.Values {
			vals = append(vals, "'"+strings.ReplaceAll(v, "'", "''")+"'")
		}
		out = append(out, fmt.Sprintf("CREATE TYPE %s AS ENUM (%s);", coercion.QuoteIdent(name), strings.Join(vals, ", ")))
	}
	return out
}

// isTextualSQLType reports whether t is a free-text column type (as
// opposed to a real Postgres ENUM / domain type).
func isTextualSQLType(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexByte(t, '('); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	switch t {
	case "text", "varchar", "character varying", "char", "character", "bpchar", "citext", "":
		return true
	}
	return false
}

// sqlcDefaultFieldName mirrors sqlc's snake_case → Go field naming: each
// "_"-separated word is title-cased and only "id" is treated as an
// initialism (ID).
func sqlcDefaultFieldName(col string) string {
	var b strings.Builder
	for _, part := range strings.Split(col, "_") {
		if part == "" {
			continue
		}
		if strings.EqualFold(part, "id") {
			b.WriteString("ID")
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

// Package coercion normalizes raw YAML model fields so downstream generators
// see ONE canonical shape per field — never five variations of the same idea.
// So this package is the official migration shim. Users can keep writing
// either shape; the coerced struct is always the same.
package coercion

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
)

type Kind string

const (
	KindScalar         Kind = "scalar"
	KindEnum           Kind = "enum"
	KindArray          Kind = "array"
	KindJSONRaw        Kind = "json_raw"
	KindJSONStruct     Kind = "json_struct"
	KindJSONStructList Kind = "json_struct_list"
	KindEmbeddedStruct Kind = "embedded_struct"
	KindStructNested   Kind = "struct_nested"
)

// Field is the coerced, post-load representation of one model field. After
// CoerceFields runs, every Field has Kind set and the user-friendly attrs
// (primary / index / unique / not_null / default / sql_type / column /
// auto_increment) live directly on the dict — no `gorm:` string anywhere.
type Field struct {
	// --- identity ---
	Name     string `yaml:"name"`
	JSON     string `yaml:"json"`
	Validate string `yaml:"validate"`

	// --- type ---
	YAMLType   string   `yaml:"type"` // raw type as written (e.g. "*GeoPoint", "[]string", "jsonb")
	Type       string   `yaml:"-"`    // resolved (enum/struct name, pq.StringArray, json.RawMessage, ...)
	Kind       Kind     `yaml:"-"`
	APIType    string   `yaml:"-"` // DTO/response Go type (qualified for domain types, plain for slices)
	EnumName   string   `yaml:"enum_name,omitempty"`
	EnumValues []string `yaml:"enum_values,omitempty"`
	StructName string   `yaml:"struct_name,omitempty"`

	// --- column constraints (NEW: direct attrs, no gorm: string) ---
	Primary       bool        `yaml:"primary,omitempty"`
	AutoIncrement bool        `yaml:"auto_increment,omitempty"`
	NotNull       bool        `yaml:"not_null,omitempty"`
	Unique        bool        `yaml:"unique,omitempty"`
	Index         bool        `yaml:"index,omitempty"`
	Default       interface{} `yaml:"default,omitempty"`
	Column        string      `yaml:"column,omitempty"`
	SQLType       string      `yaml:"sql_type,omitempty"`
	PGType        string      `yaml:"-"` // inferred Postgres type (BIGINT, TEXT, JSONB, ...)

	// --- struct storage ---
	Storage string `yaml:"storage,omitempty"`
	Prefix  string `yaml:"prefix,omitempty"`
	Merge   bool   `yaml:"merge,omitempty"`

	// --- misc ---
	Omitempty bool   `yaml:"-"`
	DTOType   string `yaml:"-"`
}

// EnumSpec is an inline enum declared on a field (type: enum + enum: {...}).
type EnumSpec struct {
	Name    string   `yaml:"name"`
	Values  []string `yaml:"values"`
	Default string   `yaml:"default,omitempty"`
}

// StructSpec is an inline struct declared on a field (type: struct + struct: {...}).
type StructSpec struct {
	Name   string           `yaml:"name"`
	Fields []map[string]any `yaml:"fields"`
}

// RawField is the user-facing YAML shape of a field. We unmarshal into this
// first so we can see `gorm:`, `enum:`, `struct:` and other free-form keys
// that wouldn't fit a single typed struct.
type RawField struct {
	Field
	GORM   string      `yaml:"gorm,omitempty"`
	Enum   *EnumSpec   `yaml:"enum,omitempty"`
	Struct *StructSpec `yaml:"struct,omitempty"`
}

// ReservedSQLKeywords are PostgreSQL reserved words that need double-quoting
// when used as column names.
var ReservedSQLKeywords = map[string]bool{
	"user": true, "order": true, "group": true, "table": true, "select": true,
	"limit": true, "offset": true, "desc": true, "asc": true, "check": true,
	"default": true, "end": true, "from": true, "grant": true, "index": true,
	"key": true, "like": true, "primary": true, "references": true, "all": true,
	"column": true, "constraint": true, "type": true, "role": true, "name": true,
	"to": true,
}

// QuoteIdent wraps an SQL identifier in double quotes if it's a reserved word.
func QuoteIdent(n string) string {
	if ReservedSQLKeywords[n] {
		return `"` + n + `"`
	}
	return n
}

// PGTypes maps Go scalar base types to their Postgres column types.
var PGTypes = map[string]string{
	"uint":      "BIGINT",
	"int":       "BIGINT",
	"int64":     "BIGINT",
	"int32":     "INTEGER",
	"string":    "TEXT",
	"bool":      "BOOLEAN",
	"float64":   "DOUBLE PRECISION",
	"float32":   "REAL",
	"time.Time": "TIMESTAMPTZ",
}

// PQArrays maps Go slice types to (pq.Type, sql column type, plain Go slice).
var PQArrays = map[string]struct{ Go, PG, API string }{
	"[]string":  {"pq.StringArray", "text[]", "[]string"},
	"[]int64":   {"pq.Int64Array", "bigint[]", "[]int64"},
	"[]int32":   {"pq.Int32Array", "integer[]", "[]int32"},
	"[]bool":    {"pq.BoolArray", "boolean[]", "[]bool"},
	"[]float64": {"pq.Float64Array", "double precision[]", "[]float64"},
}

// SliceHints canonicalises weird slice spellings. `[]int` becomes `[]int64`
// because sqlc emits BIGINT as int64 — there's no `[]int` row.
var SliceHints = map[string]string{
	"[]int":     "[]int64",
	"[]float32": "[]float64",
}

// MapTypes are the JSON-map-ish type names that resolve to json.RawMessage.
var MapTypes = map[string]bool{
	"jsonmap":                true,
	"map[string]any":         true,
	"map[string]interface{}": true,
}

// Ident regex for valid Go identifiers (enum/struct names).
var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Registry tracks every enum and struct declared across the config so a
// field that says `type: Visibility` can resolve to a globally-registered
// enum from SECTION 5. One Registry per Config load — never shared across
// loads.
type Registry struct {
	Enums   map[string]*EnumSpec
	Structs map[string]*StructSpec

	// Usage tracks how each struct is consumed (jsonb vs embedded) so we
	// can flag a struct that's used BOTH ways (forbidden — see the YAML
	// STRUCT rules comment: "A struct used as `embedded` must NOT also be
	// used as jsonb anywhere.").
	Usage map[string]map[string]bool
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		Enums:   map[string]*EnumSpec{},
		Structs: map[string]*StructSpec{},
		Usage:   map[string]map[string]bool{},
	}
}

// RegisterEnum adds a top-level (SECTION 5) enum to the registry. Returns
// the registered pointer (or nil + error on bad input).
func (r *Registry) RegisterEnum(spec *EnumSpec, owner, where string, errs *errors.ErrorList) *EnumSpec {
	if spec == nil {
		return nil
	}
	name := spec.Name
	if name == "" || !identRe.MatchString(name) {
		errs.AddError("enums", where, "enum.bad_name",
			"enum needs a valid Go identifier `name` (got %q).", name)
		return nil
	}
	if len(spec.Values) == 0 {
		errs.AddError("enums", where, "enum.no_values",
			"enum %q needs a non-empty `values:` list.", name)
		return nil
	}
	if spec.Default != "" && !contains(spec.Values, spec.Default) {
		errs.AddError("enums", where, "enum.bad_default",
			"enum %q default %q is not in values.", name, spec.Default)
	}
	if old, ok := r.Enums[name]; ok {
		// Re-declaration is only OK if values are identical.
		if !slicesEqual(old.Values, spec.Values) {
			errs.AddError("enums", where, "enum.duplicate",
				"enum %q already declared with different values.", name)
		}
		return old
	}
	cp := *spec
	r.Enums[name] = &cp
	return r.Enums[name]
}

// RegisterStruct adds a top-level (SECTION 5) struct to the registry.
func (r *Registry) RegisterStruct(spec *StructSpec, owner, where string, errs *errors.ErrorList) *StructSpec {
	if spec == nil {
		return nil
	}
	name := spec.Name
	if name == "" || !identRe.MatchString(name) {
		errs.AddError("structs", where, "struct.bad_name",
			"struct needs a valid Go identifier `name` (got %q).", name)
		return nil
	}
	if len(spec.Fields) == 0 {
		errs.AddError("structs", where, "struct.no_fields",
			"struct %q needs a non-empty `fields:` list.", name)
		return nil
	}
	if _, ok := r.Structs[name]; ok {
		errs.AddError("structs", where, "struct.duplicate",
			"struct %q declared twice.", name)
		return r.Structs[name]
	}
	cp := *spec
	r.Structs[name] = &cp
	r.Usage[name] = map[string]bool{}
	return r.Structs[name]
}

// MarkUsage records that struct `name` is consumed as `mode` (jsonb/embedded/list/...).
// A struct used as BOTH embedded and jsonb is forbidden.
func (r *Registry) MarkUsage(name, mode string, errs *errors.ErrorList, where string) {
	if r.Usage[name] == nil {
		r.Usage[name] = map[string]bool{}
	}
	r.Usage[name][mode] = true
	if mode == "embedded" {
		for m := range r.Usage[name] {
			if m != "embedded" {
				errs.AddError("structs", where, "struct.mixed_usage",
					"struct %q is used both as `embedded` columns and as JSON — pick one storage.",
					name)
				return
			}
		}
	} else {
		if r.Usage[name]["embedded"] {
			errs.AddError("structs", where, "struct.mixed_usage",
				"struct %q is used both as `embedded` columns and as JSON — pick one storage.",
				name)
		}
	}
}

// FieldInfo is the resolved metadata for one field type (kind + go type +
// pg type + struct/enum ref). Returned by Classify.
type FieldInfo struct {
	Kind       Kind
	GoType     string
	APIType    string
	PGType     string
	SQLType    string
	EnumName   string
	EnumValues []string
	StructName string
	Default    interface{}
}

// Classify inspects a raw field type string and returns the resolved FieldInfo
// or nil if the type is plain (no enum/struct/array/json coercion applies).
// `owner` is the model name (for synthesised inline enum/struct names);
// `label` is the dotted path for error messages; `mode` is "column" for a
// real model field or "json" for a field inside a JSON struct.
func (r *Registry) Classify(f *RawField, base string, ptr bool, owner, label, mode string, errs *errors.ErrorList) *FieldInfo {
	p := "*"
	if !ptr {
		p = ""
	}

	// ── enum ─────────────────────────────────────────────────────────────
	if base == "enum" || f.Enum != nil {
		if f.Enum == nil {
			errs.AddError("models", label, "field.enum_no_block",
				"type 'enum' needs an `enum:` block with `values:`.")
			return nil
		}
		n := f.Enum.Name
		if n == "" {
			n = owner + f.Name
			f.Enum.Name = n
		}
		e := r.RegisterEnum(f.Enum, owner, label, errs)
		if e == nil {
			return nil
		}
		return &FieldInfo{
			Kind:       KindEnum,
			GoType:     p + e.Name,
			APIType:    p + "string",
			EnumName:   e.Name,
			EnumValues: e.Values,
		}
	}
	if e, ok := r.Enums[base]; ok {
		return &FieldInfo{
			Kind:       KindEnum,
			GoType:     p + e.Name,
			APIType:    p + "string",
			EnumName:   e.Name,
			EnumValues: e.Values,
		}
	}

	// ── inline struct ─────────────────────────────────────────────────────
	if base == "struct" || f.Struct != nil {
		if f.Struct == nil {
			errs.AddError("models", label, "field.struct_no_block",
				"type 'struct' needs a `struct:` block with `fields:`.")
			return nil
		}
		n := f.Struct.Name
		if n == "" {
			n = owner + f.Name
			f.Struct.Name = n
		}
		if _, ok := r.Structs[n]; !ok {
			r.RegisterStruct(f.Struct, owner, label, errs)
		}
		return r.structInfo(f, n, ptr, false, label, mode, errs)
	}

	// ── reference by struct name ───────────────────────────────────────────
	if s, ok := r.Structs[base]; ok {
		return r.structInfo(f, s.Name, ptr, false, label, mode, errs)
	}
	if strings.HasPrefix(base, "[]") {
		inner := strings.TrimPrefix(base, "[]")
		inner = strings.TrimPrefix(inner, "*")
		if s, ok := r.Structs[inner]; ok {
			return r.structInfo(f, s.Name, ptr, true, label, mode, errs)
		}
	}

	// ── arrays ────────────────────────────────────────────────────────────
	if strings.HasPrefix(base, "[]") {
		if mode == "json" {
			return nil // plain slice inside a JSON struct — no PG coercion
		}
		if arr, ok := PQArrays[base]; ok {
			return &FieldInfo{
				Kind:    KindArray,
				GoType:  arr.Go,
				APIType: arr.API,
				PGType:  arr.PG,
			}
		}
		if hint, ok := SliceHints[base]; ok {
			arr := PQArrays[hint]
			return &FieldInfo{
				Kind:    KindArray,
				GoType:  arr.Go,
				APIType: arr.API,
				PGType:  arr.PG,
			}
		}
		errs.AddError("models", label, "field.unsupported_slice",
			"slice type %q is not supported as a column. Supported: %s, or a declared struct.",
			base, joinKeys(PQArrays))
		return nil
	}

	// ── raw json / jsonmap ────────────────────────────────────────────────
	if base == "jsonb" {
		sql := "jsonb"
		if s := f.Storage; s != "" {
			sql = s
		}
		return &FieldInfo{
			Kind:    KindJSONRaw,
			GoType:  "json.RawMessage",
			APIType: "json.RawMessage",
			SQLType: sql,
		}
	}
	if MapTypes[base] {
		if mode == "json" {
			return &FieldInfo{
				Kind:    KindJSONRaw,
				GoType:  "map[string]interface{}",
				APIType: "map[string]interface{}",
			}
		}
		sql := "jsonb"
		if s := f.Storage; s != "" {
			sql = s
		}
		return &FieldInfo{
			Kind:    KindJSONRaw,
			GoType:  "json.RawMessage",
			APIType: "json.RawMessage",
			SQLType: sql,
		}
	}
	return nil
}

// structInfo handles struct-typed fields (jsonb or embedded).
func (r *Registry) structInfo(f *RawField, name string, ptr, isList bool, label, mode string, errs *errors.ErrorList) *FieldInfo {
	if mode == "json" {
		// nested inside another JSON struct — no PG coercion, just typing
		r.MarkUsage(name, "nested", errs, label)
		ptrStr := ""
		if ptr {
			ptrStr = "*"
		}
		goType := ptrStr + name
		if isList {
			goType = "[]" + ptrStr + name
		}
		return &FieldInfo{
			Kind:       KindStructNested,
			GoType:     goType,
			APIType:    goType,
			StructName: name,
		}
	}
	storage := f.Storage
	if storage == "" {
		storage = "jsonb"
	}
	if storage == "embedded" {
		if isList {
			errs.AddError("models", label, "field.embedded_list",
				"a list of structs cannot be `embedded`; use jsonb.")
			return nil
		}
		r.MarkUsage(name, "embedded", errs, label)
		prefix := f.Prefix
		if prefix == "" {
			prefix = snakeCase(f.Name) + "_"
		}
		ptrStr := ""
		if ptr {
			ptrStr = "*"
		}
		return &FieldInfo{
			Kind:       KindEmbeddedStruct,
			GoType:     ptrStr + name,
			APIType:    ptrStr + name,
			StructName: name,
			SQLType:    "jsonb", // NOTE: stored as JSONB in the sqlc build
			Default:    nil,
		}
	}
	if storage != "jsonb" && storage != "json" {
		errs.AddError("models", label, "field.bad_storage",
			"storage %q invalid (jsonb | json | embedded).", storage)
		return nil
	}
	r.MarkUsage(name, condStr(isList, "list", "value"), errs, label)
	goName := name
	if isList {
		goName = name + "List"
	}
	sql := storage
	listKind := KindJSONStructList
	singleKind := KindJSONStruct
	var resolvedKind Kind
	if isList {
		resolvedKind = listKind
	} else {
		resolvedKind = singleKind
	}
	ptrStr := ""
	if ptr {
		ptrStr = "*"
	}
	return &FieldInfo{
		Kind:       resolvedKind,
		GoType:     ptrStr + goName,
		APIType:    ptrStr + goName,
		StructName: name,
		SQLType:    sql,
	}
}

// CoerceField normalises one raw YAML field into the canonical Field shape.
// It is called once per field per model during Load(). Mutates the field
// in place AND returns the resolved Field (the resolved one is what
// downstream code should read).
//
// `owner` is the model name; `mode` is "column" for a model field,
// "json" for a struct field nested inside a JSON struct, "embedded_inner"
// for a field inside an embedded struct (forbidden — flagged here).
func (r *Registry) CoerceField(f *RawField, owner, label, mode string, errs *errors.ErrorList) *Field {
	if f.Name == "" {
		errs.AddError("models", label, "field.no_name",
			"every field needs a `name`.")
		return nil
	}

	// 1. gorm: tag → direct attrs (with deprecation warning). The new code
	//    no longer parses `gorm:`; users should migrate. We DO parse it
	//    here as a coercion shim so old configs keep working — but every
	//    legacy gorm: prints a warning telling the user to migrate.
	if f.GORM != "" {
		errs.AddWarning("models", label, "field.legacy_gorm",
			"field still has a `gorm:` string (%q) — parsed for compatibility. "+
				"Migrate to direct attributes (primary, index, unique, not_null, default, column, sql_type, auto_increment).",
			f.GORM)
		r.applyGormTag(f, label, errs)
	}

	// 2. resolve type kind + canonical Go/PG types
	raw := strings.TrimSpace(f.YAMLType)
	if raw == "" {
		raw = "string"
		f.YAMLType = raw
	}
	ptr := strings.HasPrefix(raw, "*")
	base := strings.TrimPrefix(raw, "*")

	var info *FieldInfo
	if mode == "embedded_inner" {
		errs.AddError("models", label, "field.embedded_inner",
			"a struct inside an `embedded` struct is not supported. Store the outer struct as jsonb instead.")
		// Still try to classify the inner field so the error is the only thing wrong.
	}
	info = r.Classify(f, base, ptr, owner, label, mode, errs)

	// 3. write resolved type back onto the field
	out := &f.Field
	if info != nil {
		out.Type = info.GoType
		out.Kind = info.Kind
		out.APIType = info.APIType
		out.PGType = info.PGType
		if info.SQLType != "" && out.SQLType == "" {
			out.SQLType = info.SQLType
		}
		if info.EnumName != "" {
			out.EnumName = info.EnumName
			out.EnumValues = info.EnumValues
		}
		if info.StructName != "" {
			out.StructName = info.StructName
		}
		// enum default carries down to the column DEFAULT (only when the
		// user didn't set one directly).
		if info.Default != nil && out.Default == nil {
			out.Default = info.Default
		}
		// auto-add validate:"oneof=..." for inline enums if user didn't.
		if info.Kind == KindEnum && out.Validate == "" && len(info.EnumValues) > 0 {
			prefix := ""
			if strings.HasPrefix(out.Type, "*") {
				prefix = "omitempty,"
			}
			out.Validate = prefix + "oneof=" + strings.Join(info.EnumValues, " ")
		}
	} else {
		out.Type = raw
		out.Kind = KindScalar
		// Scalar types: derive PGType from PG_TYPES map (BIGINT for int, TEXT for string, etc.)
		if base != "" {
			if pg, ok := PGTypes[base]; ok {
				out.PGType = pg
			}
		}
	}

	// 4. default json tag = snake_case(name)
	if out.JSON == "" {
		out.JSON = snakeCase(out.Name)
	}

	// 5. omitempty for pointer types
	if strings.HasPrefix(out.Type, "*") {
		out.Omitempty = true
	}

	// 6. dto_type resolution (qualified types.* for domain types, plain for slices)
	out.DTOType = resolveDTOType(out)

	return out
}

// resolveDTOType returns the Go type to use in dto/ and response/ packages.
// Domain-defined types are qualified with `types.`; pq arrays become plain
// slices; json_raw fields use json.RawMessage to match what sqlc generates.
func resolveDTOType(f *Field) string {
	t := f.Type
	k := f.Kind
	switch k {
	case KindEnum, KindJSONStruct, KindJSONStructList, KindEmbeddedStruct:
		prefix := ""
		if strings.HasPrefix(t, "*") {
			prefix = "*"
			t = strings.TrimPrefix(t, "*")
		}
		return prefix + "types." + t
	case KindArray:
		return f.APIType
	case KindJSONRaw:
		return "json.RawMessage"
	}
	return t
}

// applyGormTag parses a legacy `gorm:"..."` tag string and writes the
// recognised tokens onto the field's direct attributes. Unknown tokens are
// reported as warnings (not errors — the goal is graceful migration).
//
// Recognised tokens (mirrors the YAML FIELD KEYS table in m.yaml):
//
//	primaryKey         -> primary: true
//	autoIncrement       -> auto_increment: true
//	not null            -> not_null: true
//	unique              -> unique: true
//	index               -> index: true
//	default:<value>     -> default: <value>
//	column:<name>       -> column: <name>
//	type:<pg type>      -> sql_type: <pg type>
//	embedded            -> storage: embedded
//	embeddedPrefix:<p>  -> prefix: <p>
//
// Anything else (size:, comment:, polymorphism:, ...) is silently ignored —
// the new sqlc-based generator doesn't model those concepts.
func (r *Registry) applyGormTag(f *RawField, label string, errs *errors.ErrorList) {
	g := strings.TrimSpace(f.GORM)
	g = strings.TrimSuffix(g, ";")
	if g == "" {
		return
	}
	for _, tok := range strings.Split(g, ";") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		key, val := tok, ""
		if i := strings.Index(tok, ":"); i >= 0 {
			key, val = tok[:i], tok[i+1:]
		}
		switch strings.ToLower(key) {
		case "primarykey":
			f.Primary = true
		case "autoincrement":
			f.AutoIncrement = true
		case "not null":
			f.NotNull = true
		case "unique":
			f.Unique = true
		case "index":
			f.Index = true
		case "default":
			if val != "" {
				f.Default = parseDefaultLiteral(val, errs, label)
			}
		case "column":
			if val != "" {
				f.Column = val
			}
		case "type":
			if val != "" {
				f.SQLType = val
			}
		case "embedded":
			f.Storage = "embedded"
		case "embeddedprefix":
			f.Prefix = val
		default:
			errs.AddWarning("models", label, "field.gorm_unknown_token",
				"gorm: token %q is not modelled by the new generator — ignored.", tok)
		}
	}
}

// parseDefaultLiteral coerces a YAML `default:` value (which yaml.v3 has
// already deserialised into a Go bool / int / float / string / nil) into a
// Booleans become true/false, numbers pass through, strings are quoted
// (with embedded single quotes escaped), SQL function calls (`now()`,
// `gen_random_uuid()`) pass through verbatim, and the reserved barewords
// true/false/null pass through lowercased.
func parseDefaultLiteral(raw string, errs *errors.ErrorList, label string) interface{} {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	// SQL expression / function call
	if strings.Contains(s, "(") && strings.Contains(s, ")") {
		return s
	}
	// Already-quoted literal
	if strings.HasPrefix(s, "'") && strings.HasSuffix(s, "'") {
		return s
	}
	// Reserved barewords
	switch strings.ToLower(s) {
	case "true", "false", "null":
		return strings.ToLower(s)
	}
	// Numeric literal?
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return s
	}
	// Bare string -> single-quote it (escape any embedded quotes)
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// snakeCase converts PascalCase / camelCase to snake_case.
func snakeCase(s string) string {
	if s == "" {
		return ""
	}
	// plural acronyms ("MentionIDs", "URLs") must stay one word:
	// MentionIDs → MentionIds → mention_ids (not mention_i_ds).
	s = pluralAcronymRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := pluralAcronymRe.FindStringSubmatch(m)
		return sub[1][:1] + strings.ToLower(sub[1][1:]) + "s" + sub[2]
	})
	re1 := regexp.MustCompile(`(.)([A-Z][a-z]+)`)
	re2 := regexp.MustCompile(`([a-z0-9])([A-Z])`)
	s = re1.ReplaceAllString(s, "${1}_${2}")
	s = re2.ReplaceAllString(s, "${1}_${2}")
	s = strings.ReplaceAll(s, "-", "_")
	return strings.ToLower(s)
}

// helpers
func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func joinKeys(m map[string]struct{ Go, PG, API string }) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return strings.Join(keys, ", ")
}

func cond(b bool, t, f string) string {
	if b {
		return t
	}
	return f
}

// condStr is identical to cond — kept under a separate name only because the
// call sites that pass strings (vs. Kind values) read slightly clearer with
// the explicit "_str" suffix. Inlined for simplicity.
func condStr(b bool, t, f string) string {
	if b {
		return t
	}
	return f
}

// ToSnakeCase is the exported alias for tests and other packages.
func ToSnakeCase(s string) string { return snakeCase(s) }

// PascalCase converts snake_case / kebab-case to PascalCase (used to derive
// the Go struct name for an inline enum/struct when the user doesn't give one).
func PascalCase(s string) string {
	var out []byte
	cap := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_' || c == '-' || c == ' ':
			cap = true
			continue
		case cap:
			if c >= 'a' && c <= 'z' {
				c -= 32
			}
			out = append(out, c)
			cap = false
		default:
			out = append(out, c)
		}
	}
	r := string(out)
	if r == "" {
		return r
	}
	if r[0] >= '0' && r[0] <= '9' {
		return "V" + r
	}
	return r
}

// UnmarshalYAML for RawField — we need to peek at `gorm:`, `enum:` and
// `struct:` which wouldn't fit the typed Field struct, so we round-trip
// through a yaml.Node map.
func (r *RawField) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("field: expected mapping, got %v", value.Kind)
	}
	for i := 0; i < len(value.Content); i += 2 {
		key := value.Content[i].Value
		val := value.Content[i+1]
		switch key {
		case "gorm":
			if err := val.Decode(&r.GORM); err != nil {
				return err
			}
		case "enum":
			var e EnumSpec
			if err := val.Decode(&e); err != nil {
				return err
			}
			r.Enum = &e
		case "struct":
			var s StructSpec
			if err := val.Decode(&s); err != nil {
				return err
			}
			r.Struct = &s
		default:
			// Decode the known typed Field keys; ignore unknowns (the
			// generator tolerates extra keys for forward-compat).
			if err := decodeFieldKey(&r.Field, key, val); err != nil {
				return err
			}
		}
	}
	return nil
}

// decodeFieldKey dispatches one YAML key into the matching Field attribute.
// Defined here (not via yaml tags on Field) so we can also surface unknown
// keys as a warning during coercion if we want to.
func decodeFieldKey(f *Field, key string, val *yaml.Node) error {
	switch key {
	case "name":
		return val.Decode(&f.Name)
	case "type":
		return val.Decode(&f.YAMLType)
	case "json":
		return val.Decode(&f.JSON)
	case "validate":
		return val.Decode(&f.Validate)
	case "primary":
		return val.Decode(&f.Primary)
	case "auto_increment":
		return val.Decode(&f.AutoIncrement)
	case "not_null":
		return val.Decode(&f.NotNull)
	case "unique":
		return val.Decode(&f.Unique)
	case "index":
		return val.Decode(&f.Index)
	case "default":
		var raw interface{}
		if err := val.Decode(&raw); err != nil {
			return err
		}
		f.Default = raw
	case "column":
		return val.Decode(&f.Column)
	case "sql_type":
		return val.Decode(&f.SQLType)
	case "storage":
		return val.Decode(&f.Storage)
	case "prefix":
		return val.Decode(&f.Prefix)
	case "merge":
		return val.Decode(&f.Merge)
	}
	return nil // unknown key — tolerated for forward-compat
}

// pluralAcronymRe matches an all-caps acronym followed by plural "s".
var pluralAcronymRe = regexp.MustCompile(`([A-Z]{2,})s($|[^a-z])`)

package modules

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
)

// Model — SECTION 6. One GORM/sqlc-backed entity.
//
// Fields is []coercion.RawField (NOT a typed struct) because every field
// in the YAML can carry a legacy `gorm:` string and an inline `enum:` /
// `struct:` block — none of those would fit a single typed struct without
// the round-trip through yaml.Node the RawField.UnmarshalYAML does.
type Model struct {
	Name               string                `yaml:"name"`
	TableName          string                `yaml:"table_name,omitempty"`
	SoftDelete         interface{}           `yaml:"soft_delete,omitempty"` // bool OR {enabled, include_hard_delete, include_restore}
	Timestamps         bool                  `yaml:"timestamps,omitempty"`
	Pagination         bool                  `yaml:"pagination,omitempty"`
	FileUploadDefaults FileUploadDefaults    `yaml:"file_upload_defaults,omitempty"`
	Filters            []string              `yaml:"filters,omitempty"`
	SortBy             []string              `yaml:"sort_by,omitempty"`
	SearchFields       []string              `yaml:"search_fields,omitempty"`
	DefaultSortField   string                `yaml:"default_sort_field,omitempty"`
	DefaultSortOrder   string                `yaml:"default_sort_order,omitempty"`
	Structs            []coercion.StructSpec `yaml:"structs,omitempty"`
	Fields             []coercion.RawField   `yaml:"fields"`
	Relations          []Relation            `yaml:"relations,omitempty"`
	DTOs               []DTO                 `yaml:"dtos,omitempty"`
	CustomGetters      []CustomGetter        `yaml:"custom_getters,omitempty"`
	Controller         *ModelController      `yaml:"controller,omitempty"`
	WebDashboard       *WebDashboard         `yaml:"web_dashboard,omitempty"`
	BatchOperations    []BatchOperation      `yaml:"batch_operations,omitempty"`

	// resolved after coercion (not in YAML):
	ResolvedFields []*coercion.Field `yaml:"-"`
	IsUserModel    bool              `yaml:"-"`
}

// FileUploadDefaults — defaults applied to ALL upload fields of a model.
type FileUploadDefaults struct {
	StoragePath  string   `yaml:"storage_path,omitempty"`
	MaxSizeMB    int      `yaml:"max_size_mb,omitempty"`
	AllowedTypes []string `yaml:"allowed_types,omitempty"`
	Required     bool     `yaml:"required,omitempty"`
}

// Relation — model-to-model link.
type Relation struct {
	Name       string `yaml:"name"`
	Type       string `yaml:"type"` // has_one|has_many|belongs_to|many_to_many
	Model      string `yaml:"model"`
	ForeignKey string `yaml:"foreign_key,omitempty"`
	JoinTable  string `yaml:"join_table,omitempty"`
	OnDelete   string `yaml:"on_delete,omitempty"`
	Omitempty  bool   `yaml:"omitempty,omitempty"`
	JSON       string `yaml:"json,omitempty"`
}

// DTO — request DTO.
type DTO struct {
	Name         string            `yaml:"name"`
	Type         string            `yaml:"type"` // create|update
	Enabled      bool              `yaml:"enabled,omitempty"`
	Partial      bool              `yaml:"partial,omitempty"`
	Fields       []string          `yaml:"fields,omitempty"`
	CustomFields []DTODCustomField `yaml:"custom_fields,omitempty"`
	FileFields   map[string]string `yaml:"file_fields,omitempty"`
}

// DTODCustomField — extra non-model DTO field.
type DTODCustomField struct {
	Name     string `yaml:"name"`
	Type     string `yaml:"type"`
	JSON     string `yaml:"json,omitempty"`
	Validate string `yaml:"validate,omitempty"`
}

// CustomGetter — extra repository query exposed as an API/web route.
type CustomGetter struct {
	Name             string            `yaml:"name"`
	Fields           []string          `yaml:"fields,omitempty"`
	FieldTypes       []string          `yaml:"field_types,omitempty"`
	Unique           bool              `yaml:"unique,omitempty"`
	Pagination       bool              `yaml:"pagination,omitempty"`
	Filters          []string          `yaml:"filters,omitempty"`
	SortBy           []string          `yaml:"sort_by,omitempty"`
	DefaultSortField string            `yaml:"default_sort_field,omitempty"`
	DefaultSortOrder string            `yaml:"default_sort_order,omitempty"`
	Response         *GetterResponse   `yaml:"response,omitempty"`
	Controller       *GetterController `yaml:"controller,omitempty"`
	WebDashboard     *WebDashboard     `yaml:"web_dashboard,omitempty"`
}

// GetterResponse — what fields/relations to return.
type GetterResponse struct {
	Fields           []string          `yaml:"fields,omitempty"`
	IncludeRelations []IncludeRelation `yaml:"include_relations,omitempty"`
	Limit            int               `yaml:"limit,omitempty"`
}

// IncludeRelation — one relation to preload (with optional nested).
type IncludeRelation struct {
	Name            string            `yaml:"name"`
	SelectFields    []string          `yaml:"select_fields,omitempty"`
	SortBy          string            `yaml:"sort_by,omitempty"`
	Limit           int               `yaml:"limit,omitempty"`
	NestedRelations []IncludeRelation `yaml:"nested_relations,omitempty"`
}

// GetterController — REST endpoint metadata for a custom getter.
type GetterController struct {
	Enabled     bool             `yaml:"enabled"`
	Path        string           `yaml:"path,omitempty"`
	Method      string           `yaml:"method,omitempty"`
	Middleware  []string         `yaml:"middleware,omitempty"`
	RBACConfig  []RBACRoleConfig `yaml:"rbac_config,omitempty"`
	Description string           `yaml:"description,omitempty"`
	QueryParams []QueryParam     `yaml:"query_params,omitempty"`
	RateLimit   RateLimitRef     `yaml:"rate_limit,omitempty"`
	FuncName    string           `yaml:"func_name,omitempty"`
	Tag         string           `yaml:"tag,omitempty"`
	Ownership   OwnershipCfg     `yaml:"ownership,omitempty"`
	CustomData  []CustomData     `yaml:"custom_data,omitempty"`
}

// ModelController — full CRUD controller config.
type ModelController struct {
	Enabled      bool         `yaml:"enabled,omitempty"`
	BasePath     string       `yaml:"base_path,omitempty"`
	Tag          string       `yaml:"tag,omitempty"`
	Middleware   []string     `yaml:"middleware,omitempty"`
	RateLimit    RateLimitRef `yaml:"rate_limit,omitempty"`
	CRUDSettings CRUDSettings `yaml:"crud_settings,omitempty"`
}

// CRUDSettings — per-operation config.
type CRUDSettings struct {
	RBACConfig  []RBACRoleConfig `yaml:"rbac_config,omitempty"`
	Create      *CRUDOperation   `yaml:"create,omitempty"`
	Get         *CRUDOperation   `yaml:"get,omitempty"`
	List        *CRUDOperation   `yaml:"list,omitempty"`
	Update      *CRUDOperation   `yaml:"update,omitempty"`
	Delete      *CRUDOperation   `yaml:"delete,omitempty"`
	BatchDelete *CRUDOperation   `yaml:"batch_delete,omitempty"`
}

// RBACRoleConfig — one role's permissions for an operation.
//
// `permissions:` is ambiguous in m.yaml: it can be a FLAT list (for custom
// getters, where there's just one operation = the getter itself):
//
//	permissions: [user.view.own]
//
// OR a map of operation → list of permission strings (for CRUD ops):
//
//	permissions:
//	  create: []
//	  list: [user.list]
//	  get: [user.view.own]
//
// Both are valid; the validator handles them uniformly through
// RBACRoleConfig.Permissions which is always normalised to the map form
// (a flat list becomes {op: list} under the synthetic key "_flat").
type RBACRoleConfig struct {
	Name        string              `yaml:"name"`
	Middleware  []string            `yaml:"middleware,omitempty"`
	Permissions map[string][]string `yaml:"-"` // normalised; populated by UnmarshalYAML
	rawPerms    interface{}         `yaml:"-"`
}

// UnmarshalYAML accepts both the flat-list and the map-of-lists shapes
// for `permissions:`, normalising to a map[string][]string. A flat list
// is stored under the synthetic key "_flat" so the validator can apply
// it to whatever operation context it's in.
func (r *RBACRoleConfig) UnmarshalYAML(unmarshal func(interface{}) error) error {
	// Shadow type to decode the raw YAML without infinite recursion.
	type raw struct {
		Name        string      `yaml:"name"`
		Middleware  []string    `yaml:"middleware,omitempty"`
		Permissions interface{} `yaml:"permissions,omitempty"`
	}
	var rr raw
	if err := unmarshal(&rr); err != nil {
		return err
	}
	r.Name = rr.Name
	r.Middleware = rr.Middleware
	r.rawPerms = rr.Permissions
	r.Permissions = normalisePermissions(rr.Permissions)
	return nil
}

// normalisePermissions converts the ambiguous `permissions:` YAML shape
// into a uniform map[string][]string. A flat list goes under "_flat".
func normalisePermissions(v interface{}) map[string][]string {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case map[string]interface{}:
		out := make(map[string][]string, len(t))
		for k, val := range t {
			out[k] = toStringSlice(val)
		}
		return out
	case map[interface{}]interface{}:
		out := make(map[string][]string, len(t))
		for k, val := range t {
			out[fmt.Sprintf("%v", k)] = toStringSlice(val)
		}
		return out
	case []interface{}:
		return map[string][]string{"_flat": toStringSlice(t)}
	case []string:
		return map[string][]string{"_flat": t}
	}
	return nil
}

// toStringSlice flattens a YAML-decoded value into a []string.
func toStringSlice(v interface{}) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case []interface{}:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, fmt.Sprintf("%v", x))
		}
		return out
	case []string:
		return t
	case string:
		return []string{t}
	}
	return []string{fmt.Sprintf("%v", v)}
}

// CRUDOperation — one CRUD endpoint config.
type CRUDOperation struct {
	Enabled      bool               `yaml:"enabled,omitempty"`
	Middleware   []string           `yaml:"middleware,omitempty"`
	DTO          string             `yaml:"dto,omitempty"`
	Response     *OperationResponse `yaml:"response,omitempty"`
	CustomData   []CustomData       `yaml:"custom_data,omitempty"`
	AutoFields   []AutoField        `yaml:"auto_fields,omitempty"`
	Validation   ValidationCfg      `yaml:"validation,omitempty"`
	TrackChanges bool               `yaml:"track_changes,omitempty"`
	HardDelete   bool               `yaml:"hard_delete,omitempty"`
	RateLimit    RateLimitRef       `yaml:"rate_limit,omitempty"`
	Ownership    OwnershipCfg       `yaml:"ownership,omitempty"`
	Limit        int                `yaml:"limit,omitempty"`
	Pagination   bool               `yaml:"pagination,omitempty"`
	QueryParams  []QueryParam       `yaml:"query_params,omitempty"`
}

// OperationResponse — what fields/relations to return from one CRUD op.
type OperationResponse struct {
	Fields           []string          `yaml:"fields,omitempty"`
	IncludeRelations []IncludeRelation `yaml:"include_relations,omitempty"`
	Limit            int               `yaml:"limit,omitempty"`
}

// CustomData — extra repo fetch merged into the JSON response.
type CustomData struct {
	Name         string   `yaml:"name"`
	Var          string   `yaml:"var,omitempty"`
	Repo         string   `yaml:"repo"`
	SelectFields []string `yaml:"select_fields,omitempty"`
	Args         []string `yaml:"args,omitempty"`
	Marshal      bool     `yaml:"marshal,omitempty"`
	SortBy       string   `yaml:"sort_by,omitempty"`
	Limit        int      `yaml:"limit,omitempty"`
	Only         []string `yaml:"only,omitempty"` // dashboard pages this block applies to (create|edit|show|list|<getter name>); empty = every page
}

// AutoField — auto-fill a model field at create time.
type AutoField struct {
	Name      string `yaml:"name,omitempty"`
	Field     string `yaml:"field,omitempty"`
	Source    string `yaml:"source,omitempty"`
	Generator string `yaml:"generator,omitempty"` // uuid | now | ...
}

// ValidationCfg — validator config.
type ValidationCfg struct {
	UseValidator bool `yaml:"use_validator,omitempty"`
}

// OwnershipCfg — ownership scoping for one operation.
type OwnershipCfg struct {
	Enabled bool   `yaml:"enabled,omitempty"`
	Source  string `yaml:"source,omitempty"` // claim | path
	Verify  string `yaml:"verify,omitempty"` // query | field
}

// QueryParam — one explicit query param declaration.
type QueryParam struct {
	Name          string   `yaml:"name"`
	Type          string   `yaml:"type,omitempty"`
	Default       string   `yaml:"default,omitempty"`
	Values        []string `yaml:"values,omitempty"`
	Format        string   `yaml:"format,omitempty"`
	AllowNonField bool     `yaml:"allow_non_field,omitempty"`
}

// BatchOperation — repository bulk method.
type BatchOperation struct {
	Name         string   `yaml:"name"`
	UpdateFields []string `yaml:"update_fields,omitempty"`
	SoftDelete   *bool    `yaml:"soft_delete,omitempty"`
	BatchSize    int      `yaml:"batch_size,omitempty"`
}

// Validate — runs every cross-reference rule the YAML's CROSS-REFERENCE
// RULES section lists.
func (m *Model) Validate(c *Config) []ValidationError {
	errs := errors.New()
	if m.Name == "" {
		errs.AddError("models", "models[]", "model.name_required",
			"every model needs a `name`.")
		return errs.Items()
	}
	if len(m.Fields) == 0 {
		errs.AddError("models", "models["+m.Name+"].fields", "model.fields_required",
			"model %q needs at least one field.", m.Name)
		return errs.Items()
	}

	// 0. Names must be unique: a repeat becomes a duplicate table or column, which
	// Postgres and sqlc reject long after validation said the config was fine.
	same := 0
	for _, mm := range c.Models {
		if mm.Name == m.Name {
			same++
		}
	}
	if same > 1 {
		errs.AddError("models", "models["+m.Name+"]", "model.duplicate",
			"model %q is declared %d times.", m.Name, same)
	}
	columns := map[string]string{}
	for _, f := range m.Fields {
		col := coercion.ToSnakeCase(f.Name)
		if prev, ok := columns[col]; ok && f.Name != "" {
			errs.AddError("models", "models["+m.Name+"].fields["+f.Name+"]", "model.field_duplicate",
				"fields %q and %q of model %q both become column %q.", prev, f.Name, m.Name, col)
		}
		columns[col] = f.Name
	}

	// 1. Coerce every field (gorm: → attrs, type kind resolution, defaults)
	owner := m.Name
	for i, rf := range m.Fields {
		label := "models[" + m.Name + "].fields[" + rf.Name + "]"
		if rf.Name == "" {
			label = "models[" + m.Name + "].fields[" + itoa(i) + "]"
		}
		resolved := c.Registry.CoerceField(&m.Fields[i], owner, label, "column", errs)
		if resolved != nil {
			m.ResolvedFields = append(m.ResolvedFields, resolved)
		}
	}

	// 2. ID field exists (after coercion; auto-injected by config.Load if missing)
	hasID := false
	for _, f := range m.ResolvedFields {
		if f.Name == "ID" || f.Name == "id" {
			hasID = true
		}
	}
	if !hasID {
		errs.AddError("models", "models["+m.Name+"].fields", "model.id_missing",
			"model %q has no ID field — auto-injection should have added one. This is a loader bug.",
			m.Name)
	}

	// 3. relations reference real models
	modelNames := map[string]bool{}
	for _, mm := range c.Models {
		modelNames[mm.Name] = true
	}
	for _, r := range m.Relations {
		path := "models[" + m.Name + "].relations[" + r.Name + "]"
		if r.Name == "" {
			errs.AddError("models", path, "relation.name_required",
				"every relation needs a `name`.")
			continue
		}
		switch r.Type {
		case "has_one", "has_many", "belongs_to", "many_to_many":
			// ok
		default:
			errs.AddError("models", path+".type", "relation.type_invalid",
				"relation %q has unknown type %q (use has_one|has_many|belongs_to|many_to_many).",
				r.Name, r.Type)
		}
		if r.Model == "" {
			errs.AddError("models", path+".model", "relation.model_required",
				"relation %q needs a `model`.", r.Name)
		} else if !modelNames[r.Model] && r.Model != m.Name {
			errs.AddError("models", path+".model", "relation.model_unknown",
				"relation %q.model %q is not a declared model.",
				r.Name, r.Model)
		}
		if r.Type == "many_to_many" && r.JoinTable == "" {
			errs.AddWarning("models", path+".join_table", "relation.join_table_defaulted",
				"many_to_many relation %q has no join_table — will be derived from the two table names.",
				r.Name)
		}
	}

	// 4. DTO fields must be model fields
	fieldNames := map[string]bool{}
	for _, f := range m.ResolvedFields {
		fieldNames[f.Name] = true
	}
	for _, d := range m.DTOs {
		dpath := "models[" + m.Name + "].dtos[" + d.Name + "]"
		for _, fn := range d.Fields {
			if !fieldNames[fn] {
				errs.AddError("models", dpath+".fields", "dto.field_not_on_model",
					"dto %q references field %q which is not on model %q.",
					d.Name, fn, m.Name)
			}
		}
		// file_fields keys must be model fields OR custom_fields names
		customNames := map[string]bool{}
		for _, c := range d.CustomFields {
			customNames[c.Name] = true
		}
		for fn := range d.FileFields {
			if !fieldNames[fn] && !customNames[fn] {
				errs.AddError("models", dpath+".file_fields", "dto.file_field_unknown",
					"dto %q file_fields key %q is neither a model field nor a custom_field.",
					d.Name, fn)
			}
		}
	}

	// 5. controller.*.dto must match a dtos[].name of THIS model
	dtoNames := map[string]bool{}
	for _, d := range m.DTOs {
		dtoNames[d.Name] = true
	}
	if m.Controller != nil && m.Controller.Enabled {
		cs := m.Controller.CRUDSettings
		checkDTOResolve(errs, m.Name, "create", cs.Create, dtoNames)
		checkDTOResolve(errs, m.Name, "update", cs.Update, dtoNames)
	}

	// 6. permission strings should be prefixed with the model's LOWERCASE
	//    name (per m.yaml SECTION 6 CROSS-REFERENCE RULE #9). The original
	//    lowercase ("user.view.own" not "User.view.own").
	modelLowerName := strings.ToLower(m.Name)
	if m.Controller != nil {
		for _, role := range m.Controller.CRUDSettings.RBACConfig {
			for op, perms := range role.Permissions {
				for _, p := range perms {
					if !startsWith(p, modelLowerName+".") {
						errs.AddWarning("models",
							"models["+m.Name+"].controller.crud_settings.rbac_config["+role.Name+"]."+op,
							"rbac.permission_prefix_mismatch",
							"permission %q does not start with %q — likely copy-pasted from another model's config.",
							p, modelLowerName+".")
					}
				}
			}
		}
	}

	return errs.Items()
}

// checkDTOResolve — if a CRUD op has a `dto:` string, it must resolve.
func checkDTOResolve(errs *errors.ErrorList, modelName, opName string, op *CRUDOperation, dtoNames map[string]bool) {
	if op == nil || op.DTO == "" {
		return
	}
	if !dtoNames[op.DTO] {
		errs.AddWarning("models",
			"models["+modelName+"].controller.crud_settings."+opName+".dto",
			"controller.dto_unknown",
			"dto %q is not defined under %s.dtos — resolve_dto() will silently fall back to a different DTO.",
			op.DTO, modelName)
	}
}

// startsWith is a small helper (no strings import needed).
func startsWith(s, prefix string) bool {
	if len(prefix) > len(s) {
		return false
	}
	return s[:len(prefix)] == prefix
}

// WebDashboard — generic per-model (and per-getter) web dashboard block.
// Defined here (not in web_dashboard.go) because it's referenced from
// Model and CustomGetter.
type WebDashboard struct {
	Enabled     bool                 `yaml:"enabled"`
	BasePath    string               `yaml:"base_path,omitempty"`
	Middleware  []string             `yaml:"middleware,omitempty"`
	Pages       map[string]bool      `yaml:"pages,omitempty"`
	Context     *WebDashboardContext `yaml:"context,omitempty"`
	Template    string               `yaml:"template,omitempty"`
	Path        string               `yaml:"path,omitempty"`
	RBACConfig  []RBACRoleConfig     `yaml:"rbac_config,omitempty"`
	Ownership   OwnershipCfg         `yaml:"ownership,omitempty"`
	QueryParams []QueryParam         `yaml:"query_params,omitempty"`
}

// WebDashboardContext — extra page context.
type WebDashboardContext struct {
	NeedUser   *bool        `yaml:"need_user,omitempty"`
	ExtraField []string     `yaml:"extra_field,omitempty"`
	NeedsPerms *bool        `yaml:"needs_perms,omitempty"`
	NeedsCSRF  *bool        `yaml:"needs_csrf,omitempty"`
	CustomData []CustomData `yaml:"custom_data,omitempty"`
}

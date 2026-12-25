package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// PathsInfo mirrors config['paths'] from share_paths.resolve_paths.
// Each layer has TWO fields: the IMPORT path (used in `import "..."` statements)
// and the OUTPUT _Dir path (the relative path under OutputDir where the
// layer's files are written). When the layer is shared, both point at
// <shared>/<layer>; otherwise both point at the service's <layer> dir.
type PathsInfo struct {
	// ── Import paths (used in `import "..."` statements) ──
	Domain       string
	Types        string
	Repository   string
	DB           string
	DTO          string
	Response     string
	RBAC         string
	Email        string
	Notification string
	FCM          string
	JWT          string
	Storage      string
	Config       string

	// ── Output dirs (relative to OutputDir, used by RenderTo relPath) ──
	DomainDir       string
	TypesDir        string
	RepositoryDir   string
	DBDir           string
	DTODir          string
	ResponseDir     string
	RBACDir         string
	EmailDir        string
	NotificationDir string
	FCMDir          string
	JWTDir          string
	StorageDir      string
	ConfigDir       string
	CornDir         string
	Corn            string
	Payment         string
	PaymentDir      string
	WorkerDir       string
	Worker          string
	WorkersDir      string
	Workers         string

	SharedEnabled bool
	SharedDir     string
	SharedModule  string
	SharedLayers  []string
}

var defaultDirs = map[string]string{
	"domain":       "internal/db",
	"types":        "internal/types",
	"repository":   "internal/repository",
	"db":           "internal/db",
	"dto":          "pkg/dto",
	"corn":         "pkg/corn",
	"payment":      "pkg/payment",
	"worker":       "pkg/worker",
	"workers":      "pkg/workers",
	"response":     "pkg/response",
	"rbac":         "pkg/rbac",
	"email":        "pkg/email",
	"notification": "pkg/notification",
	"fcm":          "pkg/fcm",
	"jwt":          "pkg/jwt",
	"storage":      "pkg/storage",
	"config":       "config",
}

// resolvePaths computes every import path templates reference as
// config.paths.<layer>, honoring the share: block (separate module or
// For each layer L:
//   - import path = "<module>/<sdir>/<L>" when shared (no separate module)
//   - import path = "<smod>/<L>" when shared with separate module
//   - import path = "<module>/<defaultDirs[L]>" when not shared
//   - output dir = "<sdir>/<L>" when shared (no separate module) OR "<smod>/<L>" —
//     actually, the output always lives under OutputDir/<sdir>/<L> regardless of
//     whether it's a separate module (the user runs `go mod tidy` in <sdir> to make
//     it a separate module). When NOT shared, output dir = <defaultDirs[L]>.
func (g *Generator) resolvePaths() PathsInfo {
	module := g.Config.Project.Module
	layers := map[string]bool{}
	sdir := ""
	smod := ""
	enabled := false
	if sh := g.Config.Share; sh != nil && sh.Enabled {
		enabled = true
		sdir = strings.Trim(sh.Dir, "/")
		if sdir == "" {
			sdir = "shared"
		}
		smod = sh.Module
		for _, l := range sh.Layers {
			layers[l] = true
		}
	}
	pdir := g.Config.Project.Dir
	prefix := ""
	if pdir != "" {
		prefix = pdir + "/"
	}
	_ = prefix
	// atImport returns the IMPORT path (for `import "..."` statements).
	atImport := func(layer string) string {
		dir, ok := defaultDirs[layer]
		if !ok {
			dir = layer
		}
		if layers[layer] {
			if smod != "" {
				return smod + "/" + layer
			}
			return module + "/" + sdir + "/" + layer
		}
		return module + "/" + dir
	}
	// atOutput returns the OUTPUT dir (relative to OutputDir; goes into
	// RenderTo's relPath). When shared, files land in <sdir>/<layer>;
	// otherwise in <defaultDirs[layer]>.
	atOutput := func(layer string) string {
		dir, ok := defaultDirs[layer]
		if !ok {
			dir = layer
		}
		if layers[layer] {
			return sdir + "/" + layer
		}
		return prefix + dir
	}
	return PathsInfo{
		// Import paths
		Domain:       atImport("domain"),
		Types:        atImport("types"),
		Repository:   atImport("repository"),
		DB:           atImport("db"),
		DTO:          atImport("dto"),
		Response:     atImport("response"),
		RBAC:         atImport("rbac"),
		Email:        atImport("email"),
		Notification: atImport("notification"),
		FCM:          atImport("fcm"),
		JWT:          atImport("jwt"),
		Storage:      atImport("storage"),
		Config:       atImport("config"),
		Payment:      atImport("payment"),
		PaymentDir:   atOutput("payment"),
		CornDir:      atOutput("corn"),
		Corn:         atImport("corn"),
		Worker:       atImport("worker"),
		WorkerDir:    atOutput("worker"),
		Workers:      atImport("workers"),
		WorkersDir:   atOutput("workers"),

		// Output dirs
		DomainDir:       atOutput("domain"),
		TypesDir:        atOutput("types"),
		RepositoryDir:   atOutput("repository"),
		DBDir:           atOutput("db"),
		DTODir:          atOutput("dto"),
		ResponseDir:     atOutput("response"),
		RBACDir:         atOutput("rbac"),
		EmailDir:        atOutput("email"),
		NotificationDir: atOutput("notification"),
		FCMDir:          atOutput("fcm"),
		JWTDir:          atOutput("jwt"),
		StorageDir:      atOutput("storage"),
		ConfigDir:       atOutput("config"),

		// Share block
		SharedEnabled: enabled,
		SharedDir:     sdir,
		SharedModule:  smod,
		SharedLayers:  keys(layers),
	}
}

// keys returns a sorted slice of map keys (so the SharedLayers field is
// deterministic — easier to test).
func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	// simple bubble sort — the slice is small (<20 elements)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// UserIDTypeInfo mirrors config['user_id_type'] (resolve_user_id_type).
type UserIDTypeInfo struct {
	GoType     string // int64 | string
	ZeroValue  string // 0 | ""
	ZeroCheck  string // <= 0 | == ""
	IsZeroExpr string // userID <= 0 | userID == ""
	LocalsCall string // utilspkg.Locals[int64](c, "user_id")
	IsNumeric  bool
	PKType     string
	SQLType    string // bigint | text | uuid — column type of the user PK; use for user_id FKs and ::casts
}

// userPKSQLType returns the Postgres type of the user model's primary key
// (bigint | text | uuid). Every user_id foreign key and every
// `sqlc.arg('user_id')::<type>` cast must use it, otherwise Postgres
// rejects `uuid = text` comparisons and the FK constraint.
func (g *Generator) userPKSQLType() string {
	if g.Config == nil {
		return "bigint"
	}
	return modelPKSQLType(g.findModel(g.Config.Project.UserModelName))
}

// modelPKSQLType returns the Postgres type (bigint | text | uuid) of a
// model's primary key — what any column referencing that model must use.
func modelPKSQLType(m *modules.Model) string {
	if m == nil {
		return "bigint"
	}
	for _, f := range m.ResolvedFields {
		if !f.Primary {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(sqlTypeOf(f)), "uuid") {
			return "uuid"
		}
		if f.YAMLType == "string" {
			return "text"
		}
		return "bigint"
	}
	return "bigint"
}

func (g *Generator) resolveUserIDType() UserIDTypeInfo {
	pk := "int64"
	if um := g.findModel(g.Config.Project.UserModelName); um != nil {
		for _, f := range um.ResolvedFields {
			if f.Primary {
				switch f.YAMLType {
				case "string":
					pk = "string"
				case "int":
					pk = "int"
				default:
					pk = "int64"
				}
			}
		}
	}
	// Framework-aware LocalsCall expression. The chi form uses "r" as
	// the request variable (matches the chi handler signature
	// func(w http.ResponseWriter, r *http.Request)).
	fw := ""
	if g.Config != nil {
		fw = g.Config.Project.Framework
	}
	if fw == "" {
		fw = "fiber"
	}
	var localsCall string
	if pk == "string" {
		switch fw {
		case "gin":
			localsCall = `c.MustGet("user_id").(string)`
		case "chi", "net/http":
			localsCall = `r.Context().Value("user_id").(string)`
		default: // fiber
			localsCall = `utilspkg.Locals[string](c, "user_id")`
		}
		return UserIDTypeInfo{
			GoType: "string", ZeroValue: `""`, ZeroCheck: `== ""`,
			IsZeroExpr: `userID == ""`,
			LocalsCall: localsCall,
			IsNumeric:  false, PKType: pk,
			SQLType: g.userPKSQLType(),
		}
	}
	switch fw {
	case "gin":
		localsCall = `c.MustGet("user_id").(int64)`
	case "chi", "net/http":
		localsCall = `r.Context().Value("user_id").(int64)`
	default: // fiber
		localsCall = `utilspkg.Locals[int64](c, "user_id")`
	}
	return UserIDTypeInfo{
		GoType: "int64", ZeroValue: "0", ZeroCheck: "<= 0",
		IsZeroExpr: "userID <= 0",
		LocalsCall: localsCall,
		IsNumeric:  true, PKType: pk,
		SQLType: "bigint",
	}
}

// CtrlRBAC — resolve_rbac_for_op / resolve_rbac_for_getter output.
type CtrlRBAC struct {
	Enabled         bool
	BypassRole      string
	FullPermissions []string
	OwnPermissions  []string
}

// CtrlOwnership — resolve_ownership output (+ rbac_dynamic).
type CtrlOwnership struct {
	Enabled     bool
	Field       string
	GoField     string
	Column      string
	Verify      string
	RBACDynamic bool
}

// MWCaps — resolve_middleware_capabilities output.
type MWCaps struct {
	ProvidesUserID bool
	ProvidesRole   bool
	ProvidesEmail  bool
}

// CtrlParam — one normalized path/claim/query param (normalize_param).
type CtrlParam struct {
	Name        string
	Type        string
	GoType      string
	Source      string // claim | path | query
	VarName     string
	CallExpr    string
	SwaggerType string
	IsNumeric   bool
	Required    bool
}

// CtrlQueryParam — one list/getter query param (normalize_query_param).
type CtrlQueryParam struct {
	Name        string
	Type        string
	SwaggerType string
	GoParse     string
	Default     string
	EnumValues  []string
	EnumName    string
	Format      string
	Required    bool
	// ParamsField is the db.<Query>Params field a custom getter's query
	// param feeds ("" = none; such params are dropped — nothing could consume
	// them and Go rejects an unused variable).
	ParamsField string
}

// CtrlPathParam — one custom-getter path param.
type CtrlPathParam struct {
	Name      string
	VarName   string
	Type      string
	FieldName string
	EnumName  string
	// IsNumeric: the sqlc param is an integer (parsed with fiber.Params[T]).
	IsNumeric bool
	// ParamsField is the db.<Query>Params field this path param feeds.
	ParamsField string
}

// ResolvedCustomCall — resolve_custom_data_call output.
type ResolvedCustomCall struct {
	Kind     string // get | getone | list
	GoMethod string
	ArgsStr  string
	PreLines string
	RowType  string
}

// CtrlCustomData — one custom_data block on an endpoint.
type CtrlCustomData struct {
	Name     string
	Var      string
	Resolved ResolvedCustomCall
}

// CtrlFileUpload — one file upload field (dto_file_uploads).
type CtrlFileUpload struct {
	Field        string
	FormField    string
	StoragePath  string
	MaxSizeMB    int
	AllowedTypes []string
	IsPointer    bool
	Required     bool
}

// CtrlUpdateField — get_update_fields entry (track_changes diffing).
type CtrlUpdateField struct {
	Name           string
	Type           string
	Kind           string
	IsPointer      bool
	IsModelPointer bool
	Nilable        bool
	Partial        bool
	Merge          bool
	DBColumn       string
}

// EpResponse — resolve_endpoint_response output.
type EpResponse struct {
	Enabled           bool
	Struct            string
	Converter         string
	ConverterListName string
	Fields            []ResponseField
	Relations         []ResponseRelation
	IsList            bool
	IsExplicit        bool
	SourceFields      []string
	RowType           string // assigned by buildProjections
}

// CtrlEndpoint — one API endpoint (CRUD op or custom getter).
type CtrlEndpoint struct {
	Type       string // create | get | list | update | delete | batch_delete | custom_getter
	Method     string
	Path       string
	FuncName   string
	Model      string
	Tag        string
	Middleware []string

	MiddlewareCaps MWCaps
	NeedsClaim     bool
	RBAC           CtrlRBAC
	Ownership      CtrlOwnership

	DTOName       string
	Response      *EpResponse
	CustomData    []CtrlCustomData
	FileUploads   []CtrlFileUpload
	HasFileUpload bool

	Params        []CtrlParam
	QueryParams   []CtrlQueryParam
	PathParams    []CtrlPathParam
	Pagination    bool // CRUD list pagination
	HasPagination bool // getter pagination

	TrackChanges bool
	UpdateFields []CtrlUpdateField
	AutoFields   []modules.AutoField

	HardDelete bool
	PKKind     string
	PKType     string

	RepoMethodIDExpr string

	// sqlc wiring — assigned by buildProjections (sql_builder port).
	Projection     string
	ProjectionKind string // get | list
	SQLCMethod     string
	SQLCParams     string // db.XParams ("" = plain-arg call)
	RowType        string
	PlainArg       bool // the by-id query has ONE argument, so sqlc takes it directly (no Params struct)
	RefetchMethod  string
	RefetchParams  string
	FetchMethod    string
	FetchParams    string

	// getter-only
	GetterName  string
	Description string
	Unique      bool
}

// ctrlContext — what handler.go.tmpl receives as {{ .Ctrl }}.
type ctrlContext struct {
	Model    string
	BasePath string
	Tag      string

	Endpoints       []*CtrlEndpoint
	GetterEndpoints []*CtrlEndpoint

	NeedsReflect bool
	NeedsLog     bool
	NeedsTime    bool
	NeedsUUID    bool
	NeedsStrings bool
	NeedsStrconv bool
	NeedsRBAC    bool
	NeedsTypes   bool // enum path params → types.X(...).IsValid()

	// import flags the handler template's import block reads
	NeedsSQLImport     bool // database/sql + errors (sql.ErrNoRows checks)
	NeedsDTOImport     bool // dtopkg (create/update bodies)
	NeedsStorageImport bool // storagepkg (file uploads)
	NeedsDBImport      bool // db "<db path>" (db.XParams literals)

	SoftDeleteEnabled bool
	SQLFilters        []SQLFilter
	SortColumns       []SortColumn
	OwnerField        string
	OwnerCol          string
	PKSQL             string
	PKGo              string
	PKKind            string
	TableName         string
}

// ──────────────────────────────────────────────────────────────────────
// RBAC / ownership / middleware resolution
// ──────────────────────────────────────────────────────────────────────

// hasUserModel — project.user_model_name resolves to a declared model.
func (g *Generator) hasUserModel() bool {
	return g.findModel(g.Config.Project.UserModelName) != nil
}

// parseRBACConfig normalizes the loader's RBACRoleConfig slice.
func parseRBACConfig(roles []modules.RBACRoleConfig) []modules.RBACRoleConfig {
	return roles
}

// resolveRBACForOp unions every role's permission for ONE op, split into
// full / own buckets (".own" suffix).
func resolveRBACForOp(roles []modules.RBACRoleConfig, opType, allPrivileges string) CtrlRBAC {
	out := CtrlRBAC{BypassRole: allPrivileges}
	for _, r := range roles {
		for _, p := range r.Permissions[opType] {
			if strings.HasSuffix(p, ".own") {
				if !containsStr(out.OwnPermissions, p) {
					out.OwnPermissions = append(out.OwnPermissions, p)
				}
			} else if !containsStr(out.FullPermissions, p) {
				out.FullPermissions = append(out.FullPermissions, p)
			}
		}
	}
	out.Enabled = len(out.FullPermissions) > 0 || len(out.OwnPermissions) > 0
	return out
}

// resolveRBACForGetter — a getter IS the operation; all permission values
// are flattened (map + "_flat" form included).
func resolveRBACForGetter(roles []modules.RBACRoleConfig, allPrivileges string) CtrlRBAC {
	out := CtrlRBAC{BypassRole: allPrivileges}
	for _, r := range roles {
		for _, perms := range r.Permissions {
			for _, p := range perms {
				if p == "" {
					continue
				}
				if strings.HasSuffix(p, ".own") {
					if !containsStr(out.OwnPermissions, p) {
						out.OwnPermissions = append(out.OwnPermissions, p)
					}
				} else if !containsStr(out.FullPermissions, p) {
					out.FullPermissions = append(out.FullPermissions, p)
				}
			}
		}
	}
	out.Enabled = len(out.FullPermissions) > 0 || len(out.OwnPermissions) > 0
	return out
}

// resolveOwnershipSimple — the field/column detector.
func (g *Generator) resolveOwnershipSimple(own modules.OwnershipCfg, m *modules.Model) CtrlOwnership {
	if !own.Enabled {
		return CtrlOwnership{Verify: own.Verify}
	}
	if !g.hasUserModel() {
		return CtrlOwnership{Verify: own.Verify}
	}
	field := findOwnerField(g.Config, m)
	if field == "" {
		return CtrlOwnership{Verify: own.Verify}
	}
	return CtrlOwnership{
		Enabled: true,
		Field:   field,
		GoField: toGoFieldName(field),
		Column:  snakeCase(field),
		Verify:  own.Verify,
	}
}

// mergeOwnershipWithRBAC — ".own" permissions imply ownership; both tiers
// present → runtime decision (rbac_dynamic).
func (g *Generator) mergeOwnershipWithRBAC(own CtrlOwnership, rbac CtrlRBAC, m *modules.Model) (CtrlOwnership, bool) {
	if !rbac.Enabled || len(rbac.OwnPermissions) == 0 {
		return own, false
	}
	if !g.hasUserModel() {
		return own, false
	}
	if !own.Enabled {
		if field := findOwnerField(g.Config, m); field != "" {
			own = CtrlOwnership{
				Enabled: true,
				Field:   field,
				GoField: toGoFieldName(field),
				Column:  snakeCase(field),
				Verify:  own.Verify,
			}
			if own.Verify == "" {
				own.Verify = "query"
			}
		}
	}
	return own, len(rbac.OwnPermissions) > 0 && len(rbac.FullPermissions) > 0
}

// builtinAuthMiddleware — name → the middleware.* enable flag it implies.
var builtinAuthMiddleware = map[string]string{
	"web_auth":               "web_auth",
	"RequireAuthAndVerified": "web_auth",
	"api_auth":               "api_auth",
}

// resolveMiddlewareCaps — what auth context the middleware chain provides.
func (g *Generator) resolveMiddlewareCaps(names []string) MWCaps {
	caps := MWCaps{}
	hasUser := g.hasUserModel()
	mwAuthEnabled := func(key string) bool {
		if g.Config.Middleware == nil {
			return true
		}
		switch key {
		case "web_auth":
			return g.Config.Middleware.WebAuth.Enabled
		case "api_auth":
			return g.Config.Middleware.APIAuth.Enabled
		}
		return true
	}
	grant := func() {
		if hasUser {
			caps.ProvidesUserID = true
			caps.ProvidesRole = true
		}
	}
	applyClaims := func(claims []modules.DefinitionClaim) {
		for _, c := range claims {
			switch c.Name {
			case "user_id":
				caps.ProvidesUserID = true
			case "role":
				caps.ProvidesRole = true
			case "email":
				caps.ProvidesEmail = true
			}
		}
	}
	defs := map[string]*modules.Definition{}
	if g.Config.Middleware != nil {
		for i := range g.Config.Middleware.Definitions {
			defs[g.Config.Middleware.Definitions[i].Name] = &g.Config.Middleware.Definitions[i]
		}
	}
	for _, name := range names {
		mw, ok := defs[name]
		if !ok {
			if key, isBuiltin := builtinAuthMiddleware[name]; isBuiltin && mwAuthEnabled(key) {
				grant()
			}
			continue
		}
		switch mw.Type {
		case "jwt":
			applyClaims(mw.Claims)
		case "combined":
			for _, comp := range mw.Components {
				switch comp.Type {
				case "jwt":
					applyClaims(comp.Claims)
				case "api_auth":
					if mwAuthEnabled("api_auth") && hasUser {
						caps.ProvidesUserID = true
						caps.ProvidesRole = true
						caps.ProvidesEmail = true
					}
				case "session_auth":
					applyClaims(comp.Claims)
				}
			}
		}
	}
	return caps
}

// collectMiddleware — global + endpoint + per-role extras, deduped.
func collectMiddleware(epMW []string, globalMW []string, roles []modules.RBACRoleConfig) []string {
	mws := append([]string{}, epMW...)
	if len(epMW) == 0 {
		mws = append([]string{}, globalMW...)
	}
	for _, r := range roles {
		mws = append(mws, r.Middleware...)
	}
	seen := map[string]bool{}
	out := []string{}
	for _, m := range mws {
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// ──────────────────────────────────────────────────────────────────────
// params / query params / DTO / file uploads / update fields
// ──────────────────────────────────────────────────────────────────────

func swaggerTypeOf(goType string) string {
	switch goType {
	case "bool", "*bool":
		return "boolean"
	case "int", "int64", "*int", "*int64":
		return "integer"
	case "float64", "float32":
		return "number"
	default:
		return "string"
	}
}

// normalizeParam ports normalize_param.
func normalizeParam(name, ptype, source string) CtrlParam {
	goType := map[string]string{"int": "int", "int64": "int64", "string": "string", "bool": "bool"}[ptype]
	if goType == "" {
		goType = "string"
	}
	varName := snakeCase(name)
	callExpr := varName
	if goType == "int" {
		callExpr = "int64(" + varName + ")"
	}
	return CtrlParam{
		Name: name, Type: ptype, GoType: goType, Source: source,
		VarName: varName, CallExpr: callExpr,
		SwaggerType: swaggerTypeOf(ptype),
		IsNumeric:   ptype == "int" || ptype == "int64" || ptype == "float64" || ptype == "float32",
		Required:    true,
	}
}

// defaultParamsForOp ports default_params_for_op.
func defaultParamsForOp(_ *modules.CRUDOperation, opType, pkType string) []CtrlParam {
	if opType == "create" || opType == "list" {
		return nil
	}
	return []CtrlParam{normalizeParam("id", pkType, "path")}
}

// buildPathFromParams — "/:id" style suffix from path params.
func buildPathFromParams(params []CtrlParam) string {
	segs := []string{}
	for _, p := range params {
		if p.Source == "path" {
			segs = append(segs, ":"+p.Name)
		}
	}
	if len(segs) == 0 {
		return ""
	}
	return "/" + strings.Join(segs, "/")
}

var reservedQueryParams = map[string]bool{
	"page": true, "page_size": true, "sort_by": true, "sort_order": true,
	"search": true, "include_deleted": true, "has_more": true,
}

// buildQueryParams ports build_query_params (explicit entries validated
// against model fields + auto entries from filters/sorts).
func (g *Generator) buildQueryParams(m *modules.Model, sourceFilters, sourceSorts []string, defaultSortField, defaultSortOrder string, explicit []modules.QueryParam) []CtrlQueryParam {
	out := []CtrlQueryParam{}
	explicitNames := map[string]bool{}
	fieldByName := func(n string) *coercion.Field {
		for _, f := range m.ResolvedFields {
			if strings.EqualFold(f.Name, n) || strings.EqualFold(f.Name, toGoFieldName(n)) {
				return f
			}
		}
		return nil
	}
	for _, p := range explicit {
		if !reservedQueryParams[p.Name] && !p.AllowNonField && fieldByName(p.Name) == nil {
			continue // non-field control params must opt in via allow_non_field
		}
		t := p.Type
		if t == "" {
			t = "string"
		}
		qp := CtrlQueryParam{
			Name: p.Name, Type: t, SwaggerType: swaggerTypeOf(t),
			GoParse: map[string]string{"int": "int", "int64": "int", "bool": "bool", "date": "date", "enum": "string", "float": "float"}[t],
			Default: p.Default, EnumValues: p.Values, Format: p.Format,
		}
		if qp.GoParse == "" {
			qp.GoParse = "string"
		}
		if fc := fieldByName(p.Name); fc != nil && fc.Kind == coercion.KindEnum {
			qp.EnumName = fc.EnumName
			if len(qp.EnumValues) == 0 {
				qp.EnumValues = g.enumValues(fc.EnumName)
			}
			qp.GoParse = "string"
		}
		out = append(out, qp)
		explicitNames[p.Name] = true
	}
	for _, f := range sourceFilters {
		if explicitNames[f] {
			continue
		}
		if f == "search" {
			out = append(out, CtrlQueryParam{Name: "search", Type: "string", SwaggerType: "string", GoParse: "string"})
			continue
		}
		fc := fieldByName(f)
		if fc != nil && fc.Kind == coercion.KindEnum {
			out = append(out, CtrlQueryParam{Name: f, Type: "enum", SwaggerType: "string", GoParse: "string", EnumName: fc.EnumName, EnumValues: g.enumValues(fc.EnumName)})
			continue
		}
		if fc != nil && fc.Kind == coercion.KindArray {
			elem := strings.TrimPrefix(fc.DTOType, "[]")
			if elem == "int64" || elem == "int32" {
				out = append(out, CtrlQueryParam{Name: f, Type: elem, SwaggerType: "integer", GoParse: "int"})
			} else {
				out = append(out, CtrlQueryParam{Name: f, Type: "string", SwaggerType: "string", GoParse: "string"})
			}
			continue
		}
		if f == "id" || strings.HasSuffix(f, "_id") {
			out = append(out, CtrlQueryParam{Name: f, Type: "int64", SwaggerType: "integer", GoParse: "int"})
			continue
		}
		if fc != nil {
			ft := strings.TrimPrefix(fc.Type, "*")
			switch ft {
			case "bool":
				out = append(out, CtrlQueryParam{Name: f, Type: "bool", SwaggerType: "boolean", GoParse: "bool"})
				continue
			case "int", "int64":
				out = append(out, CtrlQueryParam{Name: f, Type: ft, SwaggerType: "integer", GoParse: "int"})
				continue
			}
		}
		out = append(out, CtrlQueryParam{Name: f, Type: "string", SwaggerType: "string", GoParse: "string"})
	}
	if len(sourceSorts) > 0 && !explicitNames["sort_by"] {
		ds := defaultSortField
		if ds == "" {
			ds = "created_at"
		}
		vals := append([]string{}, sourceSorts...)
		sortStrings(vals)
		out = append(out, CtrlQueryParam{Name: "sort_by", Type: "enum", SwaggerType: "string", GoParse: "string", Default: ds, EnumValues: vals})
	}
	if len(sourceSorts) > 0 && !explicitNames["sort_order"] {
		dso := defaultSortOrder
		if dso == "" {
			dso = "desc"
		}
		out = append(out, CtrlQueryParam{Name: "sort_order", Type: "enum", SwaggerType: "string", GoParse: "string", Default: dso, EnumValues: []string{"asc", "desc"}})
	}
	return out
}

func (g *Generator) enumValues(enumName string) []string {
	if e := g.Config.Registry.Enums[enumName]; e != nil {
		return append([]string{}, e.Values...)
	}
	return nil
}

func sortStrings(ss []string) {
	for i := 0; i < len(ss); i++ {
		for j := i + 1; j < len(ss); j++ {
			if ss[j] < ss[i] {
				ss[i], ss[j] = ss[j], ss[i]
			}
		}
	}
}

// resolveDTO ports resolve_dto: named DTO, else first dto of the op type,
// else the conventional "<Op><Model>Request".
func (g *Generator) resolveDTO(m *modules.Model, dtoName, opType string) string {
	if dtoName != "" {
		for _, d := range m.DTOs {
			if d.Name == dtoName || d.Type == dtoName {
				return d.Name
			}
		}
		for _, d := range m.DTOs {
			if d.Type == opType {
				return d.Name
			}
		}
		return dtoName
	}
	for _, d := range m.DTOs {
		if d.Type == opType {
			return d.Name
		}
	}
	return upperFirst(opType) + m.Name + "Request"
}

// processFileUploads ports process_file_uploads / dto_file_uploads.
func (g *Generator) processFileUploads(m *modules.Model, dtoName string) []CtrlFileUpload {
	if dtoName == "" {
		return nil
	}
	var dto *modules.DTO
	for i := range m.DTOs {
		if m.DTOs[i].Name == dtoName {
			dto = &m.DTOs[i]
			break
		}
	}
	if dto == nil || len(dto.FileFields) == 0 {
		return nil
	}
	def := m.FileUploadDefaults
	out := []CtrlFileUpload{}
	// deterministic order: follow the DTO's declared field list, then any
	// file_fields keys not listed in fields.
	ordered := append([]string{}, dto.Fields...)
	for name := range dto.FileFields {
		if !containsStr(ordered, name) {
			ordered = append(ordered, name)
		}
	}
	for _, fieldName := range ordered {
		if dto.FileFields[fieldName] != "file" {
			continue
		}
		var fc *coercion.Field
		for _, f := range m.ResolvedFields {
			if strings.EqualFold(f.Name, fieldName) {
				fc = f
				break
			}
		}
		sp := def.StoragePath
		if sp == "" {
			sp = "uploads/" + strings.ToLower(m.Name)
		}
		mb := def.MaxSizeMB
		if mb == 0 {
			mb = 5
		}
		out = append(out, CtrlFileUpload{
			Field:        fieldName,
			FormField:    snakeCase(fieldName),
			StoragePath:  sp,
			MaxSizeMB:    mb,
			AllowedTypes: append([]string{}, def.AllowedTypes...),
			IsPointer:    fc != nil && strings.HasPrefix(fc.Type, "*"),
			Required:     def.Required,
		})
	}
	return out
}

// getUpdateFields ports get_update_fields (track_changes diff info).
func getUpdateFields(m *modules.Model, dtoName string) []CtrlUpdateField {
	if dtoName == "" {
		return nil
	}
	var dto *modules.DTO
	for i := range m.DTOs {
		if m.DTOs[i].Name == dtoName {
			dto = &m.DTOs[i]
			break
		}
	}
	if dto == nil {
		return nil
	}
	fieldByName := func(n string) *coercion.Field {
		for _, f := range m.ResolvedFields {
			if strings.EqualFold(f.Name, n) {
				return f
			}
		}
		return nil
	}
	out := []CtrlUpdateField{}
	for _, fieldName := range dto.Fields {
		if dto.FileFields[fieldName] == "file" {
			continue
		}
		fc := fieldByName(fieldName)
		if fc == nil {
			continue
		}
		isModelPtr := strings.HasPrefix(fc.Type, "*")
		nilable := fc.Kind == coercion.KindArray || fc.Kind == coercion.KindJSONRaw || fc.Kind == coercion.KindJSONStructList
		out = append(out, CtrlUpdateField{
			Name:           fc.Name,
			Type:           fc.Type,
			Kind:           string(fc.Kind),
			IsPointer:      (dto.Partial || isModelPtr) && !nilable,
			IsModelPointer: isModelPtr,
			Nilable:        nilable,
			Partial:        dto.Partial,
			Merge:          false,
			DBColumn:       columnName(fc),
		})
	}
	// file fields appended (tracked separately by the handler)
	for _, fieldName := range dto.Fields {
		if dto.FileFields[fieldName] != "file" {
			continue
		}
		fc := fieldByName(fieldName)
		if fc == nil {
			continue
		}
		out = append(out, CtrlUpdateField{
			Name:           fc.Name,
			Type:           "file",
			Kind:           "file",
			IsModelPointer: strings.HasPrefix(fc.Type, "*"),
			DBColumn:       columnName(fc),
		})
	}
	return out
}

// ──────────────────────────────────────────────────────────────────────
// custom data resolution (resolve_custom_data_call)
// ──────────────────────────────────────────────────────────────────────

func (g *Generator) resolveCustomDataCall(cd modules.CustomData) ResolvedCustomCall {
	repo := cd.Repo
	args := []string{}
	for _, a := range cd.Args {
		if a != "opts" {
			args = append(args, a)
		}
	}
	sortBy := cd.SortBy
	dataVar := cd.Var
	if dataVar == "" {
		dataVar = strings.ToLower(repo)
	}

	var target *modules.Model
	for i := range g.Config.Models {
		if g.Config.Models[i].Name == repo {
			target = &g.Config.Models[i]
			break
		}
	}
	targetHasOwner := false
	if target != nil {
		targetHasOwner = findOwnerField(g.Config, target) != ""
	}

	// Single-arg → Get<Repo>(ctx, id)
	if len(args) == 1 {
		idArg := args[0]
		if targetHasOwner {
			return ResolvedCustomCall{
				Kind: "get", GoMethod: "Get" + repo,
				ArgsStr: fmt.Sprintf("db.Get%sParams{ID: %s}", repo, idArg),
				RowType: "db.Get" + repo + "Row",
			}
		}
		return ResolvedCustomCall{
			Kind: "get", GoMethod: "Get" + repo, ArgsStr: idArg,
			RowType: "db.Get" + repo + "Row",
		}
	}

	// List → List<Repo>(ctx, db.List<Repo>Params{...})
	limitVal := cd.Limit
	if limitVal == 0 {
		limitVal = 10
	}
	limitVar := dataVar + "Limit"
	parts := []string{}
	if target != nil && softDeleteEnabled(target) {
		parts = append(parts, "IncludeDeleted: false")
	}
	if sortBy != "" {
		sb := strings.Fields(sortBy)
		if len(sb) >= 1 {
			parts = append(parts, fmt.Sprintf("SortBy: %q", sb[0]))
		}
		if len(sb) >= 2 {
			parts = append(parts, fmt.Sprintf("SortDir: %q", sb[1]))
		}
	} else {
		parts = append(parts, `SortBy: "name"`, `SortDir: "asc"`)
	}
	parts = append(parts, "Lim: &"+limitVar, "Off: 0")
	params := fmt.Sprintf("db.List%sParams{%s}", repo, strings.Join(parts, ", "))
	kind := "list"
	if cd.Marshal {
		// CustomData has no unique flag — Marshal is the closest marker
		// for "single value out of a list".
		kind = "list"
	}
	return ResolvedCustomCall{
		Kind:     kind,
		GoMethod: "List" + repo,
		ArgsStr:  params,
		PreLines: fmt.Sprintf("%s := int32(%d)", limitVar, limitVal),
		RowType:  "db.List" + repo + "Row",
	}
}

// ──────────────────────────────────────────────────────────────────────
// endpoint response resolution (resolve_endpoint_response)
// ──────────────────────────────────────────────────────────────────────

var disabledEpResponse = &EpResponse{Struct: "SuccessResponse"}

// resolveEndpointResponse ports resolve_endpoint_response. getter != nil
// means epType == custom_getter (epCfg is the getter itself).
func (g *Generator) resolveEndpointResponse(ctx *SQLModelContext, respCfg *modules.OperationResponse, epType string, getter *modules.CustomGetter) *EpResponse {
	m := ctx.Model

	var explicitFields []string
	var relConfigs []modules.IncludeRelation
	if getter != nil {
		if getter.Response == nil {
			return disabledEpResponse
		}
		explicitFields = getter.Response.Fields
		relConfigs = getter.Response.IncludeRelations
	} else if respCfg != nil {
		explicitFields = respCfg.Fields
		relConfigs = respCfg.IncludeRelations
	} else {
		return disabledEpResponse
	}
	// `fields: []` → auto-expand to all non-hidden, non-sensitive fields
	if explicitFields != nil && len(explicitFields) == 0 {
		explicitFields = ctx.autoFields()
	}
	if len(explicitFields) == 0 {
		return disabledEpResponse
	}

	includeTS := epType == "get" || epType == "create" || epType == "update"

	var epResp EpResponse
	switch epType {
	case "list":
		epResp = EpResponse{
			Struct: m.Name + "ListItem", Converter: "To" + m.Name + "ListItem",
			ConverterListName: "To" + m.Name + "ListItemListItems",
			IsList:            true,
		}
	case "custom_getter":
		name := getter.Name
		epResp = EpResponse{
			Struct:            name + "Response",
			Converter:         "To" + name + "Response",
			ConverterListName: "To" + name + "ResponseList",
			IsList:            !getter.Unique,
		}
	default:
		epResp = EpResponse{
			Struct:            fmt.Sprintf("%s%sResponse", m.Name, upperFirst(epType)),
			Converter:         "To" + m.Name + upperFirst(epType) + "Response",
			ConverterListName: "To" + m.Name + upperFirst(epType) + "ResponseList",
		}
	}

	epResp.Fields = g.responseFields(ctx, explicitFields, includeTS)
	epResp.Relations = g.resolveRelations(m, relConfigs)
	epResp.Enabled = true
	epResp.IsExplicit = true

	// source_fields: the SELECT column list — every column the converter
	// reads, including auto-added timestamps.
	src := append([]string{}, explicitFields...)
	if includeTS && m.Timestamps {
		maybeAppend(&src, "created_at", ctx.AddCreatedAt)
		maybeAppend(&src, "updated_at", ctx.AddUpdatedAt)
		maybeAppend(&src, "deleted_at", ctx.SoftDeleteEnabled)
	}
	epResp.SourceFields = src
	return &epResp
}

func maybeAppend(dst *[]string, name string, when bool) {
	if when && !containsStr(*dst, name) {
		*dst = append(*dst, name)
	}
}

// ──────────────────────────────────────────────────────────────────────
// the ctrl context builder (process_controller)
// ──────────────────────────────────────────────────────────────────────

// buildControllerContext ports process_controller. Returns nil when the
// model's controller block is absent/disabled (getter endpoints are gated
func (g *Generator) buildControllerContext(ctx *SQLModelContext) *ctrlContext {
	m := ctx.Model
	ctrlCfg := m.Controller
	if ctrlCfg == nil || !ctrlCfg.Enabled {
		return nil
	}
	name := m.Name
	basePath := ctrlCfg.BasePath
	if basePath == "" {
		basePath = "/api/" + strings.ToLower(name) + "s"
	}
	tag := ctrlCfg.Tag
	if tag == "" {
		tag = name
	}
	userModelName := g.Config.Project.UserModelName

	// global RBAC gate
	globalRBAC := g.Config.RBAC != nil && g.Config.RBAC.Enabled && g.hasUserModel()
	allPrivileges := ""
	if g.Config.RBAC != nil {
		allPrivileges = g.Config.RBAC.AllPrivileges
	}
	roles := []modules.RBACRoleConfig{}
	if globalRBAC {
		roles = parseRBACConfig(ctrlCfg.CRUDSettings.RBACConfig)
	}
	rbacFor := func(epType string) CtrlRBAC {
		key := map[string]string{"batch_delete": "delete"}[epType]
		if key == "" {
			key = epType
		}
		return resolveRBACForOp(roles, key, allPrivileges)
	}
	pkType := ctx.PKGo
	pkKind := "numeric"
	if ctx.PKSQL == "text" || ctx.PKSQL == "uuid" {
		pkKind = "string"
	}

	ctrl := &ctrlContext{
		Model:             name,
		BasePath:          basePath,
		Tag:               tag,
		SoftDeleteEnabled: ctx.SoftDeleteEnabled,
		SQLFilters:        ctx.SQLFilters,
		SortColumns:       ctx.SortColumns,
		OwnerField:        ctx.OwnerField,
		OwnerCol:          ctx.OwnerCol,
		PKSQL:             ctx.PKSQL,
		PKGo:              ctx.PKGo,
		PKKind:            pkKind,
		TableName:         ctx.TableName,
	}

	// ownership+rbac merge helper shared by all ops
	type ownRBAC struct {
		own  CtrlOwnership
		rbac CtrlRBAC
		dyn  bool
	}
	resolve := func(ownCfg modules.OwnershipCfg, epType string, params []CtrlParam, simple bool) ownRBAC {
		var own CtrlOwnership
		if simple {
			own = g.resolveOwnershipSimple(ownCfg, m)
		} else {
			own = g.resolveOwnershipSimple(ownCfg, m)
		}
		rbac := rbacFor(epType)
		if !simple {
			// resolve_ownership (full): source override via path param detection
			if own.Enabled && m.Name != userModelName {
				for _, p := range params {
					if snakeCase(p.Name) == own.Column || strings.EqualFold(p.Name, strings.ToLower(own.Field)) {
						break
					}
				}
			}
		}
		own, dyn := g.mergeOwnershipWithRBAC(own, rbac, m)
		own.RBACDynamic = dyn
		return ownRBAC{own, rbac, dyn}
	}
	// disable ownership when the middleware chain can't supply user_id
	gateOwnership := func(or ownRBAC, mw []string) ownRBAC {
		if or.own.Enabled && !g.resolveMiddlewareCaps(mw).ProvidesUserID {
			or.own = CtrlOwnership{}
		}
		return or
	}
	mwFor := func(ep *modules.CRUDOperation, opType string) []string {
		var epMW []string
		if ep != nil {
			epMW = ep.Middleware
		}
		return collectMiddleware(epMW, ctrlCfg.Middleware, roles)
	}
	resolveCustomData := func(cds []modules.CustomData) []CtrlCustomData {
		out := []CtrlCustomData{}
		for _, cd := range cds {
			v := cd.Var
			if v == "" {
				v = strings.ToLower(cd.Repo)
			}
			out = append(out, CtrlCustomData{
				Name:     cd.Name,
				Var:      v,
				Resolved: g.resolveCustomDataCall(cd),
			})
		}
		return out
	}

	cs := &ctrlCfg.CRUDSettings
	// opEnable helper: nil-safe enabled check
	enabled := func(op *modules.CRUDOperation) bool { return op != nil && op.Enabled }

	// ── CREATE ──
	if enabled(cs.Create) {
		dtoName := g.resolveDTO(m, cs.Create.DTO, "create")
		fileUps := g.processFileUploads(m, dtoName)
		resp := g.resolveEndpointResponse(ctx, cs.Create.Response, "create", nil)
		epMW := mwFor(cs.Create, "create")
		mwCaps := g.resolveMiddlewareCaps(epMW)
		or := gateOwnership(resolve(cs.Create.Ownership, "create", nil, true), epMW)
		needsClaim := (or.own.Enabled || or.rbac.Enabled ||
			anyAutoFieldContext(cs.Create.AutoFields)) && mwCaps.ProvidesUserID
		ctrl.Endpoints = append(ctrl.Endpoints, &CtrlEndpoint{
			Type: "create", Method: "POST", Path: basePath,
			FuncName: "Create" + name, Model: name, Tag: tag,
			Middleware: epMW, MiddlewareCaps: mwCaps,
			Response: resp, DTOName: dtoName,
			CustomData:  resolveCustomData(cs.Create.CustomData),
			FileUploads: fileUps, HasFileUpload: len(fileUps) > 0,
			Ownership: or.own, RBAC: or.rbac, NeedsClaim: needsClaim,
			AutoFields: cs.Create.AutoFields,
		})
	}

	// ── GET ──
	if enabled(cs.Get) {
		params := defaultParamsForOp(cs.Get, "get", pkType)
		pathSuffix := buildPathFromParams(params)
		resp := g.resolveEndpointResponse(ctx, cs.Get.Response, "get", nil)
		epMW := mwFor(cs.Get, "get")
		mwCaps := g.resolveMiddlewareCaps(epMW)
		or := gateOwnership(resolve(cs.Get.Ownership, "get", params, false), epMW)
		ctrl.Endpoints = append(ctrl.Endpoints, &CtrlEndpoint{
			Type: "get", Method: "GET", Path: pathJoin(basePath, pathSuffix),
			FuncName: "Get" + name + "ByID", Model: name, Tag: tag,
			Middleware: epMW, MiddlewareCaps: mwCaps,
			Response: resp, Params: params,
			RepoMethodIDExpr: idExprOf(params),
			Ownership:        or.own, RBAC: or.rbac, NeedsClaim: or.own.Enabled,
			CustomData: resolveCustomData(cs.Get.CustomData),
		})
	}

	// ── LIST ──
	if enabled(cs.List) {
		params := defaultParamsForOp(cs.List, "list", pkType)
		resp := g.resolveEndpointResponse(ctx, cs.List.Response, "list", nil)
		epMW := mwFor(cs.List, "list")
		mwCaps := g.resolveMiddlewareCaps(epMW)
		or := gateOwnership(resolve(cs.List.Ownership, "list", params, true), epMW)
		pagination := cs.List.Pagination || m.Pagination
		ctrl.Endpoints = append(ctrl.Endpoints, &CtrlEndpoint{
			Type: "list", Method: "GET", Path: pathJoin(basePath, buildPathFromParams(params)),
			FuncName: "List" + name + "s", Model: name, Tag: tag,
			Middleware: epMW, MiddlewareCaps: mwCaps,
			Response: resp, Pagination: pagination,
			QueryParams: g.buildQueryParams(m, m.Filters, m.SortBy, m.DefaultSortField, m.DefaultSortOrder, cs.List.QueryParams),
			Ownership:   or.own, RBAC: or.rbac,
			NeedsClaim: (or.own.Enabled || anyParamSource(params, "claim")) && mwCaps.ProvidesUserID,
			CustomData: resolveCustomData(cs.List.CustomData),
		})
	}

	// ── UPDATE ──
	if enabled(cs.Update) {
		dtoName := g.resolveDTO(m, cs.Update.DTO, "update")
		fileUps := g.processFileUploads(m, dtoName)
		params := defaultParamsForOp(cs.Update, "update", pkType)
		resp := g.resolveEndpointResponse(ctx, cs.Update.Response, "update", nil)
		epMW := mwFor(cs.Update, "update")
		mwCaps := g.resolveMiddlewareCaps(epMW)
		or := gateOwnership(resolve(cs.Update.Ownership, "update", params, false), epMW)
		var updateFields []CtrlUpdateField
		if cs.Update.TrackChanges {
			updateFields = getUpdateFields(m, dtoName)
		}
		ctrl.Endpoints = append(ctrl.Endpoints, &CtrlEndpoint{
			Type: "update", Method: "PATCH", Path: pathJoin(basePath, buildPathFromParams(params)),
			FuncName: "Update" + name, Model: name, Tag: tag,
			Middleware: epMW, MiddlewareCaps: mwCaps,
			Response: resp, Params: params, DTOName: dtoName,
			RepoMethodIDExpr: idExprOf(params),
			FileUploads:      fileUps, HasFileUpload: len(fileUps) > 0,
			Ownership: or.own, RBAC: or.rbac, NeedsClaim: or.own.Enabled,
			TrackChanges: cs.Update.TrackChanges, UpdateFields: updateFields,
			CustomData: resolveCustomData(cs.Update.CustomData),
		})
	}

	// ── DELETE ──
	if enabled(cs.Delete) {
		params := defaultParamsForOp(cs.Delete, "delete", pkType)
		epMW := mwFor(cs.Delete, "delete")
		mwCaps := g.resolveMiddlewareCaps(epMW)
		or := gateOwnership(resolve(cs.Delete.Ownership, "delete", params, false), epMW)
		resp := g.resolveEndpointResponse(ctx, cs.Delete.Response, "delete", nil)
		ctrl.Endpoints = append(ctrl.Endpoints, &CtrlEndpoint{
			Type: "delete", Method: "DELETE", Path: pathJoin(basePath, buildPathFromParams(params)),
			FuncName: "Delete" + name, Model: name, Tag: tag,
			Middleware: epMW, MiddlewareCaps: mwCaps,
			Params: params, RepoMethodIDExpr: idExprOf(params),
			Ownership: or.own, RBAC: or.rbac, NeedsClaim: or.own.Enabled,
			HardDelete: cs.Delete.HardDelete, Response: resp,
			CustomData: resolveCustomData(cs.Delete.CustomData),
		})
	}

	// ── BATCH DELETE ──
	if enabled(cs.BatchDelete) {
		epMW := mwFor(cs.BatchDelete, "batch_delete")
		mwCaps := g.resolveMiddlewareCaps(epMW)
		rbac := rbacFor("batch_delete")
		or := gateOwnership(resolve(cs.BatchDelete.Ownership, "batch_delete", nil, true), epMW)
		ctrl.Endpoints = append(ctrl.Endpoints, &CtrlEndpoint{
			Type: "batch_delete", Method: "DELETE", Path: basePath + "/batch",
			FuncName: "BatchDelete" + name, Model: name, Tag: tag,
			Middleware: epMW, MiddlewareCaps: mwCaps,
			RBAC: rbac, Ownership: or.own,
			PKKind: pkKind, PKType: pkType,
			NeedsClaim: (rbac.Enabled || or.own.Enabled) && mwCaps.ProvidesUserID,
			HardDelete: cs.BatchDelete.HardDelete,
		})
	}

	// ── CUSTOM GETTERS ──
	for i := range m.CustomGetters {
		getter := &m.CustomGetters[i]
		gCtrl := getter.Controller
		if gCtrl == nil || !gCtrl.Enabled {
			continue
		}
		gName := getter.Name
		gPath := gCtrl.Path
		if gPath == "" {
			gPath = basePath + "/" + strings.ToLower(gName)
		}
		gMethod := gCtrl.Method
		if gMethod == "" {
			gMethod = "GET"
		}
		gMethod = strings.ToUpper(gMethod)

		var getterRoles []modules.RBACRoleConfig
		if globalRBAC {
			getterRoles = parseRBACConfig(gCtrl.RBACConfig)
		}
		gMW := collectMiddleware(gCtrl.Middleware, ctrlCfg.Middleware, getterRoles)
		gCaps := g.resolveMiddlewareCaps(gMW)

		// path params from getter fields
		pathParams := []CtrlPathParam{}
		for j, f := range getter.Fields {
			ft := "string"
			if j < len(getter.FieldTypes) {
				ft = getter.FieldTypes[j]
			}
			enumName := ""
			if fc := fieldOnModel(m, f); fc != nil {
				enumName = fc.EnumName
			}
			// the sqlc arg for this field: column → pg type → Go type, the
			// same rules the web dashboard uses for its getter pages.
			column := snakeCase(f)
			pgt := ""
			for _, c := range ctx.SQLColumns {
				if c.GoName == f {
					column, pgt = c.Column, strings.ToLower(c.SQLType)
					break
				}
			}
			goType := "string"
			switch pgt {
			case "bigint":
				goType = "int64"
			case "integer", "smallint":
				goType = "int32"
			case "boolean":
				goType = "bool"
			}
			if goType != "string" {
				ft = goType
			}
			pathParams = append(pathParams, CtrlPathParam{
				Name: strings.ToLower(f), VarName: strings.ToLower(f),
				Type: ft, FieldName: f, EnumName: enumName,
				IsNumeric:   goType == "int64" || goType == "int32",
				ParamsField: toGoFieldName(column),
			})
		}
		// auto-append :name placeholders the route forgot (Fix J)
		for _, pp := range pathParams {
			if !strings.Contains(gPath, ":"+pp.Name) {
				gPath = strings.TrimRight(gPath, "/") + "/" + ":" + pp.Name
			}
		}

		gOwn := g.resolveOwnershipSimple(gCtrl.Ownership, m)
		gRBAC := CtrlRBAC{}
		if globalRBAC {
			gRBAC = resolveRBACForGetter(gCtrl.RBACConfig, allPrivileges)
		}
		gOwn, gDyn := g.mergeOwnershipWithRBAC(gOwn, gRBAC, m)
		gOwn.RBACDynamic = gDyn
		if gOwn.Enabled && !gCaps.ProvidesUserID {
			gOwn = CtrlOwnership{}
		}
		gQueryParams := g.buildQueryParams(m, getter.Filters, getter.SortBy, getter.DefaultSortField, getter.DefaultSortOrder, gCtrl.QueryParams)
		if getter.Unique {
			gQueryParams = nil // single-row getters take path params only
		} else {
			filterField := map[string]string{}
			for _, f := range ctx.SQLFilters {
				filterField[f.Arg] = f.Go
			}
			var mapped []CtrlQueryParam
			for _, p := range gQueryParams {
				switch p.Name {
				case "sort_by":
					p.ParamsField = "SortBy"
				case "sort_order":
					p.ParamsField = "SortDir"
				default:
					if p.ParamsField = filterField[p.Name]; p.ParamsField == "" {
						continue
					}
				}
				mapped = append(mapped, p)
			}
			gQueryParams = mapped
		}
		gResp := g.resolveEndpointResponse(ctx, nil, "custom_getter", getter)
		gTag := gCtrl.Tag
		if gTag == "" {
			gTag = tag
		}
		funcName := gCtrl.FuncName
		if funcName == "" {
			funcName = gName
		}

		ep := &CtrlEndpoint{
			Type: "custom_getter", Method: gMethod, Path: gPath,
			FuncName: funcName, GetterName: gName, Model: name, Tag: gTag,
			Middleware: gMW, MiddlewareCaps: gCaps,
			NeedsClaim:    gOwn.Enabled && gCaps.ProvidesUserID,
			QueryParams:   gQueryParams,
			PathParams:    pathParams,
			HasPagination: getter.Pagination,
			Pagination:    getter.Pagination,
			Response:      gResp,
			Ownership:     gOwn, RBAC: gRBAC,
			Unique:      getter.Unique,
			Description: gCtrl.Description,
			CustomData:  resolveCustomData(nil),
		}
		// getter-level custom_data (Controller.custom_data)
		if gc := getterCustomData(gCtrl); len(gc) > 0 {
			ep.CustomData = resolveCustomData(gc)
		}
		ctrl.GetterEndpoints = append(ctrl.GetterEndpoints, ep)
	}

	// ── file-wide flags ──
	needsReflect, needsLog := false, false
	for _, ep := range append(append([]*CtrlEndpoint{}, ctrl.Endpoints...), ctrl.GetterEndpoints...) {
		if ep.TrackChanges {
			needsLog = true
			for _, f := range ep.UpdateFields {
				switch f.Kind {
				case "array", "json_raw", "json_struct", "json_struct_list", "embedded_struct":
					needsReflect = true
				}
			}
		}
	}
	// list-endpoint filters: bigint/integer query params parse via
	// strconv.ParseInt, timestamptz filters via time.Parse (see the
	// SQLFilters loop in handler.go.tmpl's list section).
	for _, f := range ctrl.SQLFilters {
		switch f.PG {
		case "bigint", "integer":
			ctrl.NeedsStrconv = true
		case "timestamptz":
			ctrl.NeedsTime = true
		}
	}
	for _, ep := range ctrl.GetterEndpoints {
		for _, p := range ep.QueryParams {
			if p.Type == "date" {
				ctrl.NeedsTime = true
			}
		}
		for _, pp := range ep.PathParams {
			if pp.EnumName != "" {
				ctrl.NeedsTypes = true
			}
		}
		for _, p := range ep.QueryParams {
			if p.EnumName != "" {
				ctrl.NeedsTypes = true
			}
		}
	}
	for _, ep := range ctrl.Endpoints {
		for _, af := range ep.AutoFields {
			if afHasUUID(af) {
				ctrl.NeedsUUID = true
			}
		}
		if ep.HasFileUpload {
			ctrl.NeedsStrings = true
		}
		if ep.Type == "batch_delete" && pkKind != "string" {
			ctrl.NeedsStrconv = true
		}
	}
	ctrl.NeedsReflect = needsReflect
	ctrl.NeedsLog = needsLog
	// routes.go passes the RBAC service to every controller when RBAC is on, so the
	// constructor takes it even if no endpoint of this model has role rules.
	ctrl.NeedsRBAC = g.Config.RBAC != nil && g.Config.RBAC.Enabled

	// import flags — mirror exactly where the handler template emits
	// sql.ErrNoRows / dtopkg.X / storagepkg.X / db.XParams references.
	for _, ep := range append(append([]*CtrlEndpoint{}, ctrl.Endpoints...), ctrl.GetterEndpoints...) {
		switch ep.Type {
		case "get", "update":
			ctrl.NeedsSQLImport = true
			ctrl.NeedsDBImport = true
		case "list", "batch_delete":
			ctrl.NeedsDBImport = true
		case "delete":
			ctrl.NeedsDBImport = true
			if ep.FetchParams != "" {
				ctrl.NeedsSQLImport = true
			}
		case "create":
			if ep.RefetchParams != "" {
				ctrl.NeedsDBImport = true
			}
		}
		if ep.DTOName != "" {
			ctrl.NeedsDTOImport = true
		}
		if ep.HasFileUpload {
			ctrl.NeedsStorageImport = true
		}
	}
	return ctrl
}

func afHasUUID(af modules.AutoField) bool {
	return af.Generator == "uuid"
}

// upperFirst upper-cases the first letter of a single lowercase word
// (endpoint verbs like "create", provider names). It replaces the
// deprecated strings.Title for these single-word inputs.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func anyAutoFieldContext(afs []modules.AutoField) bool {
	for _, af := range afs {
		if af.Source == "context" {
			return true
		}
	}
	return false
}

func anyParamSource(params []CtrlParam, source string) bool {
	for _, p := range params {
		if p.Source == source {
			return true
		}
	}
	return false
}

func idExprOf(params []CtrlParam) string {
	for _, p := range params {
		if p.Source == "path" {
			return p.VarName
		}
	}
	return "id"
}

func fieldOnModel(m *modules.Model, name string) *coercion.Field {
	for _, f := range m.ResolvedFields {
		if strings.EqualFold(f.Name, name) {
			return f
		}
	}
	return nil
}

// getterCustomData — GetterController.custom_data (same CustomData shape
// as CRUD ops). Declared on the module so the YAML shape is loadable.
func getterCustomData(gCtrl *modules.GetterController) []modules.CustomData {
	if gCtrl == nil {
		return nil
	}
	return gCtrl.CustomData
}

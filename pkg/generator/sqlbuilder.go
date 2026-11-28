package generator

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// SQLColumn is one column in schema.sql + one entry in select lists.
type SQLColumn struct {
	Column          string // real DB column name
	ColumnQ         string // quoted if reserved
	GoName          string // model field name
	Param           string // sqlc param name (PascalCase of column)
	SQLType         string
	PK              bool
	AutoInc         bool
	NotNull         bool
	Unique          bool
	Index           bool
	Default         string // SQL literal ("" = none)
	Enum            bool
	RefTable        string // FK target table ("" = none)
	RefOnDel        string
	Hidden          bool // json:"-"
	JSON            string
	Kind            coercion.Kind
	EnumGo          string
	GoBase          string
	Nullable        bool
	AutoIncIdentity bool // GENERATED ALWAYS AS IDENTITY
	NeedsComma      bool // not last, or timestamps/soft-delete follow
}

// SQLFilter is one optional WHERE condition (sqlc.narg).
// Go is the sqlc params-struct field name (the MODEL field name — the
// sqlc.yaml rename map makes sqlc agree), PG the param's Postgres type —
// exactly the keys build_sqlc_list_params in handler.go.tmpl reads.
type SQLFilter struct {
	Arg   string // e.g. "status", "published_at_from"
	Go    string // e.g. "Status", "PublishedAtFrom", "Search"
	Param string // sqlc_param(arg) — informational
	PG    string // text | bigint | boolean | timestamptz
	Cond  string // full wrapped SQL condition
}

// SortColumn is one dynamic sort key.
type SortColumn struct {
	Name string
	Q    string
}

// SetPair is one `col = expr` in an UPDATE.
type SetPair struct {
	Col string // quoted column
	Val string // sqlc.arg/narg expression
}

// DTOQuery is one INSERT/UPDATE query per DTO. sqlc's <Name>Params struct
// IS the DTO (the alias in dto.go.tmpl).
type DTOQuery struct {
	DTO          string // dto name (CreatePostRequest)
	Name         string // query name (CreatePost)
	Kind         string // create | update
	Partial      bool
	Cols         []string // column list (quoted)
	Vals         []string // value expressions
	Sets         []SetPair
	Checks       []string // generated Go validation lines
	Returning    []string // RETURNING columns (nil → SelectList)
	ReturningCSV string
}

// Projection is one named SELECT (Detail / Summary / WithX).
type Projection struct {
	Suffix      string
	Kind        string // get | list
	Select      string // full SELECT body (columns + preload subqueries)
	Names       string
	Relations   []string
	WhereClause string // "" → default
}

// ResponseField is one field of an endpoint response struct.
type ResponseField struct {
	Name           string
	Type           string
	JSONName       string
	FromField      string // row field to read
	OmitEmpty      bool
	IsTimeField    bool
	OriginalType   string
	Kind           string
	NeedsUnmarshal bool // json_raw: comes as json.RawMessage
	Ptr            bool // unmarshal into value then take address
}

// ResponseRelation is one preloaded relation on a response.
type ResponseRelation struct {
	Name           string
	RelType        string // list | single
	JSONName       string
	Bespoke        bool
	ResponseStruct string
	TypedFields    []ResponseField
	Nested         []ResponseRelation
	SortBy         string // "col desc" style, list relations only
	Limit          int    // 0 = default 20
}

// BespokeStruct is a unique typed relation struct (rendered once per file).
type BespokeStruct struct {
	Name    string
	RelName string
	Fields  []ResponseField
	Nested  []ResponseRelation
}

// EndpointResponse is one endpoint's response struct + converter.
type EndpointResponse struct {
	Struct            string
	Converter         string
	ConverterListName string // "" = no list converter
	RowType           string // e.g. db.GetPostDetailRow
	Fields            []ResponseField
	Relations         []ResponseRelation
	HasTime           bool
	NeedsJSON         bool // any unmarshal / RawMessage passthrough
}

// SQLModelContext is the full per-model SQL + response context. This is
// what the four translated templates receive.
type SQLModelContext struct {
	*modelContext
	Config *config.Config

	// table
	TableName string
	TableQ    string

	// columns
	SQLColumns          []SQLColumn
	SelectList          string
	DefaultOrder        string
	DefaultOrderIndexed bool
	PKSQL               string // bigint | uuid | text
	PKGo                string

	// flags
	AddCreatedAt      bool
	AddUpdatedAt      bool
	SoftDeleteEnabled bool
	HasCreateDTO      bool
	HasUpdateDTO      bool

	// ownership
	OwnerField string // "" = none
	OwnerCol   string
	OwnSQL     string // the full AND (...) clause ("" = none)
	UIDSQL     string // text | bigint

	// query fragments (precomputed — replaces the Jinja macros)
	LiveSQL         string // " AND deleted_at IS NULL" or ""
	ListWhereSQL    string
	ListOrderSQL    string
	ListOrderLatest string

	SQLFilters  []SQLFilter
	SortColumns []SortColumn

	InsertColumns []SQLColumn // non-auto-increment
	UpdateColumns []SQLColumn

	DTOQueries  []DTOQuery
	Projections []Projection

	// endpoint responses (one per enabled op with a response block)
	EndpointResponses []EndpointResponse
	BespokeStructs    []BespokeStruct
	HasAnyTimeField   bool
	NeedsJSONImport   bool

	// import paths (mirror config.paths.*)
	DBImportPath    string // e.g. github.com/x/y/internal/db
	TypesImportPath string // e.g. github.com/x/y/internal/types

	// multipart envelopes for DTOs with file_fields (kind: file)
	FormDTOs    []FormDTO
	HasFormDTOs bool

	// m2m join tables (schema template)
	JoinTables []JoinTableDef

	// controller endpoints + sqlc wiring (nil when the model's
	// controller block is disabled). handler.go.tmpl reads {{ .Ctrl }}.
	Ctrl *ctrlContext

	// web dashboard handler context (nil when the model has no
	// web_dashboard). web_handler.go.tmpl reads {{ .Dash }}.
	Dash *dashHandler

	// config-level resolved info the handler template needs:
	// {{ .Paths.RBAC }}, {{ .UserIDType.LocalsCall }}, ...
	Paths      PathsInfo
	UserIDType UserIDTypeInfo
}

// dbImportPath mirrors config.paths.db — where the sqlc-generated package
// lives. Honors share: when db is shared with a separate module it points
// there; otherwise {module}/internal/db.
func (g *Generator) dbImportPath() string {
	mod := g.Config.Project.Module
	if sh := g.Config.Share; sh != nil && sh.Enabled && sh.Module != "" {
		for _, l := range sh.Layers {
			if l == "db" {
				return sh.Module + "/db"
			}
		}
	}
	return mod + "/internal/db"
}

// typesImportPath mirrors config.paths.types.
func (g *Generator) typesImportPath() string {
	mod := g.Config.Project.Module
	if sh := g.Config.Share; sh != nil && sh.Enabled && sh.Module != "" {
		for _, l := range sh.Layers {
			if l == "types" {
				return sh.Module + "/types"
			}
		}
	}
	return mod + "/internal/types"
}

// ──────────────────────────────────────────────────────────────────────
// build — the port of _build_sql
// ──────────────────────────────────────────────────────────────────────

var skipHintRe = regexp.MustCompile(`(?i)(description|content|body|bio|about|summary|note|comment|url|image|photo|avatar|path|token|address|password)`)

func (g *Generator) buildSQL(mc *modelContext) *SQLModelContext {
	m := mc.Model
	ctx := &SQLModelContext{modelContext: mc, Config: g.Config}

	tableName := m.TableName
	if tableName == "" {
		tableName = snakeCase(m.Name) + "s"
	}
	ctx.TableName = tableName
	ctx.TableQ = coercion.QuoteIdent(ctx.TableName)
	ctx.Paths = g.resolvePaths()
	ctx.UserIDType = g.resolveUserIDType()

	soft := softDeleteEnabled(m)
	ctx.SoftDeleteEnabled = soft
	ctx.AddCreatedAt = m.Timestamps && !hasFieldNamed(m, "CreatedAt")
	ctx.AddUpdatedAt = m.Timestamps && !hasFieldNamed(m, "UpdatedAt")

	// ownership
	ctx.OwnerField = findOwnerField(g.Config, m)
	if ctx.OwnerField != "" {
		ctx.OwnerCol = coercion.QuoteIdent(snakeCase(ctx.OwnerField))
	}
	ctx.UIDSQL = g.userPKSQLType() // bigint | text | uuid
	if ctx.OwnerField != "" {
		ctx.OwnSQL = fmt.Sprintf(" AND (sqlc.narg('owner_id')::%s IS NULL OR %s = sqlc.narg('owner_id')::%s)",
			ctx.UIDSQL, ctx.OwnerCol, ctx.UIDSQL)
	}
	if soft {
		ctx.LiveSQL = " AND deleted_at IS NULL"
	}

	// FK map from belongs_to relations
	fks := map[string][2]string{} // column -> {table, on_delete}
	for _, rel := range m.Relations {
		if rel.Type == "belongs_to" {
			if p := g.findModel(rel.Model); p != nil {
				fkCol := snakeCase(rel.ForeignKey)
				if fkCol == "" {
					fkCol = snakeCase(rel.Model + "ID")
				}
				fks[fkCol] = [2]string{p.TableName, rel.OnDelete}
			}
		}
	}
	// child FKs (parent has_many/has_one → this table) get indexes
	childFKs := map[string]bool{}
	for _, pm := range g.Config.Models {
		for _, pr := range pm.Relations {
			if pr.Type == "has_many" || pr.Type == "has_one" {
				if pr.Model == m.Name {
					fk := snakeCase(pr.ForeignKey)
					if fk == "" {
						fk = snakeCase(pm.Name + "ID")
					}
					childFKs[fk] = true
				}
			}
		}
	}

	// columns
	hasExtra := ctx.AddCreatedAt || ctx.AddUpdatedAt || soft
	for i, f := range m.ResolvedFields {
		col := SQLColumn{
			Column:   columnName(f),
			GoName:   f.Name,
			SQLType:  sqlTypeOf(f),
			PK:       f.Primary,
			NotNull:  f.Primary || f.NotNull || !strings.HasPrefix(f.Type, "*"),
			Unique:   f.Unique,
			Index:    f.Index,
			Hidden:   f.JSON == "-",
			JSON:     f.JSON,
			Kind:     f.Kind,
			EnumGo:   f.EnumName,
			GoBase:   strings.TrimPrefix(f.Type, "*"),
			Nullable: strings.HasPrefix(f.Type, "*"),
		}
		col.ColumnQ = coercion.QuoteIdent(col.Column)
		col.Param = toGoFieldName(col.Column)
		col.AutoInc = f.Primary && f.YAMLType != "string" && f.AutoIncrement
		col.AutoIncIdentity = col.AutoInc
		if f.Kind == coercion.KindEnum {
			col.Enum = true
			if col.SQLType == "" {
				col.SQLType = snakeCase(f.EnumName)
			}
		}
		// ALWAYS run through sqlDefaultLiteral (the port of
		// _sql_default): bool/int pass through, bare strings get
		// quoted ('draft'), 'already quoted' and SQL function calls
		// pass through verbatim.
		if d := sqlDefaultLiteral(f.Default); d != "" {
			col.Default = d
		}
		if ref, ok := fks[col.Column]; ok {
			col.RefTable, col.RefOnDel = ref[0], ref[1]
			col.Index = true
		}
		if childFKs[col.Column] {
			col.Index = true
		}
		col.NeedsComma = i < len(m.ResolvedFields)-1 || hasExtra
		ctx.SQLColumns = append(ctx.SQLColumns, col)
	}

	// pk
	pkSQL := "bigint"
	for _, c := range ctx.SQLColumns {
		if c.PK {
			// sql_type comes straight from the YAML (`uuid`, `BIGSERIAL`, ...)
			// so compare case-insensitively.
			switch strings.ToUpper(strings.TrimSpace(c.SQLType)) {
			case "BIGINT", "INTEGER", "INT", "SMALLINT", "BIGSERIAL", "SERIAL":
				pkSQL = "bigint"
			case "UUID":
				pkSQL = "uuid"
			default:
				pkSQL = "text"
			}
		}
	}
	ctx.PKSQL = pkSQL
	ctx.PKGo = "int64"
	if pkSQL != "bigint" {
		ctx.PKGo = "string"
	}

	// select list + default order
	names := []string{}
	for _, c := range ctx.SQLColumns {
		names = append(names, c.ColumnQ)
	}
	if ctx.AddCreatedAt {
		names = append(names, "created_at")
	}
	if ctx.AddUpdatedAt {
		names = append(names, "updated_at")
	}
	if soft {
		names = append(names, "deleted_at")
	}
	ctx.SelectList = strings.Join(names, ", ")
	ctx.DefaultOrder = "id DESC"
	if ctx.AddCreatedAt {
		ctx.DefaultOrder = "created_at DESC, id DESC"
	}
	ctx.DefaultOrderIndexed = strings.HasPrefix(ctx.DefaultOrder, "created_at")

	// insert/update columns
	for _, c := range ctx.SQLColumns {
		if !c.AutoInc {
			ctx.InsertColumns = append(ctx.InsertColumns, c)
		}
		if !c.PK {
			ctx.UpdateColumns = append(ctx.UpdateColumns, c)
		}
	}

	// filters + sorts (exact _pick_filters/_pick_sorts port)
	ctx.SQLFilters = g.buildFilters(m, fks, ctx)
	ctx.SortColumns = g.pickSorts(m, ctx.SQLColumns)

	// list fragments (the Jinja macros, precomputed)
	ctx.ListWhereSQL = listWhere(ctx)
	ctx.ListOrderSQL = listOrder(ctx.SortColumns)
	ctx.ListOrderLatest = fmt.Sprintf("ORDER BY %s\nLIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer", ctx.DefaultOrder)

	// dto queries
	ctx.DTOQueries = g.buildDTOQueries(m, ctx)
	ctx.HasCreateDTO = anyKind(ctx.DTOQueries, "create")
	ctx.HasUpdateDTO = anyKind(ctx.DTOQueries, "update")

	// NOTE: projections + endpoint responses are NOT built here — they
	// need the controller endpoint list. generateModel calls
	// buildControllerContext → buildProjections → buildEndpointResponses
	// in that order after this function returns.

	return ctx
}

func softDeleteEnabled(m *modules.Model) bool {
	switch sd := m.SoftDelete.(type) {
	case bool:
		return sd
	case map[string]any:
		if v, ok := sd["enabled"].(bool); ok {
			return v
		}
	}
	return false
}

func hasFieldNamed(m *modules.Model, name string) bool {
	for _, f := range m.ResolvedFields {
		if strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

func findOwnerField(cfg *config.Config, m *modules.Model) string {
	if m.Name == cfg.Project.UserModelName {
		return "ID"
	}
	for _, rel := range m.Relations {
		if rel.Type == "belongs_to" && rel.Model == cfg.Project.UserModelName {
			fk := rel.ForeignKey
			if fk == "" {
				fk = rel.Model + "ID"
			}
			return fk
		}
	}
	for _, f := range m.ResolvedFields {
		if strings.EqualFold(f.Name, "UserID") || strings.EqualFold(f.JSON, "user_id") {
			return f.Name
		}
	}
	return ""
}

func (g *Generator) findModel(name string) *modules.Model {
	for i := range g.Config.Models {
		if g.Config.Models[i].Name == name {
			return &g.Config.Models[i]
		}
	}
	return nil
}

// buildFilters ports the _pick_filters + filter-emission half of _build_sql:
// explicit `filters:` win (capped at 5, "search" handled separately);
// otherwise rank FKs(0) enums(1) bools(2) times(3) numerics(4) Email(5)
// arrays(6) strings(7). Every condition is wrapped in the narg-IS-NULL
// guard so each filter is optional. Time fields split into _from/_to;
// a free slot + created_at adds the created_from/created_to range.
func (g *Generator) buildFilters(m *modules.Model, fks map[string][2]string, ctx *SQLModelContext) []SQLFilter {
	fl := []SQLFilter{}
	add := func(arg, goName, pg, inner string) {
		fl = append(fl, SQLFilter{
			Arg:   arg,
			Go:    goName,
			Param: toGoFieldName(arg),
			PG:    pg,
			Cond:  fmt.Sprintf("(sqlc.narg('%s')::%s IS NULL OR %s)", arg, pg, inner),
		})
	}

	// candidate pool: non-sensitive, non-hidden fields
	type cand struct {
		f        *coercion.Field
		snake    string
		score    int
		hasScore bool
	}
	byKey := map[string]*coercion.Field{}
	var pool []cand
	for _, f := range m.ResolvedFields {
		if isSensitiveName(f.Name) || f.JSON == "-" {
			continue
		}
		n := snakeCase(f.Name)
		byKey[n] = f
		byKey[strings.ToLower(f.Name)] = f
		pool = append(pool, cand{f: f, snake: n})
	}

	var picked []*coercion.Field
	if len(m.Filters) > 0 {
		seen := map[*coercion.Field]bool{}
		for _, want := range m.Filters {
			if want == "search" {
				continue
			}
			if f := byKey[snakeCase(want)]; f != nil && !seen[f] {
				picked = append(picked, f)
				seen[f] = true
			} else if f := byKey[strings.ToLower(want)]; f != nil && !seen[f] {
				picked = append(picked, f)
				seen[f] = true
			}
			if len(picked) >= 5 {
				break
			}
		}
	} else {
		owner := ""
		if ctx.OwnerField != "" {
			owner = snakeCase(ctx.OwnerField)
		}
		for i := range pool {
			c := &pool[i]
			n := c.snake
			f := c.f
			if n == "id" || skipHintRe.MatchString(n) {
				continue
			}
			if owner != "" && n == owner {
				continue // already enforced by the owner_id parameter
			}
			switch {
			case fks[n] != [2]string{}:
				c.score, c.hasScore = 0, true
			case f.Kind == coercion.KindEnum:
				c.score, c.hasScore = 1, true
			case f.Type == "bool":
				c.score, c.hasScore = 2, true
			case f.YAMLType == "time.Time" || f.YAMLType == "*time.Time":
				if n != "created_at" && n != "updated_at" {
					c.score, c.hasScore = 3, true
				}
			case f.Type == "int" || f.Type == "int64" || f.Type == "*int" || f.Type == "*int64" || f.Type == "uint" || f.Type == "float64":
				c.score, c.hasScore = 4, true
			case f.Name == "Email":
				c.score, c.hasScore = 5, true
			case f.Kind == coercion.KindArray:
				c.score, c.hasScore = 6, true
			case f.Type == "string" || f.Type == "*string":
				c.score, c.hasScore = 7, true
			}
		}
		// stable sort by (score, index)
		ranked := []cand{}
		for i := range pool {
			if pool[i].hasScore {
				ranked = append(ranked, pool[i])
			}
		}
		for i := 0; i < len(ranked); i++ {
			for j := i + 1; j < len(ranked); j++ {
				if ranked[j].score < ranked[i].score {
					ranked[i], ranked[j] = ranked[j], ranked[i]
				}
			}
		}
		for _, r := range ranked {
			if len(picked) >= 5 {
				break
			}
			picked = append(picked, r.f)
		}
	}

	for _, f := range picked {
		n := f.Name
		c := snakeCase(f.Name)
		q := coercion.QuoteIdent(c)
		isTime := f.YAMLType == "time.Time" || f.YAMLType == "*time.Time"
		switch {
		case isTime:
			add(c+"_from", n+"From", "timestamptz", fmt.Sprintf("%s >= sqlc.narg('%s_from')::timestamptz", q, c))
			add(c+"_to", n+"To", "timestamptz", fmt.Sprintf("%s <= sqlc.narg('%s_to')::timestamptz", q, c))
		case f.Kind == coercion.KindArray:
			pg := "text"
			if strings.Contains(f.Type, "Int") {
				pg = "bigint"
			}
			add(c, n, pg, fmt.Sprintf("sqlc.narg('%s')::%s = ANY(%s)", c, pg, q))
		case f.Type == "bool":
			add(c, n, "boolean", fmt.Sprintf("%s = sqlc.narg('%s')::boolean", q, c))
		case f.Type == "int" || f.Type == "int64" || f.Type == "*int" || f.Type == "*int64" || f.Type == "uint" || f.Type == "float64":
			add(c, n, "bigint", fmt.Sprintf("%s = sqlc.narg('%s')::bigint", q, c))
		case f.Kind == coercion.KindEnum:
			add(c, n, "text", fmt.Sprintf("%s::text = sqlc.narg('%s')::text", q, c))
		case f.Name == "Email":
			add(c, n, "text", fmt.Sprintf("LOWER(%s) = LOWER(sqlc.narg('%s')::text)", q, c))
		default:
			add(c, n, "text", fmt.Sprintf("%s = sqlc.narg('%s')::text", q, c))
		}
	}

	// search — extra, never one of the 5
	if len(m.SearchFields) > 0 {
		likes := []string{}
		for _, s := range m.SearchFields {
			likes = append(likes, fmt.Sprintf("%s::text ILIKE '%%' || sqlc.narg('search')::text || '%%'", coercion.QuoteIdent(snakeCase(s))))
		}
		add("search", "Search", "text", "("+strings.Join(likes, " OR ")+")")
	}

	// created range only when a slot is free
	if len(picked) < 5 && ctx.AddCreatedAt {
		add("created_from", "CreatedFrom", "timestamptz", "created_at >= sqlc.narg('created_from')::timestamptz")
		add("created_to", "CreatedTo", "timestamptz", "created_at <= sqlc.narg('created_to')::timestamptz")
	}
	return fl
}

// pickSorts ports _pick_sorts: explicit sort_by wins (capped at 5); else
// stamps first, then ranked names/titles/numerics/enums.
func (g *Generator) pickSorts(m *modules.Model, cols []SQLColumn) []SortColumn {
	ok := map[string]bool{}
	for _, c := range cols {
		if c.SQLType != "JSONB" && !strings.HasSuffix(c.SQLType, "[]") && !c.PK {
			ok[c.Column] = true
		}
	}
	stamps := []string{}
	if hasFlag(m, "created_at") {
		stamps = append(stamps, "created_at")
	}
	if hasFlag(m, "updated_at") {
		stamps = append(stamps, "updated_at")
	}
	valid := map[string]bool{}
	for k := range ok {
		valid[k] = true
	}
	for _, s := range stamps {
		valid[s] = true
	}
	// explicit list wins
	var out []SortColumn
	seen := map[string]bool{}
	for _, s := range m.SortBy {
		n := snakeCase(s)
		if valid[n] && !seen[n] && len(out) < 5 {
			out = append(out, SortColumn{Name: n, Q: coercion.QuoteIdent(n)})
			seen[n] = true
		}
	}
	if len(out) > 0 {
		return out
	}
	// ranked fallback: stamps + (timestamps 1, name-ish 2, numeric 3, enum 4)
	type ranked struct {
		score int
		name  string
	}
	var rankedList []ranked
	for _, c := range cols {
		n := c.Column
		if !ok[n] {
			continue
		}
		if c.RefTable != "" || strings.HasSuffix(n, "_id") || skipHintRe.MatchString(n) {
			continue
		}
		switch {
		case c.SQLType == "TIMESTAMPTZ":
			rankedList = append(rankedList, ranked{1, n})
		case n == "name" || n == "title" || n == "slug" || n == "username" || n == "email":
			rankedList = append(rankedList, ranked{2, n})
		case c.SQLType == "BIGINT" || c.SQLType == "INTEGER" || c.SQLType == "DOUBLE PRECISION":
			rankedList = append(rankedList, ranked{3, n})
		case c.Enum:
			rankedList = append(rankedList, ranked{4, n})
		}
	}
	for i := 0; i < len(rankedList); i++ {
		for j := i + 1; j < len(rankedList); j++ {
			if rankedList[j].score < rankedList[i].score {
				rankedList[i], rankedList[j] = rankedList[j], rankedList[i]
			}
		}
	}
	names := append([]string{}, stamps...)
	for _, r := range rankedList {
		names = append(names, r.name)
	}
	for _, n := range names {
		if len(out) >= 5 {
			break
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, SortColumn{Name: n, Q: coercion.QuoteIdent(n)})
	}
	return out
}

// hasFlag — the model carries the timestamp column (declared or auto).
func hasFlag(m *modules.Model, col string) bool {
	if !m.Timestamps {
		return false
	}
	for _, f := range m.ResolvedFields {
		if strings.EqualFold(f.Name, strings.ReplaceAll(col, "_at", "At")) {
			return false // declared explicitly → it's a real column in cols
		}
	}
	return true
}

func listWhere(ctx *SQLModelContext) string {
	parts := []string{"WHERE true"}
	if ctx.SoftDeleteEnabled {
		parts = append(parts, "  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)")
	}
	if ctx.OwnerField != "" {
		parts = append(parts, fmt.Sprintf("  AND (sqlc.narg('owner_id')::%s IS NULL OR %s = sqlc.narg('owner_id')::%s)",
			ctx.UIDSQL, ctx.OwnerCol, ctx.UIDSQL))
	}
	for _, f := range ctx.SQLFilters {
		parts = append(parts, "  AND "+f.Cond)
	}
	return strings.Join(parts, "\n")
}

func listOrder(sorts []SortColumn) string {
	var b strings.Builder
	b.WriteString("ORDER BY\n")
	for _, c := range sorts {
		b.WriteString(fmt.Sprintf("  CASE WHEN sqlc.arg('sort_by')::text = '%s' AND sqlc.arg('sort_dir')::text = 'asc'  THEN %s END ASC,\n", c.Name, c.Q))
		b.WriteString(fmt.Sprintf("  CASE WHEN sqlc.arg('sort_by')::text = '%s' AND sqlc.arg('sort_dir')::text = 'desc' THEN %s END DESC,\n", c.Name, c.Q))
	}
	b.WriteString("  id DESC\nLIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer")
	return b.String()
}

func anyKind(qs []DTOQuery, kind string) bool {
	for _, q := range qs {
		if q.Kind == kind {
			return true
		}
	}
	return false
}

// ──────────────────────────────────────────────────────────────────────
// buildDTOQueries — one INSERT/UPDATE per DTO (+ validation checks)
// ──────────────────────────────────────────────────────────────────────

func (g *Generator) buildDTOQueries(m *modules.Model, ctx *SQLModelContext) []DTOQuery {
	var out []DTOQuery
	byParam := map[string]*SQLColumn{}
	for i := range ctx.SQLColumns {
		byParam[ctx.SQLColumns[i].GoName] = &ctx.SQLColumns[i]
	}
	fieldByName := func(n string) *coercion.Field {
		for _, f := range m.ResolvedFields {
			if strings.EqualFold(f.Name, n) {
				return f
			}
		}
		return nil
	}
	for _, d := range m.DTOs {
		if !d.Enabled {
			continue
		}
		kind := d.Type
		if kind == "" {
			kind = "create"
		}
		partial := kind == "update" && d.Partial
		q := DTOQuery{
			DTO:     d.Name,
			Name:    strings.TrimSuffix(d.Name, "Request"),
			Kind:    kind,
			Partial: partial,
		}
		// select columns for this DTO: model fields in dto.fields that map
		// to columns (skip file fields — no column).
		var sel []SQLColumn
		fileCol := map[string]bool{} // columns fed by a multipart upload
		for _, fname := range d.Fields {
			if ft, isFile := d.FileFields[fname]; isFile && ft == "file" {
				// The column exists (it stores the uploaded file's URL). It is
				// an optional parameter: the handler sets it only when a file
				// was uploaded; otherwise the column default (create) or the
				// current value (update) is kept.
				if f := fieldByName(fname); f != nil {
					if c := byParam[f.Name]; c != nil && !c.AutoInc {
						sel = append(sel, *c)
						fileCol[c.Column] = true
					}
				}
				continue
			}
			f := fieldByName(fname)
			if f == nil {
				continue
			}
			if c := byParam[f.Name]; c != nil && !c.AutoInc {
				sel = append(sel, *c)
			}
			// validation checks (r.<Param> references)
			if f.Validate != "" {
				q.Checks = append(q.Checks, fieldChecks(f, "r."+byParamOr(byParam, f.Name), isPtrCol(f, partial), partial)...)
			}
		}
		// create: append owner column if not already included
		if kind == "create" && ctx.OwnerField != "" {
			if oc := byParam[ctx.OwnerField]; oc != nil && !oc.PK && !containsCol(sel, oc.Column) {
				sel = append(sel, *oc)
			}
		}
		for _, c := range sel {
			q.Cols = append(q.Cols, c.ColumnQ)
			if fileCol[c.Column] {
				if kind == "create" {
					switch {
					case c.Default != "":
						q.Vals = append(q.Vals, fmt.Sprintf("COALESCE(sqlc.narg('%s')::%s, %s)", c.Column, castType(&c), c.Default))
					case c.Nullable || !c.NotNull:
						q.Vals = append(q.Vals, fmt.Sprintf("sqlc.narg('%s')", c.Column))
					default:
						q.Vals = append(q.Vals, fmt.Sprintf("COALESCE(sqlc.narg('%s')::%s, '')", c.Column, castType(&c)))
					}
				} else {
					q.Vals = append(q.Vals, fmt.Sprintf("COALESCE(sqlc.narg('%s'), %s)", c.Column, c.ColumnQ))
				}
			} else if kind == "create" {
				q.Vals = append(q.Vals, fmt.Sprintf("sqlc.arg('%s')", c.Column))
			} else if partial {
				q.Vals = append(q.Vals, fmt.Sprintf("COALESCE(sqlc.narg('%s'), %s)", c.Column, c.ColumnQ))
			} else {
				q.Vals = append(q.Vals, fmt.Sprintf("sqlc.arg('%s')", c.Column))
			}
			if kind == "update" {
				q.Sets = append(q.Sets, SetPair{Col: c.ColumnQ, Val: q.Vals[len(q.Vals)-1]})
			}
		}
		out = append(out, q)
	}
	return out
}

func byParamOr(byParam map[string]*SQLColumn, goName string) string {
	if c, ok := byParam[goName]; ok && c.Param != "" {
		return c.Param
	}
	return goName
}

func isPtrCol(f *coercion.Field, partial bool) bool {
	if f.Kind == coercion.KindArray {
		return false
	}
	if partial {
		return true
	}
	return strings.HasPrefix(f.Type, "*")
}

func containsCol(cols []SQLColumn, name string) bool {
	for _, c := range cols {
		if c.Column == name {
			return true
		}
	}
	return false
}

// ──────────────────────────────────────────────────────────────────────
// buildProjections — port of _build_projections (all three passes):
//   1. one projection per distinct (columns, relations, get|list, where)
//      across the controller's endpoints;
//   2. sqlc wiring per endpoint (sqlc_method / params struct / refetch /
//      fetch / row_type);
//   3. DTO INSERT/UPDATE RETURNING (PK when re-fetched, response columns
//      otherwise).
// ──────────────────────────────────────────────────────────────────────

func (g *Generator) buildProjections(ctx *SQLModelContext, eps []*CtrlEndpoint) {
	m := ctx.Model
	ordered := ctx.columnOrder()
	colQ := map[string]string{}    // column → quoted
	colByGo := map[string]string{} // model field name → column
	pgType := map[string]string{}  // column → lowercased pg type
	for _, c := range ctx.SQLColumns {
		colQ[c.Column] = c.ColumnQ
		colByGo[c.GoName] = c.Column
		pgType[c.Column] = strings.ToLower(c.SQLType)
	}
	// columnOrder() also emits the auto-managed timestamp columns, which
	// are not in ctx.SQLColumns. Register them here, otherwise their
	// quoted name is "" and the SELECT list gets blank ", ," entries.
	for _, auto := range ctx.columnOrder() {
		if _, ok := colQ[auto]; !ok {
			colQ[auto] = coercion.QuoteIdent(auto)
			pgType[auto] = "timestamptz"
		}
	}
	dtoToQuery := map[string]string{}
	for _, q := range ctx.DTOQueries {
		dtoToQuery[q.DTO] = q.Name
	}

	type projKey struct{ names, kind, rels, where string }
	projs := map[projKey]*Projection{}
	taken := map[string]bool{} // kind+":"+label

	// ── pass 1: dedupe projections ──
	for _, ep := range eps {
		resp := ep.Response
		if resp == nil || !resp.Enabled {
			continue
		}
		hasRels := len(resp.Relations) > 0
		if (ep.Type == "create" || ep.Type == "update") && !hasRels {
			continue // no relations → the RETURNING row is the projection
		}
		switch ep.Type {
		case "get", "list", "custom_getter", "create", "update":
		default:
			continue
		}
		// source fields → ordered columns
		set := map[string]bool{}
		for _, sf := range resp.SourceFields {
			col := colByGo[sf]
			if col == "" && colQ[sf] != "" {
				col = sf
			}
			if col == "" {
				for _, o := range ordered {
					if o == sf || o == snakeCase(sf) {
						col = o
						break
					}
				}
			}
			if col != "" {
				set[col] = true
			}
		}
		if len(set) == 0 {
			continue
		}
		// relation FK columns must be selected for the join
		for _, r := range resp.Relations {
			if fk := ctx.relationFK(r.Name); fk != "" {
				set[fk] = true
			}
		}
		names := []string{}
		for _, o := range ordered {
			if set[o] {
				names = append(names, o)
			}
		}

		kind := "get"
		if ep.Type == "list" || (ep.Type == "custom_getter" && !ep.Unique) {
			kind = "list"
		}

		// custom-getter WHERE clause from path params
		where := ""
		if len(ep.PathParams) > 0 && ep.Type == "custom_getter" {
			pp := []string{}
			for _, p := range ep.PathParams {
				// field names may arrive as Go names (AuthorID),
				// column names (author_id), or anything snake_case
				// — m.yaml documents "Go field name OR snake_case
				// both work". Resolve to a real column first so
				// the cast uses the column's type (::bigint, not
				// ::text, which Postgres would reject).
				col := colByGo[p.FieldName]
				if col == "" {
					if colQ[p.FieldName] != "" {
						col = p.FieldName
					} else {
						col = snakeCase(p.FieldName)
					}
				}
				if colQ[col] != "" {
					t := pgType[col]
					if t == "" {
						t = "text"
					}
					pp = append(pp, fmt.Sprintf("%s = sqlc.arg('%s')::%s", colQ[col], col, t))
				} else {
					c := snakeCase(p.FieldName)
					pp = append(pp, fmt.Sprintf("%s = sqlc.arg('%s')::text", coercion.QuoteIdent(c), c))
				}
			}
			ppWhere := strings.Join(pp, " AND ")
			if kind == "get" {
				where = "WHERE " + ppWhere + ctx.LiveSQL + ctx.OwnSQL
			} else {
				extras := []string{}
				if ctx.SoftDeleteEnabled {
					extras = append(extras, "(sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)")
				}
				if ctx.OwnerField != "" {
					// OwnSQL carries a leading " AND " (it is
					// appended bare to the base queries);
					// strip it — the join adds its own AND.
					extras = append(extras, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ctx.OwnSQL), "AND")))
				}
				for _, f := range ctx.SQLFilters {
					extras = append(extras, f.Cond)
				}
				if len(extras) > 0 {
					where = "WHERE " + ppWhere + " AND " + strings.Join(extras, " AND ")
				} else {
					where = "WHERE " + ppWhere
				}
			}
		}

		key := projKey{strings.Join(names, ","), kind, relsKey(resp.Relations), where}
		if _, ok := projs[key]; !ok {
			label := ""
			switch ep.Type {
			case "custom_getter":
				label = ep.GetterName
			case "create":
				label = "ForCreate"
			case "update":
				label = "ForUpdate"
			case "get":
				label = "Detail"
			case "list":
				label = "Summary"
			}
			if len(resp.Relations) > 0 {
				for _, r := range resp.Relations {
					label += "With" + r.Name
				}
			}
			base := label
			for n := 2; taken[kind+":"+label]; n++ {
				label = fmt.Sprintf("%s%d", base, n)
			}
			taken[kind+":"+label] = true

			sel := []string{}
			for _, n := range names {
				q := colQ[n]
				if q == "" {
					q = coercion.QuoteIdent(n) // never emit an empty select item
				}
				sel = append(sel, q)
			}
			sel = append(sel, g.preloadExprs(m, resp.Relations, "t", 0)...)
			ann := append([]string{}, names...)
			for _, r := range resp.Relations {
				ann = append(ann, snakeCase(r.Name))
			}
			p := &Projection{
				Suffix:      label,
				Kind:        kind,
				Names:       strings.Join(ann, ", "),
				Select:      strings.Join(sel, ",\n       "),
				Relations:   relNames(resp.Relations),
				WhereClause: where,
			}
			projs[key] = p
			ctx.Projections = append(ctx.Projections, *p)
		}
		ep.Projection = projs[key].Suffix
		ep.ProjectionKind = kind
	}

	// ── pass 2: sqlc wiring per endpoint ──
	for _, ep := range eps {
		var method, paramsStruct string
		switch {
		case ep.Projection != "" && (ep.Type == "create" || ep.Type == "update"):
			// the projection is the RE-FETCH method; the INSERT/UPDATE is the DTO query
			verb := "Get"
			if ep.ProjectionKind == "list" {
				verb = "List"
			}
			ep.RefetchMethod = verb + m.Name + ep.Projection
			ep.RefetchParams = "db." + ep.RefetchMethod + "Params"
			if qn := dtoToQuery[ep.DTOName]; qn != "" {
				method = qn
			} else if ep.Type == "update" {
				method = "Update" + m.Name
			} else {
				method = "Create" + m.Name
			}
			ep.RowType = "db." + ep.RefetchMethod + "Row"
			if ep.Type == "update" {
				ep.FetchMethod = "Get" + m.Name
				ep.FetchParams = "db.Get" + m.Name + "Params"
			}
		case ep.Projection != "": // get / list / custom_getter with a projection
			verb := "Get"
			if ep.ProjectionKind == "list" {
				verb = "List"
			}
			method = verb + m.Name + ep.Projection
			ep.RowType = "db." + method + "Row"
			// query_parameter_limit: 0 in sqlc.yaml → params struct always
			paramsStruct = "db." + method + "Params"
		case ep.Type == "create" || ep.Type == "update":
			// no relations → the DTO query row IS the response row
			if qn := dtoToQuery[ep.DTOName]; qn != "" {
				method = qn
			} else if ep.Type == "update" {
				method = "Update" + m.Name
			} else {
				method = "Create" + m.Name
			}
			ep.RowType = "db." + method + "Row"
			paramsStruct = "db." + method + "Params"
			if ep.Type == "update" {
				ep.FetchMethod = "Get" + m.Name
				ep.FetchParams = "db.Get" + m.Name + "Params"
			}
		case ep.Type == "delete":
			if ep.HardDelete {
				method = "HardDelete" + m.Name
			} else {
				method = "Delete" + m.Name
			}
			paramsStruct = "db." + method + "Params"
			if ep.Ownership.Verify == "field" {
				ep.FetchMethod = "Get" + m.Name
				ep.FetchParams = "db.Get" + m.Name + "Params"
			}
		case ep.Type == "batch_delete":
			if ep.HardDelete {
				method = "HardDeleteMultiple" + m.Name
			} else {
				method = "DeleteMultiple" + m.Name
			}
			paramsStruct = "db." + method + "Params"
		case ep.Type == "list" || ep.Type == "custom_getter":
			// no response block → the base List query
			method = "List" + m.Name
			ep.RowType = "db.List" + m.Name + "Row"
			paramsStruct = "db.List" + m.Name + "Params"
		default: // get without a response block → plain full-row GET
			method = "Get" + m.Name
			ep.RowType = "db.Get" + m.Name + "Row"
			paramsStruct = "db.Get" + m.Name + "Params"
		}
		ep.SQLCMethod = method
		ep.SQLCParams = paramsStruct
		if ep.Response != nil && ep.Response.Enabled && ep.RowType != "" {
			ep.Response.RowType = ep.RowType
		}
	}

	// ── pass 3: DTO RETURNING ──
	goToCol := map[string]string{}
	for _, c := range ctx.SQLColumns {
		goToCol[c.GoName] = c.ColumnQ
	}
	if ctx.AddCreatedAt {
		goToCol["CreatedAt"] = coercion.QuoteIdent("created_at")
	}
	if ctx.AddUpdatedAt {
		goToCol["UpdatedAt"] = coercion.QuoteIdent("updated_at")
	}
	if ctx.SoftDeleteEnabled {
		goToCol["DeletedAt"] = coercion.QuoteIdent("deleted_at")
	}
	pkCol := coercion.QuoteIdent(pkColumnName(ctx))
	for _, ep := range eps {
		if ep.Type != "create" && ep.Type != "update" {
			continue
		}
		if ep.Response == nil || !ep.Response.Enabled {
			continue
		}
		var dq *DTOQuery
		for i := range ctx.DTOQueries {
			if ctx.DTOQueries[i].DTO == ep.DTOName {
				dq = &ctx.DTOQueries[i]
				break
			}
		}
		if dq == nil {
			continue
		}
		if ep.RefetchMethod != "" {
			// has relations → re-fetch via the projection; RETURNING just the PK
			dq.Returning = []string{pkCol}
			dq.ReturningCSV = pkCol
		} else {
			ret := []string{}
			for _, f := range ep.Response.Fields {
				if col := goToCol[f.FromField]; col != "" && !containsStr(ret, col) {
					ret = append(ret, col)
				}
			}
			if len(ret) > 0 {
				dq.Returning = ret
				dq.ReturningCSV = strings.Join(ret, ", ")
			}
		}
	}
}

func (ctx *SQLModelContext) columnOrder() []string {
	out := []string{}
	for _, c := range ctx.SQLColumns {
		out = append(out, c.Column)
	}
	if ctx.AddCreatedAt {
		out = append(out, "created_at")
	}
	if ctx.AddUpdatedAt {
		out = append(out, "updated_at")
	}
	if ctx.SoftDeleteEnabled {
		out = append(out, "deleted_at")
	}
	return out
}

func (ctx *SQLModelContext) autoFields() []string {
	out := []string{}
	for _, f := range ctx.Fields {
		if f.JSON != "-" && !isSensitiveName(f.Name) {
			out = append(out, snakeCase(f.Name))
		}
	}
	return out
}

func (ctx *SQLModelContext) relationFK(relName string) string {
	for _, rel := range ctx.Model.Relations {
		if rel.Name == relName && rel.Type == "belongs_to" {
			fk := rel.ForeignKey
			if fk == "" {
				fk = rel.Model + "ID"
			}
			return snakeCase(fk)
		}
	}
	return ""
}

func intersectOrder(ordered, want []string) []string {
	set := map[string]bool{}
	for _, w := range want {
		set[w] = true
	}
	out := []string{}
	for _, o := range ordered {
		if set[o] {
			out = append(out, o)
		}
	}
	return out
}

func relsKey(rels []ResponseRelation) string {
	names := []string{}
	for _, r := range rels {
		names = append(names, r.Name)
	}
	return strings.Join(names, ",")
}

func relNames(rels []ResponseRelation) []string {
	names := []string{}
	for _, r := range rels {
		names = append(names, r.Name)
	}
	return names
}

func pkColumnName(ctx *SQLModelContext) string {
	for _, c := range ctx.SQLColumns {
		if c.PK {
			return c.Column
		}
	}
	return "id"
}

// preloadExprs ports _preload_exprs: one correlated json subquery per
// relation (recursive for nested).
func (g *Generator) preloadExprs(m *modules.Model, rels []ResponseRelation, outer string, depth int) []string {
	exprs := []string{}
	for _, r := range rels {
		rel := findRelation(m, r.Name)
		if rel == nil {
			continue
		}
		rm := g.findModel(rel.Model)
		if rm == nil {
			continue
		}
		alias := fmt.Sprintf("r%d", depth)
		known := g.modelCols(rm)
		cols := []string{}
		if len(r.TypedFields) > 0 {
			for _, tf := range r.TypedFields {
				cn := snakeCase(tf.Name)
				if known[cn] || cn == "id" {
					cols = append(cols, fmt.Sprintf("%s.%s", alias, coercion.QuoteIdent(cn)))
				}
			}
		}
		if len(cols) == 0 {
			cols = append(cols, alias+".id")
		}
		nested := g.preloadExprs(rm, r.Nested, alias, depth+1)
		cols = append(cols, nested...)
		rt := coercion.QuoteIdent(rm.TableName)

		var where string
		switch rel.Type {
		case "belongs_to":
			fk := snakeCase(rel.ForeignKey)
			if fk == "" {
				fk = snakeCase(rel.Model + "ID")
			}
			where = fmt.Sprintf("%s.id = %s.%s", alias, outer, coercion.QuoteIdent(fk))
		case "has_many", "has_one":
			fk := snakeCase(rel.ForeignKey)
			if fk == "" {
				fk = snakeCase(m.Name + "ID")
			}
			where = fmt.Sprintf("%s.%s = %s.id", alias, coercion.QuoteIdent(fk), outer)
		case "many_to_many":
			own := m.TableName + "_id"
			oth := strings.ToLower(rel.Model) + "_id"
			jt := rel.JoinTable
			if jt == "" {
				jt = joinTableName(m.TableName, rm.TableName)
			}
			where = fmt.Sprintf("%s.id IN (SELECT j.%s FROM %s j WHERE j.%s = %s.id)", alias, oth, jt, own, outer)
		}
		if softDeleteEnabled(rm) {
			where += fmt.Sprintf(" AND %s.deleted_at IS NULL", alias)
		}

		many := rel.Type == "has_many" || rel.Type == "many_to_many"
		tail := ""
		if many {
			col := "id"
			dir := "DESC"
			if sb := r.SortBy; sb != "" {
				parts := strings.Fields(sb)
				if c := snakeCase(parts[0]); known[c] {
					col = c
				}
				if len(parts) > 1 && strings.EqualFold(parts[1], "asc") {
					dir = "ASC"
				}
			}
			lim := 20
			if r.Limit > 0 {
				lim = r.Limit
			}
			tail = fmt.Sprintf(" ORDER BY %s.%s %s LIMIT %d", alias, coercion.QuoteIdent(col), dir, lim)
		}
		inner := fmt.Sprintf("SELECT %s FROM %s %s WHERE %s%s", strings.Join(cols, ", "), rt, alias, where, tail)
		aliasQ := coercion.QuoteIdent(snakeCase(r.Name))
		if many {
			exprs = append(exprs, fmt.Sprintf("COALESCE((SELECT json_agg(x) FROM (%s) x), '[]'::json)::json AS %s", inner, aliasQ))
		} else {
			exprs = append(exprs, fmt.Sprintf("(SELECT to_json(x) FROM (%s LIMIT 1) x)::json AS %s", inner, aliasQ))
		}
	}
	return exprs
}

func findRelation(m *modules.Model, name string) *modules.Relation {
	for i := range m.Relations {
		if m.Relations[i].Name == name {
			return &m.Relations[i]
		}
	}
	return nil
}

func (g *Generator) modelCols(m *modules.Model) map[string]bool {
	out := map[string]bool{"id": true}
	for _, f := range m.ResolvedFields {
		out[columnName(f)] = true
	}
	if m.Timestamps {
		out["created_at"] = true
		out["updated_at"] = true
	}
	return out
}

func joinTableName(a, b string) string {
	pair := []string{a, b}
	if pair[0] > pair[1] {
		pair[0], pair[1] = pair[1], pair[0]
	}
	return pair[0] + "_" + pair[1]
}

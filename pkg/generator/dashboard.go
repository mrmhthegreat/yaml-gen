package generator

import (
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// dashboard.go — per-model WEB DASHBOARD handler context.
// Pages are READ-ONLY: create/update/delete/batch go through the API
// controller; the page's JS calls `apiBase`.

// DashCustomData — one custom_data block on a dashboard page.
type DashCustomData struct {
	Name     string
	Var      string
	Repo     string
	Marshal  bool
	Resolved ResolvedCustomCall
	// ReuseVar is the Jinja namespace() `primary_var` precomputed in Go:
	// when the page already fetched the same thing (show/edit page + the
	// record itself, getter page + its own result(s)), we reuse that
	// variable instead of a second Store call. "" = fetch.
	ReuseVar string
}

// DashEpContext — ep.context.*
type DashEpContext struct {
	NeedsUser  bool // loginUser on the page
	NeedsCSRF  bool // csrfToken in the render context
	NeedsPerms bool // perms JSON in the render context (RBAC pages)
	CustomData []DashCustomData
}

// DashPathParam — one :param on the page route.
type DashPathParam struct {
	Name      string // route param name ("id", "slug")
	VarName   string // Go variable name
	Type      string // Go type of the sqlc param (int64 | int32 | string)
	FieldName string // model field it maps to ("" for the PK)
	EnumName  string // enum validity check when non-empty
	IsNumeric bool
	// ParamsField is the db.<Query>Params field this param feeds on getter
	// pages ("" = not a query argument, e.g. the PK on show pages).
	ParamsField string
}

// DashQueryParam — one query-string filter on a getter page.
type DashQueryParam struct {
	Name     string
	Type     string // Go type used for the *T value var
	GoParse  string // int | bool | date | string
	Default  string
	EnumName string
	Format   string
	// ParamsField is the db.<Query>Params field the parsed value feeds
	// ("" = none; such params are not emitted at all — nothing could
	// consume them and Go would reject the unused variable).
	ParamsField string
}

// DashEndpoint — one dashboard page (ep.*).
type DashEndpoint struct {
	Type     string // create_page | edit_page | get | list_page | custom_getter
	FuncName string
	Model    string
	Template string

	NeedsClaim     bool
	RBAC           CtrlRBAC
	Ownership      CtrlOwnership
	MiddlewareCaps MWCaps

	PathParams  []DashPathParam
	QueryParams []DashQueryParam
	Pagination  bool
	Unique      bool
	GetterName  string

	Context DashEpContext

	// sqlc wiring — base Get<Model> for edit/show pages, the getter
	// projection for custom_getter pages (assigned via the proxy ep).
	SQLCMethod string
	PlainArg   bool   // see CtrlEndpoint.PlainArg
	SQLCParams string // params struct NAME ("db.GetPostParams"), "" = never (always a struct here)
	RowType    string

	// proxy is the temporary CtrlEndpoint fed through buildProjections;
	// finishDashboard copies its wiring back. Nil for non-fetch pages.
	proxy *CtrlEndpoint
}

// dashHandler — handler.* (file-level).
type dashHandler struct {
	Model        string
	BasePath     string // /dashboard/<model>s
	APIBase      string // the page's JS calls this (controller base path)
	AuthRedirect string // where require_auth sends anonymous users
	RBACEnabled  bool

	NeedsNoRows bool // fetch_record → errors.Is(err, sql.ErrNoRows)
	NeedsLog    bool // custom_data fetch failures are logged, not fatal
	NeedsTime   bool // date query params
	NeedsSonic  bool // marshal custom data / perms JSON
	NeedsTypes  bool // enum path/query params
	NeedsDB     bool // db "<import path>"

	CSRFKey string // config.middleware.csrf.context_key | "csrf"

	Endpoints       []*DashEndpoint // create_page / edit_page / get / list_page
	GetterEndpoints []*DashEndpoint // custom_getter pages

	UserModelName string // config.project.user_model_name
}

// pageDefs — the four model pages, in emission order. `page` is the
// web_dashboard.pages key, `epType` the Jinja ep.type, `short` the
// custom_data `only:` name and template suffix, `op` the RBAC op bucket.
var pageDefs = []struct{ page, epType, short, op, funcFmt, tmpl string }{
	{"create", "create_page", "create", "create", "Create%sPage", "create"},
	{"edit", "edit_page", "edit", "update", "Edit%sPage", "edit"},
	{"show", "get", "show", "get", "Show%sPage", "show"},
	{"list", "list_page", "list", "list", "List%ssPage", "list"},
}

// buildDashboardEndpoints builds the whole dashboard context for the model
// (ctx.Dash) and returns proxy CtrlEndpoints that must be run through
// buildProjections so getter pages get their sqlc wiring. Returns nil when
// the model has neither a model-level web_dashboard nor any getter with
// its own web_dashboard (getter pages are independent of the model block).
func (g *Generator) buildDashboardEndpoints(ctx *SQLModelContext) []*CtrlEndpoint {
	m := ctx.Model
	wd := m.WebDashboard // nil = no model-level dashboard block
	modelDash := wd != nil && wd.Enabled

	modelLower := strings.ToLower(m.Name)
	basePath := "/dashboard/" + modelLower + "s"
	if wd != nil && wd.BasePath != "" {
		basePath = wd.BasePath
	}
	// The pages call session-authenticated data endpoints (see routes.go), not the bearer-token API.
	apiBase := pathJoin("/_data", basePath)
	authRedirect := "/login"
	csrfKey := "csrf"
	if g.Config.Middleware != nil {
		if r := g.Config.Middleware.WebAuth.Redirects.Login; r != "" {
			authRedirect = r
		}
		if k := g.Config.Middleware.CSRF.ContextKey; k != "" {
			csrfKey = k
		}
	}

	globalRBAC := g.Config.RBAC != nil && g.Config.RBAC.Enabled && g.hasUserModel()
	allPrivileges := ""
	if g.Config.RBAC != nil {
		allPrivileges = g.Config.RBAC.AllPrivileges
	}
	var roles []modules.RBACRoleConfig
	if globalRBAC {
		if wd != nil {
			roles = parseRBACConfig(wd.RBACConfig)
		}
		// "RBAC comes from controller.crud_settings.rbac_config (nothing to
		// repeat)" — the m.yaml contract: pages derive from the controller.
		if len(roles) == 0 && m.Controller != nil {
			roles = parseRBACConfig(m.Controller.CRUDSettings.RBACConfig)
		}
	}

	dash := &dashHandler{
		Model:         m.Name,
		BasePath:      basePath,
		APIBase:       apiBase,
		AuthRedirect:  authRedirect,
		CSRFKey:       csrfKey,
		UserModelName: g.Config.Project.UserModelName,
	}

	// column maps for path-param → sqlc-arg resolution (same rules as
	// buildProjections pass 1).
	colByGo := map[string]string{}
	pgType := map[string]string{}
	for _, c := range ctx.SQLColumns {
		colByGo[c.GoName] = c.Column
		pgType[c.Column] = strings.ToLower(c.SQLType)
	}
	paramGoType := func(column string) string {
		switch pgType[column] {
		case "bigint":
			return "int64"
		case "integer", "smallint":
			return "int32"
		case "boolean":
			return "bool"
		case "text", "uuid", "varchar":
			return "string"
		}
		if column == "" {
			return "string"
		}
		// unknown column type — strings are the safe default for
		// text-cast args
		return "string"
	}
	// pathParamField: the db.XParams field for a getter path param.
	pathParamField := func(fieldName string) (column, goType, paramsField string) {
		column = colByGo[fieldName]
		if column == "" {
			column = snakeCase(fieldName)
		}
		return column, paramGoType(column), toGoFieldName(column)
	}

	mwOf := func(configured []string) []string {
		list := configured
		if len(list) == 0 {
			list = []string{"web_auth"} // documented default
		}
		return collectMiddleware(list, nil, roles)
	}
	filterByOnly := func(cd modules.CustomData, pageName string) bool {
		if len(cd.Only) == 0 {
			return true
		}
		for _, o := range cd.Only {
			if o == pageName {
				return true
			}
		}
		return false
	}
	// buildCustomData resolves one page's custom_data list: reuse-var
	// detection + import flags.
	buildCustomData := func(cds []modules.CustomData, epType, pageName string, unique bool) []DashCustomData {
		var out []DashCustomData
		for _, cd := range cds {
			if !filterByOnly(cd, pageName) {
				continue
			}
			dvar := cd.Var
			if dvar == "" {
				dvar = strings.ToLower(cd.Repo)
			}
			res := g.resolveCustomDataCall(cd)
			d := DashCustomData{
				Name:     cd.Name,
				Var:      dvar,
				Repo:     cd.Repo,
				Marshal:  cd.Marshal,
				Resolved: res,
			}
			// namespace(primary_var) port:
			if cd.Repo == m.Name {
				switch {
				case (epType == "get" || epType == "edit_page") && res.Kind == "get" && dvar == modelLower:
					d.ReuseVar = modelLower
				case epType == "custom_getter" && unique && dvar == modelLower:
					d.ReuseVar = "result"
				case epType == "custom_getter" && !unique && dvar == modelLower+"s":
					d.ReuseVar = "results"
				}
			}
			if d.ReuseVar == "" {
				dash.NeedsLog = true
				dash.NeedsDB = true
			}
			if cd.Marshal {
				dash.NeedsSonic = true
			}
			out = append(out, d)
		}
		return out
	}
	// contextFlags resolves need_user / needs_csrf / needs_perms.
	contextFlags := func(wctx *modules.WebDashboardContext, rbac CtrlRBAC, caps MWCaps) (user, csrf, perms bool) {
		user = true // documented default ([D: true])
		csrfOn := g.Config.Middleware != nil && g.Config.Middleware.CSRF.Enabled
		permsDefault := globalRBAC && rbac.Enabled && caps.ProvidesRole
		if wctx != nil {
			if wctx.NeedUser != nil {
				user = *wctx.NeedUser
			}
			if wctx.NeedsCSRF != nil {
				csrf = *wctx.NeedsCSRF
			} else {
				csrf = csrfOn
			}
			if wctx.NeedsPerms != nil {
				perms = *wctx.NeedsPerms && permsDefault
			} else {
				perms = permsDefault
			}
		} else {
			csrf = csrfOn
			perms = permsDefault
		}
		return
	}

	var proxies []*CtrlEndpoint

	// ── the four model pages (only with a model-level web_dashboard) ──
	pageOn := func(page string) bool {
		if wd == nil || wd.Pages == nil {
			return true
		}
		v, ok := wd.Pages[page]
		return !ok || v
	}
	for _, def := range pageDefs {
		if !modelDash || !pageOn(def.page) {
			continue
		}
		mw := mwOf(nil)
		if wd != nil {
			mw = mwOf(wd.Middleware)
		}
		caps := g.resolveMiddlewareCaps(mw)
		rbac := CtrlRBAC{}
		if globalRBAC {
			rbac = resolveRBACForOp(roles, def.op, allPrivileges)
		}
		own := g.resolveOwnershipSimple(wd.Ownership, m)
		own, dyn := g.mergeOwnershipWithRBAC(own, rbac, m)
		own.RBACDynamic = dyn
		if own.Enabled && !caps.ProvidesUserID {
			own = CtrlOwnership{}
		}
		needUser, needCSRF, needPerms := contextFlags(wd.Context, rbac, caps)
		ep := &DashEndpoint{
			Type:           def.epType,
			FuncName:       fmt.Sprintf(def.funcFmt, m.Name),
			Model:          m.Name,
			Template:       "dashboard/" + modelLower + "/" + def.tmpl,
			NeedsClaim:     caps.ProvidesUserID && (rbac.Enabled || own.Enabled || needUser || needPerms),
			RBAC:           rbac,
			Ownership:      own,
			MiddlewareCaps: caps,
			Context: DashEpContext{
				NeedsUser:  needUser,
				NeedsCSRF:  needCSRF,
				NeedsPerms: needPerms,
				CustomData: buildCustomData(pageCustomData(wd.Context), def.epType, def.short, false),
			},
		}
		if def.epType == "edit_page" || def.epType == "get" {
			// fetch_record: the base Get<Model> query (always emitted by
			// queries.sql.tmpl: WHERE id = $1 + live + owner SQL).
			ep.SQLCMethod = "Get" + m.Name
			ep.PlainArg = findOwnerField(g.Config, m) == ""
			ep.SQLCParams = "db.Get" + m.Name + "Params"
			ep.RowType = "db.Get" + m.Name + "Row"
			ep.PathParams = []DashPathParam{{
				Name: "id", VarName: "id", Type: ctx.PKGo,
				IsNumeric: ctx.PKSQL != "text" && ctx.PKSQL != "uuid",
			}}
			dash.NeedsNoRows = true
			dash.NeedsDB = true
			if needUser {
				dash.NeedsDB = true
			}
		}
		if ep.Context.NeedsUser && ep.NeedsClaim {
			dash.NeedsDB = true
		}
		if ep.Context.NeedsPerms {
			dash.NeedsSonic = true
		}
		dash.RBACEnabled = dash.RBACEnabled || rbac.Enabled
		dash.Endpoints = append(dash.Endpoints, ep)
	}

	// ── custom getter pages ──
	for i := range m.CustomGetters {
		getter := &m.CustomGetters[i]
		gwd := getter.WebDashboard
		if gwd == nil || !gwd.Enabled {
			continue
		}
		gmw := mwOf(gwd.Middleware)
		gcaps := g.resolveMiddlewareCaps(gmw)
		grbac := CtrlRBAC{}
		var groles []modules.RBACRoleConfig
		if globalRBAC {
			groles = parseRBACConfig(gwd.RBACConfig)
			grbac = resolveRBACForGetter(groles, allPrivileges)
		}
		gown := g.resolveOwnershipSimple(gwd.Ownership, m)
		gown, gdyn := g.mergeOwnershipWithRBAC(gown, grbac, m)
		gown.RBACDynamic = gdyn
		if gown.Enabled && !gcaps.ProvidesUserID {
			gown = CtrlOwnership{}
		}
		needUser, needCSRF, needPerms := contextFlags(gwd.Context, grbac, gcaps)

		funcName := getter.Name + "Page"
		tmplPath := gwd.Template
		if tmplPath == "" {
			tmplPath = "dashboard/" + modelLower + "/" + snakeCase(getter.Name)
		}

		// path params from the getter fields (same rules as the API side)
		pathParams := []DashPathParam{}
		cpp := []CtrlPathParam{}
		for j, f := range getter.Fields {
			ft := "string"
			if j < len(getter.FieldTypes) {
				ft = getter.FieldTypes[j]
			}
			enumName := ""
			if fc := fieldOnModel(m, f); fc != nil {
				enumName = fc.EnumName
			}
			_, goType, pf := pathParamField(f)
			if goType == "int64" || goType == "int32" || goType == "bool" {
				ft = goType
			}
			pathParams = append(pathParams, DashPathParam{
				Name: strings.ToLower(f), VarName: strings.ToLower(f),
				Type: ft, FieldName: f, EnumName: enumName,
				IsNumeric:   goType == "int64" || goType == "int32",
				ParamsField: pf,
			})
			cpp = append(cpp, CtrlPathParam{
				Name: strings.ToLower(f), VarName: strings.ToLower(f),
				Type: ft, FieldName: f, EnumName: enumName,
			})
		}

		// query params: getter filters + sorts (+ explicit), each mapped to
		// its db.XParams field; unmapped ones are dropped (nothing could
		// consume them — Go rejects the unused variable).
		var queryParams []DashQueryParam
		if !getter.Unique {
			filterField := map[string]string{}
			for _, f := range ctx.SQLFilters {
				filterField[f.Arg] = f.Go
			}
			qps := g.buildQueryParams(m, getter.Filters, getter.SortBy,
				getter.DefaultSortField, getter.DefaultSortOrder, gwd.QueryParams)
			for _, p := range qps {
				switch p.Name {
				case "sort_by":
					queryParams = append(queryParams, DashQueryParam{
						Name: p.Name, Type: p.Type, GoParse: p.GoParse,
						Default: p.Default, EnumName: p.EnumName, Format: p.Format,
						ParamsField: "SortBy",
					})
				case "sort_order":
					queryParams = append(queryParams, DashQueryParam{
						Name: p.Name, Type: p.Type, GoParse: p.GoParse,
						Default: p.Default, EnumName: p.EnumName, Format: p.Format,
						ParamsField: "SortDir",
					})
				default:
					pf := filterField[p.Name]
					if pf == "" {
						continue
					}
					queryParams = append(queryParams, DashQueryParam{
						Name: p.Name, Type: p.Type, GoParse: p.GoParse,
						Default: p.Default, EnumName: p.EnumName, Format: p.Format,
						ParamsField: pf,
					})
					if p.GoParse == "date" {
						dash.NeedsTime = true
					}
				}
			}
		}
		for _, pp := range pathParams {
			if pp.EnumName != "" {
				dash.NeedsTypes = true
			}
		}
		for _, p := range queryParams {
			if p.EnumName != "" {
				dash.NeedsTypes = true
			}
		}

		ep := &DashEndpoint{
			Type:           "custom_getter",
			FuncName:       funcName,
			Model:          m.Name,
			Template:       tmplPath,
			NeedsClaim:     gcaps.ProvidesUserID && (grbac.Enabled || gown.Enabled || needUser || needPerms),
			RBAC:           grbac,
			Ownership:      gown,
			MiddlewareCaps: gcaps,
			PathParams:     pathParams,
			QueryParams:    queryParams,
			Pagination:     getter.Pagination,
			Unique:         getter.Unique,
			GetterName:     getter.Name,
			Context: DashEpContext{
				NeedsUser:  needUser,
				NeedsCSRF:  needCSRF,
				NeedsPerms: needPerms,
				CustomData: buildCustomData(pageCustomData(gwd.Context), "custom_getter", getter.Name, getter.Unique),
			},
		}
		if ep.Context.NeedsUser && ep.NeedsClaim {
			dash.NeedsDB = true
		}
		if ep.Context.NeedsPerms {
			dash.NeedsSonic = true
		}
		dash.RBACEnabled = dash.RBACEnabled || grbac.Enabled

		// proxy through buildProjections so the page's fetch gets a query
		// with the getter's WHERE. Source fields mirror the API side
		// (getter.Response fields, auto-expanded; else getter.Fields; else
		// every visible column) so a shared projection dedupes when both
		// the API endpoint and the page exist.
		var src []string
		if getter.Response != nil {
			if len(getter.Response.Fields) == 0 {
				src = ctx.autoFields()
			} else {
				src = getter.Response.Fields
			}
		} else if len(getter.Fields) > 0 {
			src = getter.Fields
		} else {
			src = ctx.autoFields()
		}
		proxy := &CtrlEndpoint{
			Type:       "custom_getter",
			GetterName: getter.Name,
			Model:      m.Name,
			Unique:     getter.Unique,
			PathParams: cpp,
			Ownership:  gown,
			Response:   &EpResponse{Enabled: true, SourceFields: src, IsList: !getter.Unique},
		}
		ep.proxy = proxy
		proxies = append(proxies, proxy)

		dash.GetterEndpoints = append(dash.GetterEndpoints, ep)
	}

	if dash.Endpoints == nil && dash.GetterEndpoints == nil {
		return nil
	}
	ctx.Dash = dash
	return proxies
}

// finishDashboard copies the sqlc wiring buildProjections computed on the
// proxy endpoints back into the dashboard getter pages.
func (g *Generator) finishDashboard(ctx *SQLModelContext) {
	d := ctx.Dash
	if d == nil {
		return
	}
	for _, ep := range d.GetterEndpoints {
		if ep.proxy == nil {
			continue
		}
		ep.SQLCMethod = ep.proxy.SQLCMethod
		ep.SQLCParams = ep.proxy.SQLCParams
		ep.PlainArg = ep.proxy.PlainArg
		ep.RowType = ep.proxy.RowType
		d.NeedsDB = true
	}
}

// pageCustomData nil-safely reads a context block's custom_data.
func pageCustomData(wctx *modules.WebDashboardContext) []modules.CustomData {
	if wctx == nil {
		return nil
	}
	return wctx.CustomData
}

// GenerateDashboardLayout emits the shared dashboard layout files (header,
// sidebar, overlay, preloader, home) ONCE — not per-model. Called from
// GenerateAll() after all per-model generators have run.
//
// Emits into <project.dir>/html/templates/dashboard/ when ANY model has
// web_dashboard enabled (or when chat/RBAC have web_dashboard enabled).
//
// The templates use a context struct with:
//
//	.Config — the full master config
//	.Models — the list of ALL models (for the sidebar model links)
//	.CSRFToken — CSRF token (rendered by the handler)
//	.DashBase — the dashboard base path
//	.Trans — i18n translations map
//	.User — the authenticated user (ProfileImage, Fullname, Email)
func (g *Generator) GenerateDashboardLayout() error {
	// Check if any model has web_dashboard enabled.
	hasDashboard := false
	for i := range g.Config.Models {
		m := &g.Config.Models[i]
		if m.WebDashboard != nil && m.WebDashboard.Enabled {
			hasDashboard = true
			break
		}
	}
	// Also check chat + RBAC web_dashboard.
	if !hasDashboard {
		if g.Config.Chat != nil && g.Config.Chat.WebDashboard != nil && g.Config.Chat.WebDashboard.Enabled {
			hasDashboard = true
		}
	}
	if !hasDashboard {
		if g.Config.RBAC != nil && g.Config.RBAC.WebDashboard.Enabled {
			hasDashboard = true
		}
	}
	if !hasDashboard {
		return nil // no dashboard — skip
	}

	// Build a context with all models + config. Using a map so the
	// template's lowercase field refs ({{.csrfToken}}, {{.dashBase}})
	// work without needing an exported struct field.
	ctx := map[string]interface{}{
		"Config":    g.Config,
		"Models":    g.Config.Models,
		"csrfToken": "",
		"dashBase":  "/admin",
	}

	// Emit the 5 shared layout files — write-once (user can hand-edit).
	files := []struct{ tmpl, path string }{
		{"html/dashboard/header.html", "html/templates/dashboard/header.html"},
		{"html/dashboard/sidebar.html", "html/templates/dashboard/sidebar.html"},
		{"html/dashboard/overlay.html", "html/templates/dashboard/overlay.html"},
		{"html/dashboard/preloader.html", "html/templates/dashboard/preloader.html"},
		{"html/dashboard/home.html", "html/templates/dashboard/home.html"},
		// Language switcher partial — referenced by header.html via
		// {{template "basic/lang"}}. Emitted as a write-once file
		// under html/templates/dashboard/partials/ so the user can
		// hand-edit the language list / flag URLs after first gen.
		{"html/dashboard/partials/lang.html", "html/templates/dashboard/partials/lang.html"},
	}
	for _, f := range files {
		if err := g.writeOnceTmpl(f.tmpl, f.path, ctx); err != nil {
			return err
		}
	}
	return nil
}

// writeOnceTmpl writes the RAW template text to relPath only if the file
// doesn't already exist. Unlike RenderTo, this does NOT execute the
// template — it just copies the raw .tmpl content. This is because the
// dashboard layout templates reference runtime sub-templates (like
// {{template "basic/lang"}}) that only exist in the user's Go app, not
// in the generator's template tree. The user's handler renders these
// at runtime with the full template set.
func (g *Generator) writeOnceTmpl(tmplName, relPath string, ctx interface{}) error {
	_ = ctx // not used — we write raw text, not rendered output
	abs := filepathJoin(g.OutputDir, relPath)
	if _, err := os.Stat(abs); err == nil {
		return nil // exists — keep the user's copy
	}
	// Look up the template (existence check) and copy its raw source.
	// The tree may be the embedded FS, so read through g.fsys — never
	// straight from disk.
	if t := g.tmpl.Lookup(tmplName); t == nil {
		return fmt.Errorf("template %q not found", tmplName)
	}
	body, err := fs.ReadFile(g.fsys, tmplName+".tmpl")
	if err != nil {
		return fmt.Errorf("read template %s: %w", tmplName+".tmpl", err)
	}
	if err := os.MkdirAll(filepathDir(abs), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(abs, body, 0o644); err != nil {
		return err
	}
	fmt.Printf("  ✅ %s (write-once)\n", relPath)
	return nil
}

package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// ──────────────────────────────────────────────────────────────────────
// context types
// ──────────────────────────────────────────────────────────────────────

// RBACContext is the per-run template context for every RBAC template.
// output — same keys, same shapes.
type RBACContext struct {
	Config     *config.Config
	Project    *modules.Project
	Auth       *modules.Authentication
	RBAC       *modules.RBAC
	Middleware *modules.Middleware
	Redis      *modules.Redis
	Paths      PathsInfo
	UserIDType UserIDTypeInfo
	UserModel  *modules.Model

	HasUserModel     bool
	AuthEnabled      bool
	ModelField       string // default "Role"
	ModelFieldColumn string // snake_case of ModelField (e.g. "role")
	SQLUsersTable    string // quoted user-table identifier (e.g. "users")
	SQLRoleColumn    string // quoted role-column identifier (e.g. "role")
	CacheBackend     string // "redis" or "local"

	// ── per-method resolved controller config ──
	// Each entry has Enabled + Middleware resolved (auto-generate-routes
	// defaulting applied). Drives the per-handler {{ if rc.<Method>.Enabled }}
	// gates in rbac.go.tmpl.
	ControllerMethods map[string]*RBACControllerMethodResolved

	// ── dashboard resolved ──
	DashPagesManageRoles     bool
	DashPagesManageOverrides bool
	DashNeedUser             bool
	DashBasePath             string

	// ── forbid_own roles — roles flagged `forbid_own: true` ──
	ForbidOwnRoles []string
}

// RBACControllerMethodResolved is one per-method block with defaults applied
// (Enabled defaults to AutoGenerateRoutes; Middleware defaults to empty slice).
type RBACControllerMethodResolved struct {
	Enabled    bool
	Middleware []string
}

// canonical list of methods that may appear under rbac.controller. Used to
// apply auto-generate-routes defaulting.
var rbacControllerMethodNames = []string{
	"ListRoles", "GetRole", "CreateRole", "DeleteRole",
	"ListPermissions", "GetUserOverrides", "SetUserOverride",
	"RemoveUserOverride", "BulkUpdateRolePermissions",
	"GetUserPermissions", "InvalidateCache",
}

// rbacControllerMethodByName looks up the per-method config struct on the
// raw RBACController. Returns nil when the user didn't configure that method.
func rbacControllerMethodByName(ctrl *modules.RBACController, name string) *modules.RBACControllerMethod {
	switch name {
	case "ListRoles":
		return ctrl.ListRoles
	case "GetRole":
		return ctrl.GetRole
	case "CreateRole":
		return ctrl.CreateRole
	case "DeleteRole":
		return ctrl.DeleteRole
	case "ListPermissions":
		return ctrl.ListPermissions
	case "GetUserOverrides":
		return ctrl.GetUserOverrides
	case "SetUserOverride":
		return ctrl.SetUserOverride
	case "RemoveUserOverride":
		return ctrl.RemoveUserOverride
	case "BulkUpdateRolePermissions":
		return ctrl.BulkUpdateRolePermissions
	case "GetUserPermissions":
		return ctrl.GetUserPermissions
	case "InvalidateCache":
		return ctrl.InvalidateCache
	}
	return nil
}

// buildRBACContext is the Go port of transform_config + validate_all +
// _attach_middleware_context + _attach_paths. Returns nil when rbac is disabled
// OR when the prerequisites (auth + user model) aren't met — mirroring the
func (g *Generator) buildRBACContext() *RBACContext {
	cfg := g.Config
	if cfg.RBAC == nil || !cfg.RBAC.Enabled {
		return nil
	}

	// Default-nil-safe for templates that dereference .Auth / .Redis.
	var auth *modules.Authentication
	if cfg.Authentication != nil {
		auth = cfg.Authentication
	} else {
		auth = &modules.Authentication{}
	}
	var redis *modules.Redis
	if cfg.Redis != nil {
		redis = cfg.Redis
	} else {
		redis = &modules.Redis{}
	}

	ctx := &RBACContext{
		Config:            cfg,
		Project:           &cfg.Project,
		Auth:              auth,
		RBAC:              cfg.RBAC,
		Middleware:        cfg.Middleware,
		Redis:             redis,
		Paths:             g.resolvePaths(),
		UserIDType:        g.resolveUserIDType(),
		ControllerMethods: map[string]*RBACControllerMethodResolved{},
	}

	// Resolve user model + flags.
	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	ctx.HasUserModel = ctx.UserModel != nil
	ctx.AuthEnabled = auth.Enabled && ctx.HasUserModel

	// model_field + snake_cased column + quoted SQL identifiers.
	ctx.ModelField = cfg.RBAC.ModelField
	if ctx.ModelField == "" {
		ctx.ModelField = "Role"
	}
	ctx.ModelFieldColumn = snakeCase(ctx.ModelField)
	userTable := ""
	if ctx.UserModel != nil {
		userTable = ctx.UserModel.TableName
	}
	if userTable == "" {
		userTable = snakeCase(cfg.Project.UserModelName) + "s"
	}
	ctx.SQLUsersTable = coercion.QuoteIdent(userTable)
	ctx.SQLRoleColumn = coercion.QuoteIdent(ctx.ModelFieldColumn)

	// Cache backend resolution (rbac.cache="redis" requires redis.enabled).
	cacheChoice := strings.ToLower(cfg.RBAC.Cache)
	if cacheChoice == "" {
		cacheChoice = "local"
	}
	if cacheChoice == "redis" && !redis.Enabled {
		fmt.Println("⚠️  WARNING: rbac.cache='redis' but global redis.enabled is false. Falling back to local cache.")
		cacheChoice = "local"
	}
	ctx.CacheBackend = cacheChoice

	// Per-method controller config — apply auto-generate-routes defaulting.
	ctrl := &cfg.RBAC.Controller
	if ctrl.Enabled {
		auto := ctrl.AutoGenerateRoutes
		for _, name := range rbacControllerMethodNames {
			method := rbacControllerMethodByName(ctrl, name)
			resolved := &RBACControllerMethodResolved{
				Enabled:    auto, // default for absent methods = auto flag
				Middleware: []string{},
			}
			if method != nil {
				// The user wrote a block; preserve Enabled if set, else auto.
				// (We can't tell "explicitly false" from "absent" via the *bool
				// pointer because Go's bool defaults to false. To preserve the
				// *RBACControllerMethod == nil as "use auto"; non-nil means use
				// whatever Enabled value the user wrote, which is false by default.)
				resolved.Enabled = method.Enabled
				resolved.Middleware = method.Middleware
				if resolved.Middleware == nil {
					resolved.Middleware = []string{}
				}
			}
			ctx.ControllerMethods[name] = resolved
		}
	}

	// Web dashboard normalization (manage_roles + manage_overrides pages).
	wd := cfg.RBAC.WebDashboard
	if wd.Enabled {
		ctx.DashBasePath = wd.BasePath
		if ctx.DashBasePath == "" {
			ctx.DashBasePath = "/dashboard/rbac"
		}
		// Pages default: manage_roles=true, manage_overrides=true.
		ctx.DashPagesManageRoles = true
		ctx.DashPagesManageOverrides = true
		if wd.Pages != nil {
			if v, ok := wd.Pages["manage_roles"]; ok {
				ctx.DashPagesManageRoles = resolveBoolPage(v)
			}
			if v, ok := wd.Pages["manage_overrides"]; ok {
				ctx.DashPagesManageOverrides = resolveBoolPage(v)
			}
		}
		// need_user defaults to false for RBAC (the page only needs the role).
		ctx.DashNeedUser = false
		if wd.Context != nil {
			ctx.DashNeedUser = resolveNeedUser(wd.Context.NeedUser, false)
		}
	}

	// Forbid_own roles — roles flagged `forbid_own: true`.
	for _, role := range cfg.RBAC.Roles {
		if role.ForbidOwn {
			ctx.ForbidOwnRoles = append(ctx.ForbidOwnRoles, role.Name)
		}
	}

	return ctx
}

// resolveBoolPage coerces a YAML-decoded page entry to a bool. Accepts:
//   - true / false
//   - {enabled: true/false} (the {enabled: ...} dict form)
func resolveBoolPage(v interface{}) bool {
	switch t := v.(type) {
	case bool:
		return t
	case map[string]interface{}:
		if e, ok := t["enabled"]; ok {
			if b, ok := e.(bool); ok {
				return b
			}
		}
		return true
	case map[interface{}]interface{}:
		if e, ok := t["enabled"]; ok {
			if b, ok := e.(bool); ok {
				return b
			}
		}
		return true
	}
	return true
}

// resolveNeedUser coerces the need_user value (bool OR {enabled: bool, ...})
// to a single bool. Defaults to fallback when nil.
func resolveNeedUser(v interface{}, fallback bool) bool {
	if v == nil {
		return fallback
	}
	switch t := v.(type) {
	case bool:
		return t
	case map[string]interface{}:
		if e, ok := t["enabled"]; ok {
			if b, ok := e.(bool); ok {
				return b
			}
		}
		return true
	case map[interface{}]interface{}:
		if e, ok := t["enabled"]; ok {
			if b, ok := e.(bool); ok {
				return b
			}
		}
		return true
	}
	return fallback
}

// ──────────────────────────────────────────────────────────────────────
// generation entrypoint
// ──────────────────────────────────────────────────────────────────────

// GenerateRBAC emits the RBAC SQL schema + queries + service + helpers +
// controller + dashboard handler. Called from GenerateAll() after GenerateI18N().
//
// No-op when rbac.enabled is false (or when rbac is auto-disabled because the
// prerequisites — auth.enabled + User model — aren't met).
func (g *Generator) GenerateRBAC() error {
	ctx := g.buildRBACContext()
	if ctx == nil {
		return nil
	}
	// Prerequisite check: auth enabled AND user model exists.
	if !ctx.AuthEnabled {
		fmt.Println("  ℹ️  RBAC disabled (prerequisites not met: authentication.enabled + User model)")
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	// SQL schema + queries — always emitted when rbac is enabled.
	if err := g.RenderTo("shared/db/rbac_schema.sql",
		g.resolvePaths().DBDir+"/schema/schema_rbac.sql", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/db/rbac_queries.sql",
		g.resolvePaths().DBDir+"/queries/rbac.sql", ctx); err != nil {
		return err
	}

	// helpers.go + service.go — always emitted.
	if err := g.RenderTo("shared/pkg/rbac/helpers.go",
		g.resolvePaths().RBACDir+"/helpers.go", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/pkg/rbac/service.go",
		g.resolvePaths().RBACDir+"/service.go", ctx); err != nil {
		return err
	}

	// API controller — only when rbac.controller.enabled.
	if ctx.RBAC.Controller.Enabled {
		if err := g.RenderTo("internal/api/handlers/rbac.go",
			prefix+"internal/api/handlers/rbac.go", ctx); err != nil {
			return err
		}
	}

	// Dashboard page handler — only when rbac.web_dashboard.enabled.
	if ctx.RBAC.WebDashboard.Enabled {
		if err := g.RenderTo("internal/web/dashboard/rbac.go",
			prefix+"internal/web/dashboard/rbac.go", ctx); err != nil {
			return err
		}
	}

	// RBAC admin HTML page (the Roles + Permissions + User Overrides UI)
	// — emitted write-once under html/templates/rbac/admin.html when
	// rbac.web_dashboard.enabled. Hand-maintained after first generation
	// so the user can customize the Alpine.js component / API URLs.
	if ctx.RBAC.WebDashboard.Enabled {
		if err := g.GenerateRBACDashboard(); err != nil {
			return err
		}
	}

	return nil
}

// GenerateRBACDashboard emits the RBAC admin HTML page (the
// Roles/Permissions/User Overrides management UI) as a write-once file under
// html/templates/rbac/admin.html. Uses the existing writeOnceTmpl mechanism
// (raw text, not executed) so the user can hand-edit the page after first
// generation and re-running the generator keeps their edits.
//
// Runtime context (supplied by the RBAC dashboard page handler at request
// time, NOT by the generator):
//
//	.csrfToken  — exposed via the <meta name="csrf-token"> tag so the
//	              Alpine.js component can read it for the PUT/POST fetch
//	              calls' X-CSRFToken header.
//	.trans.*    — (optional) the user can hand-edit to add i18n keys.
//	.dashBase   — (optional) the user can hand-edit to replace the hardcoded
//	              /superadmin/rbac/* API URLs with a variable.
func (g *Generator) GenerateRBACDashboard() error {
	if g.Config == nil || g.Config.RBAC == nil {
		return nil
	}
	if !g.Config.RBAC.WebDashboard.Enabled {
		return nil
	}

	// Context is intentionally minimal — the page's runtime context
	// (.csrfToken etc.) is supplied by the dashboard handler, NOT by
	// the generator. We just need a non-nil ctx so writeOnceTmpl's
	// signature is satisfied.
	ctx := map[string]interface{}{
		"Config": g.Config,
	}
	relPath := "html/templates/rbac/admin.html"
	if err := g.writeOnceTmpl("html/rbac/admin.html", relPath, ctx); err != nil {
		return fmt.Errorf("emit RBAC admin page: %w", err)
	}
	return nil
}

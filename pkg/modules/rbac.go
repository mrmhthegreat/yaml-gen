package modules

import (
        "fmt"
)

// RBAC — SECTION 4. Role-Based Access Control.
type RBAC struct {
        Enabled          bool          `yaml:"enabled"`
        ServiceName      string         `yaml:"service_name,omitempty"`
        ServiceVar       string         `yaml:"service_var,omitempty"`
        HandlerType      string         `yaml:"handler_type,omitempty"`
        DefaultRole      string         `yaml:"default_role"`
        AllPrivileges    string         `yaml:"all_privileges"`
        ModelField       string         `yaml:"model_field"`
        Cache            string         `yaml:"cache,omitempty"`
        Roles            []RBACRole     `yaml:"roles,omitempty"`
        Controller       RBACController `yaml:"controller,omitempty"`
        WebDashboard    RBACWebDashboard `yaml:"web_dashboard,omitempty"`
}

// RBACRole — one role + its dashboard path.
type RBACRole struct {
        Name          string `yaml:"name"`
        DashboardPath string `yaml:"dashboard_path,omitempty"`
        ForbidOwn     bool   `yaml:"forbid_own,omitempty"`
}

// RBACControllerMethod — per-method enable flag + middleware override.
// Drives the auto_generate_routes semantics: when auto_generate_routes is
// true, every method not explicitly `enabled: false` is enabled; when
// false, every method you didn't list stays disabled.
type RBACControllerMethod struct {
        Enabled    bool     `yaml:"enabled,omitempty"`
        Middleware []string `yaml:"middleware,omitempty"`
}

// RBACController — REST API endpoints for RBAC management.
type RBACController struct {
        Enabled             bool     `yaml:"enabled"`
        AutoGenerateRoutes  bool     `yaml:"auto_generate_routes,omitempty"`
        BasePath            string   `yaml:"base_path,omitempty"`
        Tag                 string   `yaml:"tag,omitempty"`
        Middleware          []string `yaml:"middleware,omitempty"`
        AllowUnauthenticated bool    `yaml:"allow_unauthenticated,omitempty"`

        // Per-method config (one entry per RBAC API handler). When the YAML
        // omits a block, the context builder fills it with `enabled: <auto>`
        // based on AutoGenerateRoutes.
        ListRoles                  *RBACControllerMethod `yaml:"ListRoles,omitempty"`
        GetRole                    *RBACControllerMethod `yaml:"GetRole,omitempty"`
        CreateRole                 *RBACControllerMethod `yaml:"CreateRole,omitempty"`
        DeleteRole                 *RBACControllerMethod `yaml:"DeleteRole,omitempty"`
        ListPermissions            *RBACControllerMethod `yaml:"ListPermissions,omitempty"`
        GetUserOverrides           *RBACControllerMethod `yaml:"GetUserOverrides,omitempty"`
        SetUserOverride            *RBACControllerMethod `yaml:"SetUserOverride,omitempty"`
        RemoveUserOverride         *RBACControllerMethod `yaml:"RemoveUserOverride,omitempty"`
        BulkUpdateRolePermissions  *RBACControllerMethod `yaml:"BulkUpdateRolePermissions,omitempty"`
        GetUserPermissions         *RBACControllerMethod `yaml:"GetUserPermissions,omitempty"`
        InvalidateCache            *RBACControllerMethod `yaml:"InvalidateCache,omitempty"`
}

// RBACWebDashboard — admin pages.
type RBACWebDashboard struct {
        Enabled    bool     `yaml:"enabled"`
        BasePath   string   `yaml:"base_path,omitempty"`
        Middleware []string `yaml:"middleware,omitempty"`
        Pages      map[string]interface{} `yaml:"pages,omitempty"`
        Context    *RBACWebDashboardContext `yaml:"context,omitempty"`
}

// RBACWebDashboardContext — extra page context.
type RBACWebDashboardContext struct {
        NeedUser interface{} `yaml:"need_user,omitempty"` // bool OR {enabled: bool, extra_field: []string}
}

// Validate — runs the YAML's RBAC PREREQUISITES (hard errors).
func (r *RBAC) Validate(c *Config) []ValidationError {
        var out []ValidationError
        if !r.Enabled {
                return out
        }

        // 1. authentication MUST be enabled.
        if c.Authentication == nil || !c.Authentication.Enabled {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "rbac",
                        Path:     "rbac",
                        Code:     "rbac.requires_auth",
                        Message:  "rbac.enabled=true requires authentication.enabled=true.",
                })
        }

        userModelName := ""
        if c != nil && c.Project != nil {
                userModelName = c.Project.UserModelName
        }
        // 2. user_model_name MUST exist in models.
        var userModel *Model
        if c != nil && c.Project != nil {
                userModel = c.findModel(c.Project.UserModelName)
        }
        if userModel == nil {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "rbac",
                        Path:     "rbac.model_field",
                        Code:     "rbac.user_model_missing",
                        Message:  fmt.Sprintf("rbac.enabled=true but project.user_model_name %q matches no model under `models:`.", userModelName),
                })
        }

        // 3. COMPULSORY keys.
        if r.DefaultRole == "" {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "rbac",
                        Path:     "rbac.default_role",
                        Code:     "rbac.default_role_required",
                        Message:  "rbac.default_role is required.",
                })
        }
        if r.AllPrivileges == "" {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "rbac",
                        Path:     "rbac.all_privileges",
                        Code:     "rbac.all_privileges_required",
                        Message:  "rbac.all_privileges is required.",
                })
        }
        if r.ModelField == "" {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "rbac",
                        Path:     "rbac.model_field",
                        Code:     "rbac.model_field_required",
                        Message:  "rbac.model_field is required (the User-model field that stores the role string).",
                })
        }

        // 4. default_role MUST exist in roles[].
        if r.DefaultRole != "" {
                found := false
                for _, role := range r.Roles {
                        if role.Name == r.DefaultRole {
                                found = true
                        }
                }
                if !found {
                        out = append(out, ValidationError{
                                Severity: SeverityError,
                                Module:   "rbac",
                                Path:     "rbac.default_role",
                                Code:     "rbac.default_role_not_listed",
                                Message:  fmt.Sprintf("rbac.default_role %q MUST exist in rbac.roles[].", r.DefaultRole),
                        })
                }
        }

        // 5. cache: redis requires root redis.enabled.
        if r.Cache == "redis" && (c.Redis == nil || !c.Redis.Enabled) {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "rbac",
                        Path:     "rbac.cache",
                        Code:     "rbac.cache_no_redis",
                        Message:  "rbac.cache=redis but redis.enabled is false — falls back to local with a warning.",
                })
        }

        // 6. controller.auto_generate_routes + empty middleware — anyone can edit roles.
        if r.Controller.Enabled && r.Controller.AutoGenerateRoutes {
                if len(r.Controller.Middleware) == 0 {
                        out = append(out, ValidationError{
                                Severity: SeverityWarning,
                                Module:   "rbac",
                                Path:     "rbac.controller.middleware",
                                Code:     "rbac.no_admin_middleware",
                                Message:  "rbac.controller.auto_generate_routes=true with empty middleware — anyone could edit roles. Put an admin-level middleware here.",
                        })
                }
        }

        return out
}

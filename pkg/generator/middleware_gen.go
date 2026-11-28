package generator

import (
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

type MiddlewareContext struct {
	Config        *config.Config
	Project       *modules.Project
	Auth          *modules.Authentication
	Middleware    *modules.Middleware
	RBAC          *modules.RBAC
	Session       *modules.Session
	I18N          *modules.I18N
	Observability *modules.Observability
	Paths         PathsInfo
	UserIDType    UserIDTypeInfo
	UserModel     *modules.Model

	// JWTDefinitions is the union of:
	//   - top-level middleware.definitions where type == "jwt"
	//   - inline jwt components inside middleware.definitions where
	//     type == "combined" and the component's is_reference=false and name != ""
	JWTDefinitions []modules.Definition

	// JWTWithEndpoints — subset of JWTDefinitions whose Endpoint is non-empty.
	// Drives token_handler.go.tmpl + token_dto.go.tmpl emission.
	JWTWithEndpoints []modules.Definition

	// ResolvedComponents — per combined-mw-name, the list of components with
	// every variant's fields resolved (jwt references flattened to the
	// referenced jwt_def's fields). Drives the combined block in
	// middleware.go.tmpl.
	ResolvedComponents map[string][]ResolvedComponent

	// AppTokenEndpoints — per definition name with depends_on, the resolved
	// endpoint string (the referenced jwt's endpoint, or "generate_<name>"
	AppTokenEndpoints map[string]string

	// AuthJWTEnabled — authentication.enabled AND middleware.api_auth.enabled
	// (with a User model present). Drives the standard GenerateJWT /
	// ValidateToken block in jwt.go.tmpl + AuthUserResponse in token_response.go.tmpl.
	AuthJWTEnabled bool

	// AuthEnabled — authentication.enabled AND has User model. Drives
	// AuthUserResponse emission.
	AuthEnabled bool

	// EmailEnabled — auth.email_password.enabled OR google.enabled OR
	// facebook.enabled. Drives the Email claim in TokenPayload + c.Locals("email", ...) branches.
	EmailEnabled bool

	// RBACEnabled — rbac.enabled AND has User model. Drives Role claim + the
	// RBAC middleware block (RequirePerm / RequireAnyPerm / RequireAllPerms +
	// SmartDashboardRedirectMiddleware + EnsureCorrectDashboardAccessMiddleware).
	RBACEnabled bool

	// EmailVerificationEnabled — auth.email_verification.enabled. Drives the
	// Verified claim in TokenPayload + c.Locals("verified", ...) branches.
	EmailVerificationEnabled bool

	// HasUserModel — project.user_model_name resolves to an actual model.
	// Drives several middleware blocks (RBAC, ownership_check, etc.).
	HasUserModel bool

	// WebAuthBasePath — auth.web_auth.endpoints.base_path with default "/auth"
	// — the field doesn't exist on WebAuth directly, so the default always
	// kicked in; here we precompute the resolved value so the template can
	// call {{ .WebAuthBasePath }}).
	WebAuthBasePath string

	// NeedsRSA — at least one jwt definition (top-level + inline combined)
	// uses an RS* algorithm. Drives the conditional crypto/rsa import.
	NeedsRSA bool
	// NeedsECDSA — at least one jwt definition uses an ES* algorithm.
	NeedsECDSA bool
}

// ResolvedComponent is one entry in a combined middleware's component list,
// with every variant's fields resolved into a single shape the template can
// block (which picked fields from either the inline component or the
// referenced jwt_def based on is_reference).
type ResolvedComponent struct {
	// Type discriminator: api_key | signature | api_auth | jwt
	Type string

	// ── api_key fields ──
	Header    string
	SecretEnv string

	// ── signature fields ──
	TimestampHeader string
	TimestampWindow string
	TimestampFormat string // "Unix" or "" (RFC3339 default)
	SignatureFields []string
	Algorithm       string // hmac_sha256 | hmac_sha512

	// ── jwt fields (resolved from inline OR referenced jwt_def) ──
	Name         string // snake_case name (e.g. "user_auth")
	NameCap      string // capitalize'd name (e.g. "User_auth")
	Scheme       string
	JWTAlgorithm string // upper-cased
	Claims       []modules.DefinitionClaim

	// ── depends_on (jwt only) ──
	DependsOn        string
	AppTokenEndpoint string // resolved from DependsOn

	// IsReference — for jwt components, true when this is a reference to a
	// top-level jwt def (component.jwt_name). False when inline.
	IsReference bool
}

// buildMiddlewareContext is the Go port of transform_config +
// _collect_jwt_with_endpoints. Returns nil when there's nothing to emit
// (no jwt definitions, no api_auth, and no authentication).
func (g *Generator) buildMiddlewareContext() *MiddlewareContext {
	cfg := g.Config
	if cfg.Middleware == nil {
		return nil
	}

	// Default-nil-safe for templates that dereference .Auth / .RBAC / .Session / etc.
	var auth *modules.Authentication
	if cfg.Authentication != nil {
		auth = cfg.Authentication
	} else {
		auth = &modules.Authentication{}
	}
	var rbac *modules.RBAC
	if cfg.RBAC != nil {
		rbac = cfg.RBAC
	} else {
		rbac = &modules.RBAC{}
	}
	var session *modules.Session
	if cfg.Session != nil {
		session = cfg.Session
	} else {
		session = &modules.Session{}
	}
	var i18n *modules.I18N
	if cfg.I18N != nil {
		i18n = cfg.I18N
	} else {
		i18n = &modules.I18N{}
	}
	var obs *modules.Observability
	if cfg.Observability != nil {
		obs = cfg.Observability
	} else {
		obs = &modules.Observability{}
	}

	ctx := &MiddlewareContext{
		Config:             cfg,
		Project:            &cfg.Project,
		Auth:               auth,
		Middleware:         cfg.Middleware,
		RBAC:               rbac,
		Session:            session,
		I18N:               i18n,
		Observability:      obs,
		Paths:              g.resolvePaths(),
		UserIDType:         g.resolveUserIDType(),
		AppTokenEndpoints:  map[string]string{},
		ResolvedComponents: map[string][]ResolvedComponent{},
	}
	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	ctx.HasUserModel = ctx.UserModel != nil

	// Collect every jwt definition (top-level + inline combined components).
	// token_handler.go.j2.
	defs := cfg.Middleware.Definitions
	jwtDefs := []modules.Definition{}
	for _, d := range defs {
		if d.Type == "jwt" {
			jwtDefs = append(jwtDefs, d)
		}
		if d.Type == "combined" {
			for _, comp := range d.Components {
				if comp.Type == "jwt" && !comp.IsReference && comp.Name != "" {
					// Promote inline jwt components to top-level Definition shape
					// does the same: it appends comp to ns.jwts directly.
					jwtDefs = append(jwtDefs, modules.Definition{
						Name:         comp.Name,
						Type:         "jwt",
						HeaderName:   comp.Header,
						Scheme:       comp.Scheme,
						SecretKeyEnv: comp.SecretKeyEnv,
						Algorithm:    comp.Algorithm,
						Endpoint:     comp.Endpoint,
						ExpiryHours:  comp.ExpiryHours,
						Middleware:   comp.Middleware,
						ContextKey:   comp.ContextKey,
						Claims:       comp.Claims,
					})
				}
			}
		}
	}
	ctx.JWTDefinitions = jwtDefs

	// Subset with endpoint set.
	for _, d := range jwtDefs {
		if d.Endpoint != "" {
			ctx.JWTWithEndpoints = append(ctx.JWTWithEndpoints, d)
		}
	}

	// Algorithm import flags — drives the conditional crypto/rsa, crypto/ecdsa,
	// crypto/x509, encoding/pem imports in jwt.go.tmpl.
	for _, d := range jwtDefs {
		alg := strings.ToUpper(d.Algorithm)
		if alg == "" {
			alg = "HS256"
		}
		if strings.HasPrefix(alg, "RS") {
			ctx.NeedsRSA = true
		}
		if strings.HasPrefix(alg, "ES") {
			ctx.NeedsECDSA = true
		}
	}

	// Auth-enabled flag: authentication.enabled AND a user model exists.
	if auth.Enabled && ctx.HasUserModel {
		ctx.AuthEnabled = true
	}

	// AuthJWTEnabled — auth enabled AND api_auth.enabled.
	if ctx.AuthEnabled && cfg.Middleware.APIAuth.Enabled {
		ctx.AuthJWTEnabled = true
	}

	// EmailEnabled — auth.email_password OR google OR facebook (any local/social
	// auth provider that yields an Email claim).
	googleEnabled := false
	facebookEnabled := false
	for name, p := range auth.SocialAuth {
		if p.Enabled {
			if name == "google" {
				googleEnabled = true
			}
			if name == "facebook" {
				facebookEnabled = true
			}
		}
	}
	ctx.EmailEnabled = auth.EmailPassword.Enabled || googleEnabled || facebookEnabled

	// RBACEnabled — rbac.enabled AND has User model (Role claim lives on the
	// User model; without a User model the RBAC middleware can't resolve roles).
	if rbac.Enabled && ctx.HasUserModel {
		ctx.RBACEnabled = true
	}

	// EmailVerificationEnabled — auth.email_verification.enabled.
	ctx.EmailVerificationEnabled = auth.EmailVerification.Enabled

	// WebAuthBasePath — auth.web_auth.endpoints.base_path with default "/auth"
	// — that field doesn't exist on WebAuth directly, so the default always
	// kicked in. Here we resolve once so the template just reads {{ .WebAuthBasePath }}).
	ctx.WebAuthBasePath = auth.WebAuth.Endpoints.BasePath
	if ctx.WebAuthBasePath == "" {
		ctx.WebAuthBasePath = "/auth"
	}

	// AppTokenEndpoints — for every definition with depends_on, resolve the
	// referenced jwt's endpoint (or fallback to "generate_<name>"). Mirrors
	for _, d := range defs {
		if d.DependsOn == "" {
			continue
		}
		// Look up the referenced jwt by name across all definitions.
		resolved := ""
		for _, cand := range defs {
			if cand.Name == d.DependsOn {
				resolved = cand.Endpoint
				break
			}
		}
		if resolved == "" {
			resolved = "generate_" + d.DependsOn
		}
		ctx.AppTokenEndpoints[d.Name] = resolved
	}

	// ResolvedComponents — for each combined mw, flatten the components list
	// into ResolvedComponent entries. For jwt components, resolve referenced
	// (look up jwt_def by component.jwt_name) vs inline (use component fields).
	for _, d := range defs {
		if d.Type != "combined" {
			continue
		}
		resolved := []ResolvedComponent{}
		for _, comp := range d.Components {
			rc := ResolvedComponent{Type: comp.Type}
			switch comp.Type {
			case "api_key":
				rc.Header = comp.Header
				rc.SecretEnv = comp.SecretKeyEnv
			case "signature":
				rc.Header = comp.Header
				rc.SecretEnv = comp.SecretKeyEnv
				rc.TimestampHeader = comp.TimestampHeader
				rc.TimestampWindow = comp.TimestampWindow
				rc.TimestampFormat = "RFC3339" // default
				rc.SignatureFields = comp.SignatureFields
				rc.Algorithm = comp.Algorithm
			case "api_auth":
				// no fields to resolve — the template branches on type=="api_auth"
			case "jwt":
				if comp.IsReference {
					// Look up the referenced jwt_def by component.jwt_name.
					rc.IsReference = true
					var jwtDef *modules.Definition
					for i := range defs {
						if defs[i].Name == comp.JWTName {
							jwtDef = &defs[i]
							break
						}
					}
					if jwtDef != nil {
						rc.Name = snakeCase(comp.JWTName)
						rc.NameCap = capitalizeWord(comp.JWTName)
						rc.Header = jwtDef.HeaderName
						rc.Scheme = jwtDef.Scheme
						rc.SecretEnv = jwtDef.SecretKeyEnv
						rc.JWTAlgorithm = strings.ToUpper(jwtDef.Algorithm)
						rc.Claims = jwtDef.Claims
						rc.DependsOn = jwtDef.DependsOn
						rc.AppTokenEndpoint = ctx.AppTokenEndpoints[jwtDef.Name]
					}
				} else {
					// Inline jwt — use component fields directly. Component struct
					// has no DependsOn; depends_on lives only on top-level Definition,
					// so inline jwts are non-depends_on by construction.
					rc.Name = snakeCase(comp.Name)
					rc.NameCap = capitalizeWord(comp.Name)
					rc.Header = comp.Header
					rc.Scheme = comp.Scheme
					rc.SecretEnv = comp.SecretKeyEnv
					rc.JWTAlgorithm = strings.ToUpper(comp.Algorithm)
					rc.Claims = comp.Claims
				}
				if rc.Header == "" {
					rc.Header = "Authorization"
				}
				if rc.Scheme == "" {
					rc.Scheme = "Bearer"
				}
				if rc.SecretEnv == "" {
					rc.SecretEnv = "JWT_SECRET"
				}
				if rc.JWTAlgorithm == "" {
					rc.JWTAlgorithm = "HS256"
				}
			}
			resolved = append(resolved, rc)
		}
		ctx.ResolvedComponents[d.Name] = resolved
	}

	return ctx
}

// ──────────────────────────────────────────────────────────────────────
// generation entrypoint
// ──────────────────────────────────────────────────────────────────────

// GenerateMiddleware emits the middleware.go stack, JWT package, token DTOs +
// handlers, and the response structs the auth handlers reference. Called
// from GenerateAll() after GenerateAuth() so the order groups the middleware
// artefacts last.
//
// No-op when there's no middleware config AND no api_auth / authentication.
func (g *Generator) GenerateMiddleware() error {
	ctx := g.buildMiddlewareContext()
	if ctx == nil {
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	// Always emit middleware.go (the full Fiber middleware stack — global,
	// web, csrf, maintenance, web-auth, rbac, rate-limit, per-definition
	// api_key/jwt/combined/etc.). The template gates each block on the
	// appropriate config flag.
	if err := g.RenderTo("internal/api/middleware/middleware.go",
		prefix+"internal/api/middleware/middleware.go", ctx); err != nil {
		return err
	}
	// gin / chi keep their framework-specific setup in middleware.go and get the
	// API layer (RBAC checks, rate limiting, api_auth, definitions) generated from
	// the Fiber template into api_middleware.go.
	if g.tmpl.Lookup(g.frameworkName()+"/internal/api/middleware/api_middleware.go") != nil {
		if err := g.RenderTo("internal/api/middleware/api_middleware.go",
			prefix+"internal/api/middleware/api_middleware.go", ctx); err != nil {
			return err
		}
	}

	// jwt.go — emitted when there are any jwt definitions OR api_auth is on
	// (TokenPayload + GenerateJWT + ValidateJWT are referenced by auth handlers
	// even without any top-level jwt defs).
	needsJWTPackage := ctx.AuthJWTEnabled || len(ctx.JWTDefinitions) > 0
	if needsJWTPackage {
		if err := g.RenderTo("shared/pkg/jwt/jwt.go", g.resolvePaths().JWTDir+"/jwt.go", ctx); err != nil {
			return err
		}
	}

	// token_response.go — AuthUserResponse (auth enabled) + TokenResponse
	// (jwt endpoints exist).
	if ctx.AuthEnabled || len(ctx.JWTWithEndpoints) > 0 {
		if err := g.RenderTo("shared/pkg/response/token_response.go",
			g.resolvePaths().ResponseDir+"/token_response.go", ctx); err != nil {
			return err
		}
	}

	// token_dto.go + token_handler.go — only when at least one jwt def has
	// an endpoint set.
	if len(ctx.JWTWithEndpoints) > 0 {
		if err := g.RenderTo("shared/pkg/dto/token_dto.go",
			g.resolvePaths().DTODir+"/token_dto.go", ctx); err != nil {
			return err
		}
		if err := g.RenderTo("internal/api/handlers/token_handler.go",
			prefix+"internal/api/handlers/token_handler.go", ctx); err != nil {
			return err
		}
	}

	return nil
}

// frameworkName is the configured HTTP framework (default fiber).
func (g *Generator) frameworkName() string {
	if g.Config != nil && g.Config.Project.Framework != "" {
		return g.Config.Project.Framework
	}
	return "fiber"
}

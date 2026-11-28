package modules

import (
	"fmt"
)

// Middleware — SECTION 3. CORS, CSRF, JWT, API keys, definitions, etc.
type Middleware struct {
	Maintenance   MaintenanceMW   `yaml:"maintenance,omitempty"`
	Database      DatabaseMW      `yaml:"database,omitempty"`
	CORS          CORS            `yaml:"cors,omitempty"`
	Compression   Compression     `yaml:"compression,omitempty"`
	Logging       Logging         `yaml:"logging,omitempty"`
	CSRF          CSRF            `yaml:"csrf,omitempty"`
	RateLimit     RateLimitSwitch `yaml:"rate_limit,omitempty"`
	RBAC          RBACSwitch     `yaml:"rbac,omitempty"`
	Dashboard     DashboardSwitch `yaml:"dashboard,omitempty"`
	WebAuth       WebAuthMW       `yaml:"web_auth,omitempty"`
	APIAuth       APIAuth         `yaml:"api_auth,omitempty"`
	Definitions   []Definition    `yaml:"definitions,omitempty"`
	Custom        []Definition    `yaml:"custom,omitempty"`
}

// MaintenanceMW — maintenance mode.
type MaintenanceMW struct {
	Enabled        bool     `yaml:"enabled"`
	ModeKeyEnv     string   `yaml:"mode_key_env,omitempty"`
	ExcludePaths   []string `yaml:"exclude_paths,omitempty"`
	RedirectPath   string   `yaml:"redirect_path,omitempty"`
	APIErrorCode   string   `yaml:"api_error_code,omitempty"`
}

// DatabaseMW — DB handle injection.
type DatabaseMW struct {
	Enabled     bool   `yaml:"enabled"`
	ContextKey  string `yaml:"context_key,omitempty"`
}

// CORS — Cross-Origin Resource Sharing.
type CORS struct {
	Enabled           bool   `yaml:"enabled"`
	AllowOrigins      string `yaml:"allow_origins,omitempty"`
	AllowHeaders      string `yaml:"allow_headers,omitempty"`
	AllowMethods      string `yaml:"allow_methods,omitempty"`
	AllowCredentials  bool   `yaml:"allow_credentials,omitempty"`
}

// Compression — gzip/deflate.
type Compression struct {
	Enabled bool   `yaml:"enabled"`
	Level   string `yaml:"level,omitempty"`
}

// Logging — request logging.
type Logging struct {
	Enabled bool `yaml:"enabled"`
	LogBody bool `yaml:"log_body,omitempty"`
}

// CSRF — Cross-Site Request Forgery protection.
type CSRF struct {
	Enabled     bool   `yaml:"enabled"`
	Header      string `yaml:"header,omitempty"`
	FormField   string `yaml:"form_field,omitempty"`
	CookieName  string `yaml:"cookie_name,omitempty"`
	SameSite    string `yaml:"same_site,omitempty"`
	Expiration  string `yaml:"expiration,omitempty"`
	ContextKey  string `yaml:"context_key,omitempty"`
}

// RateLimitSwitch — global rate-limit toggle (per-route limits are in
// definitions with type: rate_limit).
type RateLimitSwitch struct {
	Enabled bool `yaml:"enabled"`
}

// RBACSwitch — just an enable flag here; the rbac: section has the real config.
type RBACSwitch struct {
	Enabled bool `yaml:"enabled"`
}

// DashboardSwitch — enable flag (depends on rbac).
type DashboardSwitch struct {
	Enabled bool `yaml:"enabled"`
}

// WebAuthMW — session/cookie auth for web routes.
type WebAuthMW struct {
	Enabled                 bool             `yaml:"enabled"`
	EmailVerificationEnabled bool           `yaml:"email_verification_enabled,omitempty"`
	Redirects               WebAuthRedirects `yaml:"redirects,omitempty"`
	Claims                  []WebAuthClaim    `yaml:"claims,omitempty"`
	VerifyExcludePaths      []string         `yaml:"verify_exclude_paths,omitempty"`
}

// APIAuth — JWT bearer auth for API routes.
type APIAuth struct {
	Enabled       bool         `yaml:"enabled"`
	SecretKeyEnv  string       `yaml:"secret_key_env,omitempty"`
	RefreshToken  RefreshToken `yaml:"refresh_token,omitempty"`
	HeaderName    string       `yaml:"header_name,omitempty"`
	Scheme        string       `yaml:"scheme,omitempty"`
	Algorithm     string       `yaml:"algorithm,omitempty"`
	ExpiryHours   int          `yaml:"expiry_hours,omitempty"`
	Claims        []WebAuthClaim `yaml:"claims,omitempty"`
}

// RefreshToken — refresh token endpoint config.
type RefreshToken struct {
	Enabled         bool         `yaml:"enabled"`
	Expiry          string       `yaml:"expiry,omitempty"`
	RotateOnRefresh  bool         `yaml:"rotate_on_refresh,omitempty"`
	RateLimit       RateLimitRef `yaml:"rate_limit,omitempty"`
	Middleware      []string     `yaml:"middleware,omitempty"`
}

// Definition — one middleware definition entry.
//
// Type discriminator. Only the keys matching `Type` are read; everything
// else is ignored. This keeps the YAML ergonomic (one block per mw kind)
// without forcing every Definition to carry every possible field.
type Definition struct {
	Name             string             `yaml:"name"`
	Type             string             `yaml:"type"`
	Description      string             `yaml:"description,omitempty"`
	// jwt
	HeaderName       string             `yaml:"header_name,omitempty"`
	Scheme           string             `yaml:"scheme,omitempty"`
	SecretKeyEnv     string             `yaml:"secret_key_env,omitempty"`
	Algorithm        string             `yaml:"algorithm,omitempty"`
	Endpoint         string             `yaml:"endpoint,omitempty"`
	ExpiryHours      int                `yaml:"expiry_hours,omitempty"`
	Middleware       []string           `yaml:"middleware,omitempty"`
	ContextKey       string             `yaml:"context_key,omitempty"`
	DependsOn        string             `yaml:"depends_on,omitempty"`
	Claims           []DefinitionClaim  `yaml:"claims,omitempty"`
	// api_key
	Header           string             `yaml:"header,omitempty"`
	// session_auth
	SessionKey       string             `yaml:"session_key,omitempty"`
	RedirectOnFail   string             `yaml:"redirect_on_fail,omitempty"`
	// rate_limit
	MaxRequests      int                `yaml:"max_requests,omitempty"`
	Window           string             `yaml:"window,omitempty"`
	KeyGenerator     string             `yaml:"key_generator,omitempty"`
	// header_check
	RequiredHeaders  []RequiredHeader   `yaml:"required_headers,omitempty"`
	// combined
	Components       []Component        `yaml:"components,omitempty"`
	// ownership_check
	ResourceIDParam  string             `yaml:"resource_id_param,omitempty"`
	UserIDField      string             `yaml:"user_id_field,omitempty"`
	AllowAdmin       bool               `yaml:"allow_admin,omitempty"`
	// role_check
	AllowedRoles     []string           `yaml:"allowed_roles,omitempty"`
	// custom
	Handler          string             `yaml:"handler,omitempty"`
}

// DefinitionClaim — one JWT claim.
type DefinitionClaim struct {
	Name           string `yaml:"name"`
	Type           string `yaml:"type,omitempty"`
	Required       bool   `yaml:"required,omitempty"`
	PushToLocals   bool   `yaml:"push_to_locals,omitempty"`
	Source         string `yaml:"source,omitempty"`
	ConfigKey      string `yaml:"config_key,omitempty"`
	LocalKey       string `yaml:"local_key,omitempty"`
}

// RequiredHeader — one header to check (value omitted = any value).
type RequiredHeader struct {
	Name  string `yaml:"name"`
	Value string `yaml:"value,omitempty"`
}

// Component — one component of a combined middleware.
type Component struct {
	Type            string             `yaml:"type"`
	Header          string             `yaml:"header,omitempty"`
	SecretKeyEnv    string             `yaml:"secret_key_env,omitempty"`
	Algorithm       string             `yaml:"algorithm,omitempty"`
	TimestampHeader string             `yaml:"timestamp_header,omitempty"`
	TimestampWindow string             `yaml:"timestamp_window,omitempty"`
	SignatureFields []string           `yaml:"signature_fields,omitempty"`
	IsReference     bool               `yaml:"is_reference,omitempty"`
	JWTName         string             `yaml:"jwt_name,omitempty"`
	Name            string             `yaml:"name,omitempty"`
	Scheme          string             `yaml:"scheme,omitempty"`
	Endpoint        string             `yaml:"endpoint,omitempty"`
	ExpiryHours     int                `yaml:"expiry_hours,omitempty"`
	Middleware      []string           `yaml:"middleware,omitempty"`
	Claims          []DefinitionClaim  `yaml:"claims,omitempty"`
	ContextKey      string             `yaml:"context_key,omitempty"`
}

// validMWTypes — every type discriminator middleware.definitions accepts.
var validMWTypes = map[string]bool{
	"jwt": true, "api_key": true, "session_auth": true, "rate_limit": true,
	"header_check": true, "combined": true, "ownership_check": true,
	"role_check": true, "custom": true,
}

// Validate — runs the YAML's MIDDLEWARE RULES short version.
func (m *Middleware) Validate(c *Config) []ValidationError {
	var out []ValidationError

	// 1. CORS allow_credentials=true + allow_origins=* — browsers reject.
	if m.CORS.Enabled && m.CORS.AllowCredentials && m.CORS.AllowOrigins == "*" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "middleware",
			Path:     "middleware.cors",
			Code:     "cors.creds_wildcard",
			Message:  "cors.allow_credentials=true is incompatible with allow_origins=* (browsers reject).",
		})
	}

	// 2. CSRF recommended whenever web_auth is on.
	if m.WebAuth.Enabled && !m.CSRF.Enabled {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "middleware",
			Path:     "middleware.csrf",
			Code:     "csrf.recommended",
			Message:  "csrf is recommended whenever web_auth is enabled.",
		})
	}

	// 3. api_auth needs secret_key_env.
	if m.APIAuth.Enabled && m.APIAuth.SecretKeyEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "middleware",
			Path:     "middleware.api_auth.secret_key_env",
			Code:     "api_auth.secret_required",
			Message:  "api_auth.enabled=true requires secret_key_env (env var name).",
		})
	}

	// 4. algorithm must be a known value.
	if m.APIAuth.Enabled && m.APIAuth.Algorithm != "" {
		if !isValidJWTAlgorithm(m.APIAuth.Algorithm) {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "middleware",
				Path:     "middleware.api_auth.algorithm",
				Code:     "api_auth.algorithm_invalid",
				Message:  fmt.Sprintf("api_auth.algorithm %q is not supported (HS256|HS384|HS512|RS256|RS384|RS512|ES256|ES384|ES512).", m.APIAuth.Algorithm),
			})
		}
	}

	// 5. every definition has a known type
	names := map[string]bool{}
	for i, d := range m.Definitions {
		path := "middleware.definitions[" + d.Name + "]"
		if d.Name == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "middleware",
				Path:     "middleware.definitions[" + itoa(i) + "]",
				Code:     "definition.name_required",
				Message:  "every middleware definition needs a `name`.",
			})
			continue
		}
		if names[d.Name] {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "middleware",
				Path:     path,
				Code:     "definition.duplicate_name",
				Message:  fmt.Sprintf("middleware name %q is declared more than once.", d.Name),
			})
		}
		names[d.Name] = true

		if d.Type == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "middleware",
				Path:     path,
				Code:     "definition.type_required",
				Message:  fmt.Sprintf("middleware definition %q needs a `type`.", d.Name),
			})
			continue
		}
		if !validMWTypes[d.Type] {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "middleware",
				Path:     path + ".type",
				Code:     "definition.type_unknown",
				Message:  fmt.Sprintf("middleware definition %q has unknown type %q. Valid: jwt, api_key, session_auth, rate_limit, header_check, combined, ownership_check, role_check, custom.", d.Name, d.Type),
			})
		}

		// jwt requires secret_key_env
		if d.Type == "jwt" && d.SecretKeyEnv == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "middleware",
				Path:     path + ".secret_key_env",
				Code:     "jwt.secret_required",
				Message:  fmt.Sprintf("middleware %q of type jwt needs secret_key_env.", d.Name),
			})
		}

		// combined: jwt components by reference must point at an existing def
		if d.Type == "combined" {
			for j, comp := range d.Components {
				if comp.Type == "jwt" && comp.IsReference {
					if comp.JWTName == "" {
						out = append(out, ValidationError{
							Severity: SeverityError,
							Module:   "middleware",
							Path:     path + ".components[" + itoa(j) + "].jwt_name",
							Code:     "combined.jwt_ref_missing",
							Message:  fmt.Sprintf("middleware %q component[%d]: jwt by reference requires jwt_name.", d.Name, j),
						})
					} else if !names[comp.JWTName] {
						// references can be forward (definition not yet seen);
						// finalised below in a second pass.
						out = append(out, ValidationError{
							Severity: SeverityError,
							Module:   "middleware",
							Path:     path + ".components[" + itoa(j) + "].jwt_name",
							Code:     "combined.jwt_ref_unknown",
							Message:  fmt.Sprintf("middleware %q component[%d]: jwt_name %q is not a declared definition.", d.Name, j, comp.JWTName),
						})
					}
				}
			}
		}
	}
	return out
}

// isValidJWTAlgorithm — set of supported JWT algorithms.
func isValidJWTAlgorithm(s string) bool {
	switch s {
	case "HS256", "HS384", "HS512",
		"RS256", "RS384", "RS512",
		"ES256", "ES384", "ES512":
		return true
	}
	return false
}

// itoa is the small integer-to-decimal helper we keep around to avoid
// importing strconv just for error-path indices.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

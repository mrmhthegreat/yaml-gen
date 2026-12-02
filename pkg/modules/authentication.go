package modules

import (
	"fmt"
)

// Authentication — SECTION 2. Login, register, OTP, social, web auth.
type Authentication struct {
	Enabled            bool                      `yaml:"enabled"`
	Identifier         Identifier                `yaml:"identifier,omitempty"`
	EmailPassword      EmailPassword             `yaml:"email_password,omitempty"`
	EmailVerification  EmailVerification         `yaml:"email_verification,omitempty"`
	SocialAuth         map[string]SocialProvider `yaml:"social_auth,omitempty"`
	WebAuth            WebAuth                   `yaml:"web_auth,omitempty"`
	Logout             Logout                    `yaml:"logout,omitempty"`
	RegisterMiddleware []string                  `yaml:"register_middleware,omitempty"`
}

// Identifier — login methods + register fields.
type Identifier struct {
	LoginMethods   []LoginMethod   `yaml:"login_methods,omitempty"`
	RegisterFields []RegisterField `yaml:"register_fields,omitempty"`
	NamePool       []string        `yaml:"name_pool,omitempty"`
}

// LoginMethod — one login mechanism (email / username / composite).
type LoginMethod struct {
	Field            string       `yaml:"field"`
	Enabled          bool         `yaml:"enabled"`
	RepositoryMethod string       `yaml:"repository_method"`
	Validation       string       `yaml:"validation,omitempty"`
	ErrorMessage     string       `yaml:"error_message,omitempty"`
	JSONField        string       `yaml:"json_field,omitempty"`
	RateLimit        RateLimitRef `yaml:"rate_limit,omitempty"`
	Middleware       []string     `yaml:"middleware,omitempty"`
}

// RegisterField — one sign-up field (regular or file_upload).
type RegisterField struct {
	Field           string  `yaml:"field"`
	Type            string  `yaml:"type,omitempty"`
	DTOType         string  `yaml:"dto_type,omitempty"`
	Required        bool    `yaml:"required,omitempty"`
	Unique          bool    `yaml:"unique,omitempty"`
	Validation      string  `yaml:"validation,omitempty"`
	RepositoryCheck *string `yaml:"repository_check,omitempty"`
	Sensitive       bool    `yaml:"sensitive,omitempty"`
	// file upload
	FileUpload      bool     `yaml:"file_upload,omitempty"`
	FormField       string   `yaml:"form_field,omitempty"`
	ModelField      string   `yaml:"model_field,omitempty"`
	MaxSizeMB       int      `yaml:"max_size_mb,omitempty"`
	AllowedTypes    []string `yaml:"allowed_types,omitempty"`
	StoragePath     string   `yaml:"storage_path,omitempty"`
	FilenamePattern string   `yaml:"filename_pattern,omitempty"`
}

// EmailPassword — local password auth.
type EmailPassword struct {
	Enabled            bool               `yaml:"enabled"`
	BcryptCost         int                `yaml:"bcrypt_cost,omitempty"`
	PasswordValidation PasswordValidation `yaml:"password_validation,omitempty"`
	ForgotPassword     ForgotPassword     `yaml:"forgot_password,omitempty"`
	ChangePassword     ChangePassword     `yaml:"change_password,omitempty"`
}

// PasswordValidation — enforced password rules.
type PasswordValidation struct {
	MinLength        int  `yaml:"min_length,omitempty"`
	RequireUppercase bool `yaml:"require_uppercase,omitempty"`
	RequireLowercase bool `yaml:"require_lowercase,omitempty"`
	RequireNumber    bool `yaml:"require_number,omitempty"`
	RequireSpecial   bool `yaml:"require_special,omitempty"`
}

// ForgotPassword — reset flow.
type ForgotPassword struct {
	Enabled          bool         `yaml:"enabled"`
	OTPExpiry        string       `yaml:"otp_expiry,omitempty"`
	RepositoryMethod string       `yaml:"repository_method,omitempty"`
	IdentifierField  string       `yaml:"identifier_field,omitempty"`
	RateLimit        RateLimitRef `yaml:"rate_limit,omitempty"`
	Middleware       []string     `yaml:"middleware,omitempty"`
}

// ChangePassword — change password flow.
type ChangePassword struct {
	Enabled            bool         `yaml:"enabled"`
	RequireOldPassword bool         `yaml:"require_old_password,omitempty"`
	RateLimit          RateLimitRef `yaml:"rate_limit,omitempty"`
	Middleware         []string     `yaml:"middleware,omitempty"`
}

// EmailVerification — email OTP verification.
type EmailVerification struct {
	Enabled               bool         `yaml:"enabled"`
	RequireOnRegistration bool         `yaml:"require_on_registration,omitempty"`
	OTPLength             int          `yaml:"otp_length,omitempty"`
	OTPExpiry             string       `yaml:"otp_expiry,omitempty"`
	RateLimit             RateLimitRef `yaml:"rate_limit,omitempty"`
	Middleware            []string     `yaml:"middleware,omitempty"`
}

// SocialProvider — one OAuth provider (google, facebook).
type SocialProvider struct {
	Enabled          bool            `yaml:"enabled"`
	ClientIDEnv      string          `yaml:"client_id_env,omitempty"`
	ClientSecretEnv  string          `yaml:"client_secret_env,omitempty"`
	RedirectURLEnv   string          `yaml:"redirect_url_env,omitempty"`
	SuccessRedirect  string          `yaml:"success_redirect,omitempty"`
	RepositoryMethod string          `yaml:"repository_method,omitempty"`
	FieldMapping     []FieldMap      `yaml:"field_mapping,omitempty"`
	Endpoints        SocialEndpoints `yaml:"endpoints,omitempty"`
}

// FieldMap — one OAuth field → model field copy.
type FieldMap struct {
	Source   string `yaml:"source"`
	Target   string `yaml:"target"`
	Required bool   `yaml:"required,omitempty"`
}

// SocialEndpoints — API + web endpoints per provider.
type SocialEndpoints struct {
	API SocialEndpointAPI `yaml:"api,omitempty"`
	Web SocialEndpointWeb `yaml:"web,omitempty"`
}

// SocialEndpointAPI — ID-token endpoint (mobile).
type SocialEndpointAPI struct {
	Enabled bool `yaml:"enabled"`
}

// SocialEndpointWeb — OAuth2 redirect flow (browser).
type SocialEndpointWeb struct {
	Enabled      bool   `yaml:"enabled"`
	CallbackPath string `yaml:"callback_path,omitempty"`
}

// WebAuth — server-rendered pages (HTMX / forms).
type WebAuth struct {
	Enabled            bool             `yaml:"enabled"`
	Endpoints          WebAuthEndpoints `yaml:"endpoints,omitempty"`
	Redirects          WebAuthRedirects `yaml:"redirects,omitempty"`
	Claims             []WebAuthClaim   `yaml:"claims,omitempty"`
	VerifyExcludePaths []string         `yaml:"verify_exclude_paths,omitempty"`
}

// WebAuthEndpoints — one per page.
type WebAuthEndpoints struct {
	BasePath       string          `yaml:"base_path,omitempty"`
	Login          WebAuthEndpoint `yaml:"login,omitempty"`
	Signup         WebAuthEndpoint `yaml:"signup,omitempty"`
	Logout         WebAuthEndpoint `yaml:"logout,omitempty"`
	VerifyEmail    WebAuthEndpoint `yaml:"verify_email,omitempty"`
	ForgotPassword WebAuthEndpoint `yaml:"forgot_password,omitempty"`
	ResetPassword  WebAuthEndpoint `yaml:"reset_password,omitempty"`
}

// WebAuthEndpoint — single page with optional middleware + rate-limit.
type WebAuthEndpoint struct {
	Enabled    bool         `yaml:"enabled"`
	Middleware []string     `yaml:"middleware,omitempty"`
	RateLimit  RateLimitRef `yaml:"rate_limit,omitempty"`
}

// WebAuthRedirects — where to send users.
type WebAuthRedirects struct {
	Login       string `yaml:"login,omitempty"`
	VerifyEmail string `yaml:"verify_email,omitempty"`
	ServerError string `yaml:"server_error,omitempty"`
}

// WebAuthClaim — extra User-model claim pushed into fiber.Locals.
type WebAuthClaim struct {
	Name         string `yaml:"name"`
	Type         string `yaml:"type"`
	PushToLocals bool   `yaml:"push_to_locals,omitempty"`
}

// Logout — logout endpoint toggle.
type Logout struct {
	Enabled     bool `yaml:"enabled"`
	ClearTokens bool `yaml:"clear_tokens,omitempty"`
}

// RateLimitRef — {enabled, name} reference to a middleware.definitions
// entry of type: rate_limit.
type RateLimitRef struct {
	Enabled bool   `yaml:"enabled"`
	Name    string `yaml:"name,omitempty"`
}

// Validate — runs every cross-check the YAML QUICK REFERENCE lists.
func (a *Authentication) Validate(c *Config) []ValidationError {
	var out []ValidationError
	if !a.Enabled {
		return out
	}

	// 1. At least ONE login_method must be enabled.
	anyLogin := false
	for _, m := range a.Identifier.LoginMethods {
		if m.Enabled {
			anyLogin = true
		}
	}
	if !anyLogin {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "authentication",
			Path:     "authentication.identifier.login_methods",
			Code:     "auth.no_login_method",
			Message:  "at least one login_method must have enabled: true.",
		})
	}

	// 2. Composite login fields (email_or_username) REQUIRE json_field.
	for _, m := range a.Identifier.LoginMethods {
		if !m.Enabled {
			continue
		}
		if m.Field == "email_or_username" || m.Field == "username_or_email" {
			if m.JSONField == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "authentication",
					Path:     "authentication.identifier.login_methods[" + m.Field + "].json_field",
					Code:     "auth.composite_missing_json_field",
					Message:  fmt.Sprintf("composite field %q requires json_field (the JSON body key the client sends).", m.Field),
				})
			}
		}
	}

	// 3. email_verification / forgot_password require root email.enabled.
	if a.EmailVerification.Enabled && (c.Email == nil || !c.Email.Enabled) {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "authentication",
			Path:     "authentication.email_verification",
			Code:     "auth.requires_email",
			Message:  "email_verification.enabled=true requires root email.enabled=true (else ABORT).",
		})
	}
	if a.EmailPassword.ForgotPassword.Enabled && (c.Email == nil || !c.Email.Enabled) {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "authentication",
			Path:     "authentication.email_password.forgot_password",
			Code:     "auth.requires_email",
			Message:  "email_password.forgot_password.enabled=true requires root email.enabled=true (else ABORT).",
		})
	}

	// 4. web_auth requires session.enabled.
	if a.WebAuth.Enabled && (c.Session == nil || !c.Session.Enabled) {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "authentication",
			Path:     "authentication.web_auth",
			Code:     "auth.requires_session",
			Message:  "web_auth.enabled=true requires root session.enabled=true (else ABORT).",
		})
	}

	// 5. social web endpoints require session.enabled.
	for name, p := range a.SocialAuth {
		if !p.Enabled {
			continue
		}
		if p.Endpoints.Web.Enabled && (c.Session == nil || !c.Session.Enabled) {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "authentication",
				Path:     "authentication.social_auth." + name + ".endpoints.web",
				Code:     "auth.requires_session",
				Message:  fmt.Sprintf("social_auth.%s.endpoints.web.enabled=true requires session.enabled=true (else ABORT).", name),
			})
		}
	}

	// 6. any register_field with file_upload=true requires storage.enabled.
	storageOK := c.Storage != nil && c.Storage.Enabled
	for _, rf := range a.Identifier.RegisterFields {
		if rf.FileUpload && !storageOK {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "authentication",
				Path:     "authentication.identifier.register_fields[" + rf.Field + "]",
				Code:     "auth.file_upload_no_storage",
				Message:  fmt.Sprintf("register_field %q has file_upload=true but storage.enabled is false — runtime panic.", rf.Field),
			})
		}
	}

	// 7. unique register_fields MUST give repository_check.
	for _, rf := range a.Identifier.RegisterFields {
		if rf.Unique && rf.RepositoryCheck == nil {
			out = append(out, ValidationError{
				Severity: SeverityWarning,
				Module:   "authentication",
				Path:     "authentication.identifier.register_fields[" + rf.Field + "]",
				Code:     "auth.unique_no_check",
				Message:  fmt.Sprintf("register_field %q is unique=true but has no repository_check — uniqueness is not enforced at registration.", rf.Field),
			})
		}
	}

	// 8. omitempty validate required for optional fields.
	for _, rf := range a.Identifier.RegisterFields {
		if !rf.Required && rf.Validation != "" && !contains(rf.Validation, "omitempty") {
			out = append(out, ValidationError{
				Severity: SeverityWarning,
				Module:   "authentication",
				Path:     "authentication.identifier.register_fields[" + rf.Field + "]",
				Code:     "auth.optional_no_omitempty",
				Message:  fmt.Sprintf("register_field %q is required=false but its validation tag lacks 'omitempty' — empty values will fail validation.", rf.Field),
			})
		}
	}

	return out
}

// contains is a small helper since strings.Contains requires a string + substring.
func contains(s, sub string) bool {
	if sub == "" {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

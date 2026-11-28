package modules

// Session — cookie-based sessions for server-rendered pages.
type Session struct {
        Enabled            bool   `yaml:"enabled"`
        SecretKeyEnv       string `yaml:"secret_key_env,omitempty"`
        CookiesSecretEnv   string `yaml:"cookies_secret_env,omitempty"`
        CookiesSecretKeyEnv string `yaml:"cookies_secret_key_env,omitempty"`
        CookieHTTPOnly     bool   `yaml:"cookie_http_only,omitempty"`
        CookieSecure       bool   `yaml:"cookie_secure,omitempty"`
        CookieSameSite     string `yaml:"cookie_same_site,omitempty"` // Lax | Strict | None | Disabled
        Expiration         string `yaml:"expiration,omitempty"`
        StoreContextKey   string `yaml:"store_context_key,omitempty"`
}

// Validate ensures secret_key_env is set when enabled (web_auth depends on it).
func (s *Session) Validate(c *Config) []ValidationError {
        var out []ValidationError
        if !s.Enabled {
                return out
        }
        if s.SecretKeyEnv == "" {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:  "session",
                        Path:    "session.secret_key_env",
                        Code:    "session.secret_required",
                        Message: "session.enabled=true requires secret_key_env (env var name holding the session secret).",
                })
        }
        // Production hardening recommendation
        if !s.CookieSecure {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:  "session",
                        Path:    "session.cookie_secure",
                        Code:    "session.insecure_cookie",
                        Message: "session.cookie_secure is false — set TRUE in production (HTTPS only).",
                })
        }
        return out
}

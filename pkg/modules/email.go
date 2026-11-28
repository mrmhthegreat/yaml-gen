package modules

// Email — SMTP outgoing mail sender. Required by email_verification,
// forgot_password, and IMAP send endpoints.
type Email struct {
	Enabled         bool   `yaml:"enabled"`
	SMTPHostEnv     string `yaml:"smtp_host_env,omitempty"`
	SMTPPortEnv     string `yaml:"smtp_port_env,omitempty"`
	SMTPUserEnv     string `yaml:"smtp_user_env,omitempty"`
	SMTPPasswordEnv string `yaml:"smtp_password_env,omitempty"`
}

// Validate ensures every env var name is set when email is enabled.
func (e *Email) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !e.Enabled {
		return out
	}
	if e.SMTPHostEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "email",
			Path:     "email.smtp_host_env",
			Code:     "email.host_required",
			Message:  "email.enabled=true requires smtp_host_env (env var name).",
		})
	}
	if e.SMTPPortEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "email",
			Path:     "email.smtp_port_env",
			Code:     "email.port_required",
			Message:  "email.enabled=true requires smtp_port_env (env var name).",
		})
	}
	if e.SMTPUserEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "email",
			Path:     "email.smtp_user_env",
			Code:     "email.user_required",
			Message:  "email.enabled=true requires smtp_user_env (env var name).",
		})
	}
	if e.SMTPPasswordEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "email",
			Path:     "email.smtp_password_env",
			Code:     "email.password_required",
			Message:  "email.enabled=true requires smtp_password_env (env var name).",
		})
	}
	return out
}

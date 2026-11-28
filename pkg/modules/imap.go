package modules

import (
        "fmt"
)

// IMAP — SECTION 7. Incoming mail fetcher + REST + web dashboard.
type IMAP struct {
        Enabled          bool              `yaml:"enabled"`
        HostEnv          string            `yaml:"host_env,omitempty"`
        PortEnv          string            `yaml:"port_env,omitempty"`
        UserEnv          string            `yaml:"user_env,omitempty"`
        PasswordEnv      string            `yaml:"password_env,omitempty"`
        UseSSL           bool              `yaml:"use_ssl,omitempty"`
        Mailbox          string            `yaml:"mailbox,omitempty"`
        FetchInterval    string            `yaml:"fetch_interval,omitempty"`
        MarkAsRead       bool              `yaml:"mark_as_read,omitempty"`
        MaxEmailsPerFetch int              `yaml:"max_emails_per_fetch,omitempty"`
        FetchSent        bool              `yaml:"fetch_sent,omitempty"`
        Controller       IMAPController    `yaml:"controller,omitempty"`
        WebDashboard    *WebDashboard     `yaml:"web_dashboard,omitempty"`
}

// IMAPController — REST API endpoints.
type IMAPController struct {
        Enabled          bool              `yaml:"enabled"`
        AutoGenerateAll bool               `yaml:"auto_generate_all,omitempty"`
        Middleware       []string          `yaml:"middleware,omitempty"`
        BasePath         string            `yaml:"base_path,omitempty"`
        Tag              string            `yaml:"tag,omitempty"`
        GetEmailsList    *IMAPEndpoint      `yaml:"GetEmailsList,omitempty"`
        GetEmailDetail   *IMAPEndpoint      `yaml:"GetEmailDetail,omitempty"`
        SendEmail        *IMAPEndpoint      `yaml:"SendEmail,omitempty"`
        MarkEmailRead    *IMAPEndpoint      `yaml:"MarkEmailRead,omitempty"`
        RefreshEmails    *IMAPEndpoint      `yaml:"RefreshEmails,omitempty"`
}

// IMAPEndpoint — one IMAP endpoint.
type IMAPEndpoint struct {
        Enabled    bool     `yaml:"enabled"`
        Middleware []string `yaml:"middleware,omitempty"`
}

// Validate — prerequisites from SECTION 7.
func (i *IMAP) Validate(c *Config) []ValidationError {
        var out []ValidationError
        if !i.Enabled {
                return out
        }

        // 1. authentication MUST be enabled (emails are bound to users).
        if c.Authentication == nil || !c.Authentication.Enabled {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "imap",
                        Path:     "imap",
                        Code:     "imap.requires_auth",
                        Message:  "imap.enabled=true requires authentication.enabled=true.",
                })
        }

        // 2. user_model_name MUST exist.
        if c.findModel(c.Project.UserModelName) == nil {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "imap",
                        Path:     "imap",
                        Code:     "imap.user_model_missing",
                        Message:  fmt.Sprintf("imap.enabled=true requires project.user_model_name %q to match a model.", c.Project.UserModelName),
                })
        }

        // 3. rbac MUST be true when controller or web_dashboard are on (warning).
        rbacOn := c.RBAC != nil && c.RBAC.Enabled
        if (i.Controller.Enabled || (i.WebDashboard != nil && i.WebDashboard.Enabled)) && !rbacOn {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "imap",
                        Path:     "imap.controller",
                        Code:     "imap.no_rbac",
                        Message:  "imap.controller/web_dashboard enabled but rbac.enabled is false — recommended to enable RBAC.",
                })
        }

        // 4. controller auto_generate_all=true requires non-empty middleware.
        if i.Controller.Enabled && i.Controller.AutoGenerateAll && len(i.Controller.Middleware) == 0 {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "imap",
                        Path:     "imap.controller.middleware",
                        Code:     "imap.no_middleware",
                        Message:  "imap.controller.auto_generate_all=true requires non-empty middleware (must provide user_id).",
                })
        }

        // 5. web_dashboard enabled but pages need fetch_sent for the sent page.
        if i.WebDashboard != nil && i.WebDashboard.Enabled && !i.FetchSent {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "imap",
                        Path:     "imap.fetch_sent",
                        Code:     "imap.sent_page_no_data",
                        Message:  "web_dashboard enabled but fetch_sent is false — the dashboard 'sent' page will be empty.",
                })
        }

        return out
}

package modules

// FCM — SECTION 10. Firebase Cloud Messaging push.
type FCM struct {
	Enabled           bool             `yaml:"enabled"`
	CredentialsPathEnv string           `yaml:"credentials_path_env,omitempty"`
	ProjectIDEnv       string           `yaml:"project_id_env,omitempty"`
	SaveToDatabase    bool              `yaml:"save_to_database,omitempty"`
	AdminTopicEnv     string            `yaml:"admin_topic_env,omitempty"`
	WebDashboard      *WebDashboard     `yaml:"web_dashboard,omitempty"`
	Controller        *FCMController    `yaml:"controller,omitempty"`
}

// FCMController — REST endpoints for FCM.
type FCMController struct {
	Enabled          bool                `yaml:"enabled,omitempty"`
	AutoGenerateAll  bool                `yaml:"auto_generate_all,omitempty"`
	Middleware        []string            `yaml:"middleware,omitempty"`
	BasePath         string               `yaml:"base_path,omitempty"`
	SendFCM           IMAPEndpoint        `yaml:"SendFCM,omitempty"`
	SubscribeToTopic  IMAPEndpoint        `yaml:"SubscribeToTopic,omitempty"`
	GetUsersWithTokens *IMAPEndpoint      `yaml:"GetUsersWithTokens,omitempty"`
}

// Validate — FCM prerequisites (SECTION 10).
func (f *FCM) Validate(c *Config) []ValidationError {
	var out []ValidationError
	if !f.Enabled {
		return out
	}

	// 1. credentials_path_env + project_id_env are COMPULSORY.
	if f.CredentialsPathEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "fcm",
			Path:     "fcm.credentials_path_env",
			Code:     "fcm.credentials_required",
			Message:  "fcm.enabled=true requires credentials_path_env (env var → Firebase service-account JSON path).",
		})
	}
	if f.ProjectIDEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "fcm",
			Path:     "fcm.project_id_env",
			Code:     "fcm.project_id_required",
			Message:  "fcm.enabled=true requires project_id_env (env var → Firebase project ID).",
		})
	}

	// 2. FCM admin endpoints (SendFCM, GetUsersWithTokens) require rbac.enabled.
	rbacOn := c.RBAC != nil && c.RBAC.Enabled
	if f.Controller != nil && f.Controller.Enabled {
		if f.Controller.SendFCM.Enabled && !rbacOn {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "fcm",
				Path:     "fcm.controller.SendFCM",
				Code:     "fcm.send_needs_rbac",
				Message:  "SendFCM endpoint requires rbac.enabled=true (RBAC REQUIRED).",
			})
		}
		if f.Controller.GetUsersWithTokens != nil && f.Controller.GetUsersWithTokens.Enabled && !rbacOn {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "fcm",
				Path:     "fcm.controller.GetUsersWithTokens",
				Code:     "fcm.users_needs_rbac",
				Message:  "GetUsersWithTokens endpoint requires rbac.enabled=true (RBAC REQUIRED).",
			})
		}
	}
	return out
}

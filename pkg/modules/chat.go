package modules

import (
	"fmt"
)

// Chat — SECTION 9. REST chat; realtime delivery lives in SECTION 12.
type Chat struct {
	Enabled         bool            `yaml:"enabled"`
	Modes           ChatModes       `yaml:"modes,omitempty"`
	RealtimeEnabled bool            `yaml:"realtime_enabled,omitempty"`
	Models          *ChatModels     `yaml:"models,omitempty"`
	Repository      *ChatRepository `yaml:"repository,omitempty"`
	Controller      *ChatController `yaml:"controller,omitempty"`
	WebDashboard    *WebDashboard   `yaml:"web_dashboard,omitempty"`
}

// ChatModes — conversation types.
type ChatModes struct {
	Support    bool `yaml:"support,omitempty"`
	UserToUser bool `yaml:"user_to_user,omitempty"`
}

// ChatModels — extra fields/relations on conversation + message.
type ChatModels struct {
	Conversation *ChatModelCfg `yaml:"conversation,omitempty"`
	Message      *ChatModelCfg `yaml:"message,omitempty"`
}

// ChatModelCfg — extra model config.
type ChatModelCfg struct {
	Enabled    bool             `yaml:"enabled,omitempty"`
	Timestamps bool             `yaml:"timestamps,omitempty"`
	SoftDelete bool             `yaml:"soft_delete,omitempty"`
	Fields     []map[string]any `yaml:"fields,omitempty"`
	Relations  []map[string]any `yaml:"relations,omitempty"`
	Indexes    []map[string]any `yaml:"indexes,omitempty"`
}

// ChatRepository — repository-level overrides.
type ChatRepository struct {
	SearchFields  map[string][]string `yaml:"search_fields,omitempty"`
	DefaultSort   map[string]SortCfg  `yaml:"default_sort,omitempty"`
	Pagination    *ChatPagination     `yaml:"pagination,omitempty"`
	CustomMethods []ChatCustomMethod  `yaml:"custom_methods,omitempty"`
}

// SortCfg — sort direction per model.
type SortCfg struct {
	Field string `yaml:"field"`
	Order string `yaml:"order"`
}

// ChatPagination — list pagination defaults.
type ChatPagination struct {
	DefaultLimit int `yaml:"default_limit,omitempty"`
	MaxLimit     int `yaml:"max_limit,omitempty"`
}

// ChatCustomMethod — extra interface-method stub.
type ChatCustomMethod struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
}

// ChatController — REST controller.
type ChatController struct {
	Enabled            bool                                 `yaml:"enabled,omitempty"`
	BasePath           string                               `yaml:"base_path,omitempty"`
	Middleware         []string                             `yaml:"middleware,omitempty"`
	AutoGenerateRoutes bool                                 `yaml:"auto_generate_routes,omitempty"`
	Endpoints          map[string]ChatEndpoint              `yaml:"endpoints,omitempty"`
	Validation         map[string]map[string]map[string]any `yaml:"validation,omitempty"`
}

// ChatEndpoint — one chat endpoint.
type ChatEndpoint struct {
	Enabled    bool     `yaml:"enabled"`
	Middleware []string `yaml:"middleware,omitempty"`
}

// Validate — chat prerequisites.
func (ch *Chat) Validate(c *Config) []ValidationError {
	var out []ValidationError
	if !ch.Enabled {
		return out
	}

	// 1. authentication MUST be enabled.
	if c.Authentication == nil || !c.Authentication.Enabled {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "chat",
			Path:     "chat",
			Code:     "chat.requires_auth",
			Message:  "chat.enabled=true requires authentication.enabled=true.",
		})
	}

	// 2. user_model_name MUST match a model.
	if c.findModel(c.Project.UserModelName) == nil {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "chat",
			Path:     "chat",
			Code:     "chat.user_model_missing",
			Message:  fmt.Sprintf("chat.enabled=true requires project.user_model_name %q to match a model.", c.Project.UserModelName),
		})
	}

	// 3. auto_generate_routes + empty middleware → ERROR + controller disabled.
	if ch.Controller != nil && ch.Controller.Enabled && ch.Controller.AutoGenerateRoutes && len(ch.Controller.Middleware) == 0 {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "chat",
			Path:     "chat.controller.middleware",
			Code:     "chat.no_middleware",
			Message:  "chat.controller.auto_generate_routes=true REQUIRES non-empty middleware, or the controller is disabled.",
		})
	}

	// 4. realtime_enabled but websocket.enabled=false → just REST.
	wsOn := c.WebSocket != nil && c.WebSocket.Enabled
	if ch.RealtimeEnabled && !wsOn {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "chat",
			Path:     "chat.realtime_enabled",
			Code:     "chat.no_websocket",
			Message:  "chat.realtime_enabled=true but websocket.enabled is false — chat falls back to REST only.",
		})
	}

	// 5. support mode needs rbac.enabled AND realtime_enabled.
	if ch.Modes.Support {
		rbacOn := c.RBAC != nil && c.RBAC.Enabled
		if !rbacOn || !ch.RealtimeEnabled {
			out = append(out, ValidationError{
				Severity: SeverityWarning,
				Module:   "chat",
				Path:     "chat.modes.support",
				Code:     "chat.support_incomplete",
				Message:  "chat.modes.support=true requires rbac.enabled=true AND chat.realtime_enabled=true — support routes will be skipped.",
			})
		}
	}
	return out
}

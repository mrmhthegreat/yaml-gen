package modules

import (
        "fmt"
)

// Notifications — SECTION 11. In-app notification system.
type Notifications struct {
        Enabled     bool                          `yaml:"enabled"`
        Model       *NotificationModel             `yaml:"model,omitempty"`
        Repository  *NotificationRepository        `yaml:"repository,omitempty"`
        Controller  *NotificationController         `yaml:"controller,omitempty"`
        WebSocket   *NotificationWebSocket        `yaml:"websocket,omitempty"`
        Push        *NotificationPush              `yaml:"push,omitempty"`
        Triggers    []NotificationTrigger          `yaml:"triggers,omitempty"`
}

// NotificationModel — extra fields/relations on the auto-injected model.
type NotificationModel struct {
        Timestamps  bool                  `yaml:"timestamps,omitempty"`
        SoftDelete   bool                  `yaml:"soft_delete,omitempty"`
        Fields       []map[string]any      `yaml:"fields,omitempty"`
        Relations    []map[string]any      `yaml:"relations,omitempty"`
}

// NotificationRepository — extra repo methods.
type NotificationRepository struct {
        CustomMethods []ChatCustomMethod `yaml:"custom_methods,omitempty"`
        Pagination    *ChatPagination    `yaml:"pagination,omitempty"`
}

// NotificationController — REST endpoints.
type NotificationController struct {
        Enabled          bool                            `yaml:"enabled,omitempty"`
        AutoGenerateAll   bool                            `yaml:"auto_generate_all,omitempty"`
        BasePath         string                           `yaml:"base_path,omitempty"`
        Middleware        []string                         `yaml:"middleware,omitempty"`
        Endpoints         map[string]IMAPEndpoint          `yaml:"endpoints,omitempty"`
}

// NotificationWebSocket — websocket delivery toggle.
type NotificationWebSocket struct {
        Enabled bool `yaml:"enabled"`
}

// NotificationPush — FCM push toggle.
type NotificationPush struct {
        Enabled  bool           `yaml:"enabled"`
        Triggers []PushTrigger  `yaml:"triggers,omitempty"`
}

// NotificationTrigger — event-driven auto-creation of notifications.
type NotificationTrigger struct {
        Event        string                 `yaml:"event"`
        Condition    string                 `yaml:"condition,omitempty"` // always | receiver_offline | custom
        Enabled      *bool                  `yaml:"enabled,omitempty"`    // nil = default true
        Notification *TriggerNotification   `yaml:"notification,omitempty"`
}

// TriggerNotification — the notification to create when a trigger fires.
type TriggerNotification struct {
        Type              string `yaml:"type"`
        TitleTemplate     string `yaml:"title_template"`
        MessageTemplate   string `yaml:"message_template"`
        ReferenceType     string `yaml:"reference_type,omitempty"`
        ReferenceIDField  string `yaml:"reference_id_field,omitempty"`
}

// PushTrigger — one push trigger inside notifications.push.triggers.
type PushTrigger struct {
        Event     string `yaml:"event"`
        Condition string `yaml:"condition,omitempty"` // always | user_offline | custom
}

// Validate — notifications prerequisites (SECTION 11).
func (n *Notifications) Validate(c *Config) []ValidationError {
        var out []ValidationError
        if !n.Enabled {
                return out
        }

        // 1. user_model_name MUST exist.
        if c.findModel(c.Project.UserModelName) == nil {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "notifications",
                        Path:     "notifications",
                        Code:     "notifications.user_model_missing",
                        Message:  fmt.Sprintf("notifications.enabled=true requires project.user_model_name %q to match a model (fatal otherwise).", c.Project.UserModelName),
                })
        }

        // 2. websocket.enabled MUST be true if notifications.websocket.enabled = true.
        if n.WebSocket != nil && n.WebSocket.Enabled {
                wsOn := c.WebSocket != nil && c.WebSocket.Enabled
                if !wsOn {
                        out = append(out, ValidationError{
                                Severity: SeverityError,
                                Module:   "notifications",
                                Path:     "notifications.websocket",
                                Code:     "notifications.no_websocket",
                                Message:  "notifications.websocket.enabled=true requires websocket.enabled=true (fatal otherwise).",
                        })
                }
        }

        // 3. fcm.enabled MUST be true if notifications.push.enabled = true.
        if n.Push != nil && n.Push.Enabled {
                fcmOn := c.FCM != nil && c.FCM.Enabled
                if !fcmOn {
                        out = append(out, ValidationError{
                                Severity: SeverityError,
                                Module:   "notifications",
                                Path:     "notifications.push",
                                Code:     "notifications.no_fcm",
                                Message:  "notifications.push.enabled=true requires fcm.enabled=true (fatal otherwise).",
                        })
                }
        }

        // 4. controller.auto_generate_all=true + empty middleware.
        if n.Controller != nil && n.Controller.Enabled && n.Controller.AutoGenerateAll && len(n.Controller.Middleware) == 0 {
                out = append(out, ValidationError{
                        Severity: SeverityError,
                        Module:   "notifications",
                        Path:     "notifications.controller.middleware",
                        Code:     "notifications.no_middleware",
                        Message:  "notifications.controller.auto_generate_all=true requires non-empty middleware.",
                })
        }
        return out
}

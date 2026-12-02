package modules

import (
	"fmt"
)

// WebSocket — SECTION 12. Real-time hub, presence, rooms, events.
type WebSocket struct {
	Enabled     bool              `yaml:"enabled"`
	HandlerType string            `yaml:"handler_type"` // unified | dedicated
	Unified     *UnifiedConfig    `yaml:"unified,omitempty"`
	Dedicated   *DedicatedConfig  `yaml:"dedicated,omitempty"`
	Connection  *ConnectionConfig `yaml:"connection,omitempty"`
	Presence    *PresenceConfig   `yaml:"presence,omitempty"`
	Hub         *HubConfig        `yaml:"hub,omitempty"`
	Events      []WSEvent         `yaml:"events,omitempty"`
	Rooms       *RoomsConfig      `yaml:"rooms,omitempty"`
}

// UnifiedConfig — one hub, one endpoint pair.
type UnifiedConfig struct {
	APIRoute WSRoute `yaml:"api_route,omitempty"`
	WebRoute WSRoute `yaml:"web_route,omitempty"`
}

// WSRoute — one websocket route.
type WSRoute struct {
	Enabled    bool     `yaml:"enabled,omitempty"`
	Path       string   `yaml:"path,omitempty"`
	Middleware []string `yaml:"middleware,omitempty"`
}

// DedicatedConfig — separate hub + route per feature.
type DedicatedConfig struct {
	APIRoutes map[string]WSRoute `yaml:"api_routes,omitempty"`
	WebRoutes map[string]WSRoute `yaml:"web_routes,omitempty"`
}

// ConnectionConfig — connection tuning.
type ConnectionConfig struct {
	ReadBufferSize   int `yaml:"read_buffer_size,omitempty"`
	WriteBufferSize  int `yaml:"write_buffer_size,omitempty"`
	HandshakeTimeout int `yaml:"handshake_timeout,omitempty"`
	ReadDeadline     int `yaml:"read_deadline,omitempty"`
	WriteDeadline    int `yaml:"write_deadline,omitempty"`
	PongWait         int `yaml:"pong_wait,omitempty"`
	PingPeriod       int `yaml:"ping_period,omitempty"`
	MaxMessageSize   int `yaml:"max_message_size,omitempty"`
}

// PresenceConfig — online/offline tracking.
type PresenceConfig struct {
	Enabled               bool            `yaml:"enabled,omitempty"`
	BroadcastOnConnect    bool            `yaml:"broadcast_on_connect,omitempty"`
	BroadcastOnDisconnect bool            `yaml:"broadcast_on_disconnect,omitempty"`
	Visibility            string          `yaml:"visibility,omitempty"`
	CustomVisibilityFunc  string          `yaml:"custom_visibility_function,omitempty"`
	Events                []PresenceEvent `yaml:"events,omitempty"`
}

// PresenceEvent — one presence event.
type PresenceEvent struct {
	Name        string   `yaml:"name"`
	BroadcastTo []string `yaml:"broadcast_to,omitempty"`
	Persist     bool     `yaml:"persist,omitempty"`
}

// HubConfig — pools + channels.
type HubConfig struct {
	Pools    []WSPool    `yaml:"pools,omitempty"`
	Channels []WSChannel `yaml:"channels,omitempty"`
}

// WSPool — one client pool.
type WSPool struct {
	Name         string `yaml:"name"`
	Role         string `yaml:"role"`
	Enabled      bool   `yaml:"enabled,omitempty"`
	KeyBy        string `yaml:"key_by,omitempty"`
	AutoRegister bool   `yaml:"auto_register,omitempty"`
	Description  string `yaml:"description,omitempty"`
}

// WSChannel — one broadcast channel.
type WSChannel struct {
	Name       string `yaml:"name"`
	Audience   string `yaml:"audience"`
	Enabled    bool   `yaml:"enabled,omitempty"`
	BufferSize int    `yaml:"buffer_size,omitempty"`
	DropOnFull bool   `yaml:"drop_on_full,omitempty"`
}

// WSEvent — one custom websocket event.
type WSEvent struct {
	Name                string      `yaml:"name"`
	Enabled             bool        `yaml:"enabled,omitempty"`
	HandlerType         string      `yaml:"handler_type"` // chat_message|custom|generic
	CustomHandler       string      `yaml:"custom_handler,omitempty"`
	BroadcastTo         []string    `yaml:"broadcast_to,omitempty"`
	Persist             bool        `yaml:"persist,omitempty"`
	RequiresAuth        bool        `yaml:"requires_auth,omitempty"`
	RateLimit           WSRateLimit `yaml:"rate_limit,omitempty"`
	Throttle            WSThrottle  `yaml:"throttle,omitempty"`
	CustomBroadcastFunc string      `yaml:"custom_broadcast_function,omitempty"`
}

// WSRateLimit — per-event rate limit.
type WSRateLimit struct {
	Enabled      bool `yaml:"enabled,omitempty"`
	MaxPerMinute int  `yaml:"max_per_minute,omitempty"`
}

// WSThrottle — per-event throttle.
type WSThrottle struct {
	Enabled bool `yaml:"enabled,omitempty"`
	DelayMs int  `yaml:"delay_ms,omitempty"`
}

// RoomsConfig — room-based broadcasting.
type RoomsConfig struct {
	Enabled     bool           `yaml:"enabled,omitempty"`
	AutoJoin    *RoomsAutoJoin `yaml:"auto_join,omitempty"`
	CustomRooms []RoomDef      `yaml:"custom_rooms,omitempty"`
}

// RoomsAutoJoin — auto-join on connect.
type RoomsAutoJoin struct {
	Enabled bool   `yaml:"enabled,omitempty"`
	Pattern string `yaml:"pattern,omitempty"`
}

// RoomDef — one custom room.
type RoomDef struct {
	Name     string `yaml:"name"`
	AutoJoin bool   `yaml:"auto_join,omitempty"`
}

// reserved audiences — must point at real features.
const (
	AudienceStatus  = "status"
	AudienceNotify  = "notify"
	AudienceGeneral = "general"
	AudienceRoom    = "room"
	AudienceCustom  = "custom"
)

// Validate — websocket prerequisites (SECTION 12).
func (w *WebSocket) Validate(c *Config) []ValidationError {
	var out []ValidationError
	if !w.Enabled {
		return out
	}

	// 1. authentication MUST be enabled.
	if c.Authentication == nil || !c.Authentication.Enabled {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "websocket",
			Path:     "websocket",
			Code:     "websocket.requires_auth",
			Message:  "websocket.enabled=true requires authentication.enabled=true.",
		})
	}

	// 2. user_model_name MUST match a model.
	if c.findModel(c.Project.UserModelName) == nil {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "websocket",
			Path:     "websocket",
			Code:     "websocket.user_model_missing",
			Message:  fmt.Sprintf("websocket.enabled=true requires project.user_model_name %q to match a model.", c.Project.UserModelName),
		})
	}

	// 3. handler_type must be unified | dedicated.
	switch w.HandlerType {
	case "unified", "dedicated":
		// ok
	case "":
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "websocket",
			Path:     "websocket.handler_type",
			Code:     "websocket.handler_type_required",
			Message:  "websocket.handler_type is required (unified | dedicated).",
		})
	default:
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "websocket",
			Path:     "websocket.handler_type",
			Code:     "websocket.handler_type_invalid",
			Message:  fmt.Sprintf("websocket.handler_type %q is not supported (use unified or dedicated).", w.HandlerType),
		})
	}

	// 4. ping_period MUST be < pong_wait (otherwise the connection dies).
	if w.Connection != nil && w.Connection.PingPeriod > 0 && w.Connection.PongWait > 0 {
		if w.Connection.PingPeriod >= w.Connection.PongWait {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "websocket",
				Path:     "websocket.connection.ping_period",
				Code:     "websocket.ping_too_long",
				Message:  fmt.Sprintf("ping_period (%d) MUST be < pong_wait (%d) — otherwise the connection times out.", w.Connection.PingPeriod, w.Connection.PongWait),
			})
		}
	}

	// 5. presence/notify channels need their prerequisites.
	if w.Hub != nil {
		for _, ch := range w.Hub.Channels {
			switch ch.Audience {
			case AudienceStatus:
				if w.Presence == nil || !w.Presence.Enabled {
					out = append(out, ValidationError{
						Severity: SeverityWarning,
						Module:   "websocket",
						Path:     "websocket.hub.channels[" + ch.Name + "].audience",
						Code:     "websocket.status_channel_dropped",
						Message:  fmt.Sprintf("channel %q has audience=status but presence.enabled is false — channel DROPPED.", ch.Name),
					})
				}
			case AudienceNotify:
				notifOn := c.Notifications != nil && c.Notifications.Enabled
				wsOn := notifOn && c.Notifications.WebSocket != nil && c.Notifications.WebSocket.Enabled
				if !wsOn {
					out = append(out, ValidationError{
						Severity: SeverityWarning,
						Module:   "websocket",
						Path:     "websocket.hub.channels[" + ch.Name + "].audience",
						Code:     "websocket.notify_channel_dropped",
						Message:  fmt.Sprintf("channel %q has audience=notify but notifications.websocket.enabled is false — channel DROPPED.", ch.Name),
					})
				}
			case AudienceGeneral, AudienceRoom, AudienceCustom:
				// ok
			default:
				// role-based audience — must be a role or 'all'
				if !isRBACRole(c, ch.Audience) && ch.Audience != "all" {
					out = append(out, ValidationError{
						Severity: SeverityError,
						Module:   "websocket",
						Path:     "websocket.hub.channels[" + ch.Name + "].audience",
						Code:     "websocket.audience_invalid",
						Message:  fmt.Sprintf("channel %q has audience %q — not a valid role or reserved keyword.", ch.Name, ch.Audience),
					})
				}
			}
		}

		// 6. pool role must be an rbac role, "room", or "custom" (without rbac only user/room/custom).
		rbacOn := c.RBAC != nil && c.RBAC.Enabled
		for _, p := range w.Hub.Pools {
			switch p.Role {
			case "room", "custom":
				// ok
			default:
				if !isRBACRole(c, p.Role) {
					out = append(out, ValidationError{
						Severity: SeverityError,
						Module:   "websocket",
						Path:     "websocket.hub.pools[" + p.Name + "].role",
						Code:     "websocket.pool_role_invalid",
						Message:  fmt.Sprintf("pool %q has role %q — not an rbac role or reserved keyword.", p.Name, p.Role),
					})
				} else if !rbacOn {
					out = append(out, ValidationError{
						Severity: SeverityError,
						Module:   "websocket",
						Path:     "websocket.hub.pools[" + p.Name + "].role",
						Code:     "websocket.pool_role_no_rbac",
						Message:  fmt.Sprintf("non-user pool %q requires rbac.enabled=true.", p.Name),
					})
				}
			}
		}
	}

	// 7. handler_type: custom requires custom_handler.
	for _, e := range w.Events {
		if e.HandlerType == "custom" && e.CustomHandler == "" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "websocket",
				Path:     "websocket.events[" + e.Name + "].custom_handler",
				Code:     "websocket.custom_no_handler",
				Message:  fmt.Sprintf("event %q has handler_type=custom but no custom_handler.", e.Name),
			})
		}
		if e.RateLimit.Enabled && e.RateLimit.MaxPerMinute == 0 {
			out = append(out, ValidationError{
				Severity: SeverityWarning,
				Module:   "websocket",
				Path:     "websocket.events[" + e.Name + "].rate_limit",
				Code:     "websocket.rate_limit_no_max",
				Message:  fmt.Sprintf("event %q has rate_limit.enabled=true but no max_per_minute.", e.Name),
			})
		}
	}

	return out
}

// isRBACRole — true if name is in rbac.roles (or name == "admins" pluralised convention).
func isRBACRole(c *Config, name string) bool {
	if c.RBAC == nil || !c.RBAC.Enabled {
		return name == "user"
	}
	for _, r := range c.RBAC.Roles {
		if r.Name == name {
			return true
		}
	}
	return false
}

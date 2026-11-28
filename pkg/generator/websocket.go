package generator

import (
	"fmt"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// The handlers accept Store as a struct field, not from context.

type WSCapabilities struct {
	RBACOn     bool
	ChatOn     bool
	SupportOn  bool
	PresenceOn bool
	NotifyWSOn bool
}

// WSContext is the per-run template context.
type WSContext struct {
	Config        *config.Config
	Project       *modules.Project
	Auth          *modules.Authentication
	RBAC          *modules.RBAC
	Chat          *modules.Chat
	Notifications *modules.Notifications
	FCM           *modules.FCM
	Middleware    *modules.Middleware
	WebSocket     *modules.WebSocket
	Paths         PathsInfo
	UserIDType    UserIDTypeInfo
	UserModel     *modules.Model

	HasUserModel bool
	AuthEnabled  bool
	Caps         WSCapabilities

	// Resolved hub pools + channels (filtered by capabilities + rbac roles)
	Pools    []modules.WSPool
	Channels []modules.WSChannel

	// Resolved routes
	APIRoutePath string
	WebRoutePath string

	// Presence
	PresenceEnabled               bool
	PresenceBroadcastOnConnect    bool
	PresenceBroadcastOnDisconnect bool

	// Default role + default pool name
	DefaultRole     string
	DefaultPoolName string

	// Events (only enabled ones)
	Events []modules.WSEvent

	// Chat WS
	ChatWSOn bool

	// Notifications WS
	NotifyWSOn bool

	// ── conversation ID type (DYNAMIC — derived from the chat table's PK column) ──
	ConversationIDGoType   string // "string" | "int64" — matches what sqlc generates for conversations.id
	ConversationIDIsString bool   // true when GoType == "string"
	ConversationIDZero     string // `""` for string, `0` for numeric
}

func (g *Generator) buildWSContext() *WSContext {
	cfg := g.Config
	if cfg.WebSocket == nil || !cfg.WebSocket.Enabled {
		return nil
	}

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
	var chat *modules.Chat
	if cfg.Chat != nil {
		chat = cfg.Chat
	} else {
		chat = &modules.Chat{}
	}
	var n *modules.Notifications
	if cfg.Notifications != nil {
		n = cfg.Notifications
	} else {
		n = &modules.Notifications{}
	}
	var fcm *modules.FCM
	if cfg.FCM != nil {
		fcm = cfg.FCM
	} else {
		fcm = &modules.FCM{}
	}
	if cfg.Middleware == nil {
		cfg.Middleware = &modules.Middleware{}
	}

	ctx := &WSContext{
		Config:        cfg,
		Project:       &cfg.Project,
		Auth:          auth,
		RBAC:          rbac,
		Chat:          chat,
		Notifications: n,
		FCM:           fcm,
		Middleware:    cfg.Middleware,
		WebSocket:     cfg.WebSocket,
		Paths:         g.resolvePaths(),
		UserIDType:    g.resolveUserIDType(),
	}
	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	ctx.HasUserModel = ctx.UserModel != nil
	ctx.AuthEnabled = auth.Enabled && ctx.HasUserModel

	// Compute capabilities.
	ctx.Caps = WSCapabilities{
		RBACOn:     rbac.Enabled,
		ChatOn:     chat.Enabled && chat.RealtimeEnabled,
		SupportOn:  chat.Enabled && chat.RealtimeEnabled && rbac.Enabled && chat.Modes.Support,
		PresenceOn: cfg.WebSocket.Presence != nil && cfg.WebSocket.Presence.Enabled,
		NotifyWSOn: n.Enabled && n.WebSocket != nil && n.WebSocket.Enabled,
	}

	// Resolve pools + channels.
	if cfg.WebSocket.Hub != nil {
		// Filter pools by rbac role validity.
		validRoles := map[string]bool{}
		for _, r := range rbac.Roles {
			validRoles[r.Name] = true
		}
		for _, pool := range cfg.WebSocket.Hub.Pools {
			if !pool.Enabled {
				continue
			}
			role := pool.Role
			if role == "room" || role == "custom" {
				ctx.Pools = append(ctx.Pools, pool)
				continue
			}
			if !ctx.Caps.RBACOn {
				if role == "user" {
					// Mark as default
					p := pool
					p.AutoRegister = true
					ctx.Pools = append(ctx.Pools, p)
				}
				continue
			}
			if validRoles[role] {
				ctx.Pools = append(ctx.Pools, pool)
			}
		}

		// Filter channels by capabilities.
		for _, ch := range cfg.WebSocket.Hub.Channels {
			if !ch.Enabled {
				continue
			}
			aud := ch.Audience
			if aud == "status" && !ctx.Caps.PresenceOn {
				continue
			}
			if aud == "notify" && !ctx.Caps.NotifyWSOn {
				continue
			}
			ctx.Channels = append(ctx.Channels, ch)
		}
	}

	// Resolve default role + pool.
	ctx.DefaultRole = or2(rbac.DefaultRole, "user")
	if !ctx.Caps.RBACOn {
		ctx.DefaultRole = "user"
	}
	for _, p := range ctx.Pools {
		if p.Role == ctx.DefaultRole {
			ctx.DefaultPoolName = p.Name
			break
		}
	}

	// Resolve routes (unified mode).
	if cfg.WebSocket.HandlerType == "unified" && cfg.WebSocket.Unified != nil {
		ctx.APIRoutePath = or2(cfg.WebSocket.Unified.APIRoute.Path, "/ws/api")
		ctx.WebRoutePath = or2(cfg.WebSocket.Unified.WebRoute.Path, "/ws/web")
	}

	// Resolve presence.
	ctx.PresenceEnabled = ctx.Caps.PresenceOn
	if cfg.WebSocket.Presence != nil {
		ctx.PresenceBroadcastOnConnect = cfg.WebSocket.Presence.BroadcastOnConnect
		ctx.PresenceBroadcastOnDisconnect = cfg.WebSocket.Presence.BroadcastOnDisconnect
	}

	// Filter enabled events.
	for _, e := range cfg.WebSocket.Events {
		if e.Enabled || (e.Name != "" && e.Enabled) {
			ctx.Events = append(ctx.Events, e)
		}
	}

	ctx.ChatWSOn = ctx.Caps.ChatOn
	ctx.NotifyWSOn = ctx.Caps.NotifyWSOn

	// ── Resolve conversation ID type DYNAMICALLY from the chat table's PK column ──
	// We do the same: build the chat conversation table, read the PK column's GoType.
	chatCtx := g.buildChatContext()
	if chatCtx != nil && chatCtx.ConversationTable != nil && chatCtx.ConversationTable.PKColumn != nil {
		ctx.ConversationIDGoType = chatCtx.ConversationTable.PKColumn.GoType
	}
	if ctx.ConversationIDGoType == "" {
		ctx.ConversationIDGoType = "string" // default: TEXT PK
	}
	ctx.ConversationIDIsString = ctx.ConversationIDGoType == "string"
	if ctx.ConversationIDIsString {
		ctx.ConversationIDZero = `""`
	} else {
		ctx.ConversationIDZero = "0"
	}

	return ctx
}

// GenerateWebSocket emits the WebSocket files.
func (g *Generator) GenerateWebSocket() error {
	ctx := g.buildWSContext()
	if ctx == nil {
		return nil
	}
	if !ctx.AuthEnabled {
		fmt.Println("  ℹ️  WebSocket disabled (prerequisites not met: authentication.enabled + User model)")
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// base.go — always emitted (shared between unified + dedicated).
	if err := g.RenderTo("internal/websocket/base.go",
		prefix+"internal/websocket/base.go", ctx); err != nil {
		return err
	}

	switch ctx.WebSocket.HandlerType {
	case "unified":
		// Unified mode: hub.go + handlers.go
		if err := g.RenderTo("internal/websocket/hub.go",
			prefix+"internal/websocket/hub.go", ctx); err != nil {
			return err
		}
		if err := g.RenderTo("internal/websocket/handlers.go",
			prefix+"internal/websocket/handlers.go", ctx); err != nil {
			return err
		}
	case "dedicated":
		// Dedicated mode: per-feature hub + handlers
		dedicated := ctx.WebSocket.Dedicated
		if dedicated == nil {
			return fmt.Errorf("websocket.handler_type=dedicated but no dedicated: block in config")
		}

		// Helper: is a route key active (either api or web)?
		routeActive := func(key string) bool {
			if ar, ok := dedicated.APIRoutes[key]; ok && ar.Enabled {
				return true
			}
			if wr, ok := dedicated.WebRoutes[key]; ok && wr.Enabled {
				return true
			}
			return false
		}

		// Chat
		if routeActive("chat") {
			if err := g.RenderTo("internal/websocket/chat/chat_hub.go",
				prefix+"internal/websocket/chat/chat_hub.go", ctx); err != nil {
				return err
			}
			if err := g.RenderTo("internal/websocket/chat/chat_handlers.go",
				prefix+"internal/websocket/chat/chat_handlers.go", ctx); err != nil {
				return err
			}
		}

		// Support
		if routeActive("support") {
			if err := g.RenderTo("internal/websocket/support/support_hub.go",
				prefix+"internal/websocket/support/support_hub.go", ctx); err != nil {
				return err
			}
			if err := g.RenderTo("internal/websocket/support/support_handlers.go",
				prefix+"internal/websocket/support/support_handlers.go", ctx); err != nil {
				return err
			}
		}

		// Events
		if routeActive("events") {
			if err := g.RenderTo("internal/websocket/events/events_hub.go",
				prefix+"internal/websocket/events/events_hub.go", ctx); err != nil {
				return err
			}
			if err := g.RenderTo("internal/websocket/events/events_handlers.go",
				prefix+"internal/websocket/events/events_handlers.go", ctx); err != nil {
				return err
			}
		}

		// User
		if routeActive("user") {
			if err := g.RenderTo("internal/websocket/user/user_handlers.go",
				prefix+"internal/websocket/user/user_handlers.go", ctx); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("websocket.handler_type must be 'unified' or 'dedicated', got %q", ctx.WebSocket.HandlerType)
	}

	return nil
}

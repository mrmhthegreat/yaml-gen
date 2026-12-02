package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// NotificationContext is the per-run template context for notifications + FCM.
type NotificationContext struct {
	Config        *config.Config
	Project       *modules.Project
	Auth          *modules.Authentication
	RBAC          *modules.RBAC
	Notifications *modules.Notifications
	FCM           *modules.FCM
	Middleware    *modules.Middleware
	Paths         PathsInfo
	UserIDType    UserIDTypeInfo
	IDType        string // Go type of the notification PK (int64 | string) — drives utilspkg.Param[T]
	UserModel     *modules.Model

	// ── flags ──
	HasUserModel         bool
	AuthEnabled          bool
	RBACEnabled          bool
	NotificationsEnabled bool
	FCMEnabled           bool
	WebSocketEnabled     bool
	FCMSaveToDatabase    bool
	PushEnabled          bool

	// ── notification table metadata ──
	NotificationTable *EmailTable

	// ── notification controller endpoints ──
	NotifControllerEnabled  bool
	NotifControllerBasePath string
	NotifEndpoints          map[string]bool // resolved: enabled/disabled per endpoint

	// ── FCM controller endpoints ──
	FCMControllerEnabled  bool
	FCMControllerBasePath string
	FCMEndpoints          map[string]bool

	// ── FCM dashboard ──
	FCMDashPagesNotifications bool
	FCMDashNeedUser           bool
	FCMDashBasePath           string

	// ── FCM config ──
	FCMAdminTopicEnv        string
	FCMTokenIsPointer       bool
	FCMUserRepoName         string
	FCMGetByIDMethod        string
	FCMGetAllMethod         string
	FCMGetUserByTokenMethod string

	// ── triggers (from config.notifications.triggers) ──
	Triggers     []modules.NotificationTrigger
	PushTriggers []modules.PushTrigger

	// HasEnabledTriggers — at least one trigger with enabled != false; the
	// generated TriggerNotification body (and its "fmt" import) only exists
	// for those.
	HasEnabledTriggers bool

	// NeedsJSONImport — true when any notification column maps to
	// json.RawMessage (jsonb columns); the generated dto/notifier files then
	// need "encoding/json".
	NeedsJSONImport bool
}

// notificationBaseFields returns the 6 default notification columns.
func notificationBaseFields(uidGoType string) []EmailColumn {
	uidSQLType := sqlTypeForGoType(uidGoType, false)
	uidRespType := uidGoType
	return []EmailColumn{
		{Name: "ID", Column: "id", ColumnQ: "id", GoType: "int64", SQLType: "BIGSERIAL", ResponseType: "int64", Kind: "scalar", PK: true, AutoInc: true, NotNull: true},
		{Name: "UserID", Column: "user_id", ColumnQ: "user_id", GoType: uidGoType, SQLType: uidSQLType, ResponseType: uidRespType, Kind: "scalar", NotNull: true, Index: true},
		{Name: "Title", Column: "title", ColumnQ: "title", GoType: "string", SQLType: "TEXT", ResponseType: "string", Kind: "scalar", NotNull: true},
		{Name: "Message", Column: "message", ColumnQ: "message", GoType: "string", SQLType: "TEXT", ResponseType: "string", Kind: "scalar", NotNull: true},
		{Name: "Type", Column: "type", ColumnQ: "type", GoType: "string", SQLType: "TEXT", ResponseType: "string", Kind: "scalar", NotNull: true},
		{Name: "IsRead", Column: "is_read", ColumnQ: "is_read", NotNull: true, GoType: "bool", SQLType: "BOOLEAN", ResponseType: "bool", Kind: "scalar", Default: "false"},
	}
}

// parseExtraField converts a raw YAML map[string]any into an EmailColumn.
func parseExtraField(raw map[string]any) EmailColumn {
	name, _ := raw["name"].(string)
	goType, _ := raw["type"].(string)
	sqlType, _ := raw["gorm_type"].(string)
	defaultVal, _ := raw["default"].(string)
	index, _ := raw["index"].(bool)
	required, _ := raw["required"].(bool)
	unique, _ := raw["unique"].(bool)

	nullable := strings.HasPrefix(goType, "*")
	baseType := strings.TrimPrefix(goType, "*")

	// Handle jsonb types — sqlc emits json.RawMessage for JSONB columns.
	jsonBases := map[string]bool{"jsonb": true, "jsonmap": true, "map[string]any": true, "map[string]interface{}": true}
	if jsonBases[baseType] {
		goType = "json.RawMessage"
		baseType = "json.RawMessage"
		nullable = false // []byte is already nil-able
	}

	if sqlType == "" {
		if jsonBases[baseType] {
			sqlType = "JSONB"
		} else {
			sqlType = sqlTypeForGoType(baseType, nullable)
		}
	}

	colName := snakeCase(name)
	col := EmailColumn{
		Name:         toGoFieldName(name),
		Column:       colName,
		ColumnQ:      coercion.QuoteIdent(colName),
		GoType:       goType,
		SQLType:      sqlType,
		ResponseType: goType,
		Kind:         "scalar",
		Nullable:     nullable,
		Omitempty:    nullable,
		NotNull:      required,
		Index:        index,
		Unique:       unique,
	}
	if defaultVal != "" {
		col.Default = fmt.Sprintf("'%s'", defaultVal)
	}
	return col
}

var notificationEndpointNames = []string{
	"list", "mark_as_read", "mark_all_as_read", "bulk_mark_read",
	"unread_count", "delete", "delete_all",
}

var fcmEndpointNames = []string{"SendFCM", "SubscribeToTopic", "GetUsersWithTokens"}

// buildNotificationContext returns nil when both notifications AND fcm are disabled.
func (g *Generator) buildNotificationContext() *NotificationContext {
	cfg := g.Config
	n := cfg.Notifications
	f := cfg.FCM
	if (n == nil || !n.Enabled) && (f == nil || !f.Enabled) {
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
	if n == nil {
		n = &modules.Notifications{}
	}
	if f == nil {
		f = &modules.FCM{}
	}
	if cfg.Middleware == nil {
		cfg.Middleware = &modules.Middleware{}
	}

	ctx := &NotificationContext{
		Config:         cfg,
		Project:        &cfg.Project,
		Auth:           auth,
		RBAC:           rbac,
		Notifications:  n,
		FCM:            f,
		Middleware:     cfg.Middleware,
		Paths:          g.resolvePaths(),
		UserIDType:     g.resolveUserIDType(),
		NotifEndpoints: map[string]bool{},
		FCMEndpoints:   map[string]bool{},
	}

	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	ctx.HasUserModel = ctx.UserModel != nil
	ctx.AuthEnabled = auth.Enabled && ctx.HasUserModel
	ctx.RBACEnabled = rbac.Enabled && ctx.HasUserModel
	ctx.NotificationsEnabled = n.Enabled && ctx.AuthEnabled
	ctx.FCMEnabled = f.Enabled && ctx.AuthEnabled
	ctx.WebSocketEnabled = cfg.WebSocket != nil && cfg.WebSocket.Enabled
	ctx.FCMSaveToDatabase = f.SaveToDatabase && ctx.FCMEnabled
	ctx.PushEnabled = n.Push != nil && n.Push.Enabled && ctx.FCMEnabled
	ctx.FCMAdminTopicEnv = or2(f.AdminTopicEnv, "admin_default_topic")
	ctx.FCMTokenIsPointer = true // *string by default
	ctx.FCMUserRepoName = "Auth"
	ctx.FCMGetByIDMethod = "GetByID"
	ctx.FCMGetAllMethod = "GetAll"
	ctx.FCMGetUserByTokenMethod = "GetUserByToken"
	ctx.Triggers = n.Triggers
	for i := range ctx.Triggers {
		if ctx.Triggers[i].Enabled == nil || *ctx.Triggers[i].Enabled {
			ctx.HasEnabledTriggers = true
			break
		}
	}
	if n.Push != nil {
		ctx.PushTriggers = n.Push.Triggers
	}

	// Build notification table.
	if ctx.NotificationsEnabled {
		uidGo := ctx.UserIDType.GoType
		cols := notificationBaseFields(uidGo)
		retypeUserIDColumns(cols, ctx.UserIDType.SQLType, "UserID")
		// Append extra fields from config.
		if n.Model != nil {
			for _, raw := range n.Model.Fields {
				if name, ok := raw["name"].(string); ok && name != "" {
					// Skip if base field already has this name.
					found := false
					for _, c := range cols {
						if c.Column == snakeCase(name) {
							found = true
							break
						}
					}
					if !found {
						cols = append(cols, parseExtraField(raw))
					}
				}
			}
		}
		// Resolve users table.
		userTable := ""
		if ctx.UserModel != nil {
			userTable = ctx.UserModel.TableName
		}
		if userTable == "" {
			userTable = snakeCase(cfg.Project.UserModelName) + "s"
		}
		usersTableQ := coercion.QuoteIdent(userTable)
		refs := map[string]*ColumnRef{
			"user_id": {Table: usersTableQ, OnDelete: "CASCADE"},
		}
		softDelete := true
		if n.Model != nil && !n.Model.SoftDelete {
			softDelete = false
		}
		ctx.NotificationTable = buildChatTable("notifications", cols, softDelete, usersTableQ, refs)
		ctx.IDType = "int64"
		if pk := ctx.NotificationTable.PKColumn; pk != nil {
			if t := strings.TrimPrefix(pk.GoType, "*"); t == "string" {
				ctx.IDType = "string"
			}
		}
		// jsonb columns surface as json.RawMessage in the DTO + notifier —
		// both files need "encoding/json" imported.
		for _, c := range ctx.NotificationTable.InsertColumns {
			if c.GoType == "json.RawMessage" {
				ctx.NeedsJSONImport = true
				break
			}
		}
	}

	// Resolve notification controller endpoints.
	if n.Controller != nil && n.Controller.Enabled {
		ctx.NotifControllerEnabled = true
		ctx.NotifControllerBasePath = or2(n.Controller.BasePath, "/api/v1/notifications")
		auto := n.Controller.AutoGenerateAll
		for _, name := range notificationEndpointNames {
			enabled := auto
			if n.Controller.Endpoints != nil {
				if ep, ok := n.Controller.Endpoints[name]; ok {
					enabled = ep.Enabled
				}
			}
			ctx.NotifEndpoints[name] = enabled
		}
	}

	// Resolve FCM controller endpoints.
	if f.Controller != nil && f.Controller.Enabled {
		ctx.FCMControllerEnabled = true
		ctx.FCMControllerBasePath = or2(f.Controller.BasePath, "/api")
		auto := f.Controller.AutoGenerateAll
		// For FCM, auto_generate_all=true means all endpoints are on.
		// With value-type IMAPEndpoint fields, we can't distinguish absent from present,
		// so we just use the auto flag.
		for _, name := range fcmEndpointNames {
			ctx.FCMEndpoints[name] = auto
		}
	}

	// Resolve FCM dashboard.
	if f.WebDashboard != nil && f.WebDashboard.Enabled {
		ctx.FCMDashBasePath = f.WebDashboard.BasePath
		if ctx.FCMDashBasePath == "" {
			ctx.FCMDashBasePath = "/dashboard/notifications"
		}
		ctx.FCMDashPagesNotifications = true
		if f.WebDashboard.Pages != nil {
			if v, ok := f.WebDashboard.Pages["notifications"]; ok {
				ctx.FCMDashPagesNotifications = v
			}
		}
		ctx.FCMDashNeedUser = true
		if f.WebDashboard.Context != nil && f.WebDashboard.Context.NeedUser != nil {
			ctx.FCMDashNeedUser = *f.WebDashboard.Context.NeedUser
		}
	}

	return ctx
}

// GenerateNotifications emits the notification + FCM artefacts.
func (g *Generator) GenerateNotifications() error {
	ctx := g.buildNotificationContext()
	if ctx == nil {
		return nil
	}
	if !ctx.AuthEnabled {
		fmt.Println("  ℹ️  Notifications/FCM disabled (prerequisites not met: authentication.enabled + User model)")
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	// ── FCM templates (when fcm.enabled) ──
	if ctx.FCMEnabled {
		if err := g.RenderTo("shared/pkg/fcm/sender.go", g.resolvePaths().FCMDir+"/sender.go", ctx); err != nil {
			return err
		}
		if ctx.FCMControllerEnabled {
			if err := g.RenderTo("internal/api/handlers/fcm.go",
				prefix+"internal/api/handlers/fcm.go", ctx); err != nil {
				return err
			}
		}
		if ctx.FCMControllerEnabled || (ctx.FCM.WebDashboard != nil && ctx.FCM.WebDashboard.Enabled) {
			if err := g.RenderTo("shared/pkg/dto/fcm_dto.go", g.resolvePaths().DTODir+"/fcm_dto.go", ctx); err != nil {
				return err
			}
		}
		if ctx.FCM.WebDashboard != nil && ctx.FCM.WebDashboard.Enabled {
			if err := g.RenderTo("internal/web/dashboard/fcm.go",
				prefix+"internal/web/dashboard/fcm.go", ctx); err != nil {
				return err
			}
		}
	}

	// ── Notification templates (when notifications.enabled) ──
	if !ctx.NotificationsEnabled {
		return nil
	}

	if err := g.RenderTo("shared/db/notification_schema.sql",
		g.resolvePaths().DBDir+"/schema/schema_notification.sql", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/db/notification_queries.sql",
		g.resolvePaths().DBDir+"/queries/notification.sql", ctx); err != nil {
		return err
	}

	if ctx.NotifControllerEnabled {
		if err := g.RenderTo("internal/api/handlers/notification.go",
			prefix+"internal/api/handlers/notification.go", ctx); err != nil {
			return err
		}
		if err := g.RenderTo("shared/pkg/response/notification_response.go",
			g.resolvePaths().ResponseDir+"/notification_response.go", ctx); err != nil {
			return err
		}
		if err := g.RenderTo("shared/pkg/dto/notification_dto.go",
			g.resolvePaths().DTODir+"/notification_dto.go", ctx); err != nil {
			return err
		}
		if err := g.RenderTo("shared/pkg/notification/notifier.go",
			g.resolvePaths().NotificationDir+"/notifier.go", ctx); err != nil {
			return err
		}
	}

	return nil
}

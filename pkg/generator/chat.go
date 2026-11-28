package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// ChatContext is the per-run template context for every chat template.
// _inject_chat_sql + _inject_chat_rbac + _inject_chat_controller.
type ChatContext struct {
	Config     *config.Config
	Project    *modules.Project
	Auth       *modules.Authentication
	RBAC       *modules.RBAC
	Chat       *modules.Chat
	Middleware *modules.Middleware
	Paths      PathsInfo
	UserIDType UserIDTypeInfo
	UserModel  *modules.Model

	// ── computed flags ──
	HasUserModel    bool
	AuthEnabled     bool
	RBACEnabled     bool
	RealtimeEnabled bool

	// ── modes ──
	SupportMode    bool
	UserToUserMode bool

	// ── table metadata (reuses EmailTable/EmailColumn types — generic enough) ──
	ConversationTable *EmailTable
	MessageTable      *EmailTable

	// ── SQL metadata (search / sort / user_json subquery) ──
	UsersTable         string
	ConversationSorts  []string
	MessageSorts       []string
	ConversationOrder  string
	MessageOrder       string
	ConversationSearch []string
	MessageSearch      []string
	UserSearch         []string
	UserPreviewFields  []string
	UserJSON           string
	ReceiverJSON       string

	// ── controller (6 endpoints, each with per-endpoint RBAC resolution) ──
	ControllerEnabled   bool
	ControllerBasePath  string
	ControllerTag       string
	ControllerEndpoints map[string]*ChatEndpointResolved

	// ── dashboard ──
	DashPagesIndex bool
	DashNeedUser   bool
	DashBasePath   string

	// ── notifications ──
	NotificationsEnabled bool

	// ── websocket ──
	WebSocketEnabled bool
}

// ChatEndpointResolved is one chat endpoint with RBAC + middleware resolved.
type ChatEndpointResolved struct {
	Enabled          bool
	Middleware       []string
	RBACEnabled      bool
	FullPermissions  []string
	OwnPermissions   []string
	BypassRole       string
	OwnershipDynamic bool
}

var chatControllerEndpointNames = []string{
	"list_conversations", "get_conversation", "list_messages", "send_message",
	"mark_as_read", "close_conversation",
}

func conversationBaseFields(uidGoType string) []EmailColumn {
	cols := []EmailColumn{
		{Name: "ID", Column: "id", ColumnQ: "id", GoType: "string", SQLType: "TEXT", ResponseType: "string", Kind: "scalar", PK: true, AutoInc: false, NotNull: true},
		{Name: "UserID", Column: "user_id", ColumnQ: "user_id", GoType: uidGoType, SQLType: sqlTypeForGoType(uidGoType, false), ResponseType: uidGoType, Kind: "scalar", NotNull: true, Index: true},
		{Name: "ReceiverID", Column: "receiver_id", ColumnQ: "receiver_id", GoType: "*" + uidGoType, SQLType: sqlTypeForGoType(uidGoType, true), ResponseType: "*" + uidGoType, Kind: "scalar", Nullable: true, Omitempty: true, Index: true},
		{Name: "Status", Column: "status", ColumnQ: "status", NotNull: true, GoType: "string", SQLType: "varchar(20)", ResponseType: "string", Kind: "scalar", Default: "'open'", Index: true},
		{Name: "ConvType", Column: "conv_type", NotNull: true, ColumnQ: "conv_type", GoType: "string", SQLType: "varchar(20)", ResponseType: "string", Kind: "scalar", Default: "'chat'"},
		{Name: "IsReadOnly", Column: "is_read_only", NotNull: true, ColumnQ: "is_read_only", GoType: "bool", SQLType: "boolean", ResponseType: "bool", Kind: "scalar", Default: "false"},
		{Name: "LastMessage", Column: "last_message", NotNull: true, ColumnQ: "last_message", GoType: "string", SQLType: "text", ResponseType: "string", Kind: "scalar"},
		{Name: "Priority", Column: "priority", NotNull: true, ColumnQ: "priority", GoType: "string", SQLType: "varchar(10)", ResponseType: "string", Kind: "scalar", Default: "'normal'"},
	}
	return cols
}

func messageBaseFields(uidGoType string) []EmailColumn {
	cols := []EmailColumn{
		{Name: "ID", Column: "id", ColumnQ: "id", GoType: "string", SQLType: "TEXT", ResponseType: "string", Kind: "scalar", PK: true, AutoInc: false, NotNull: true},
		{Name: "ConversationID", Column: "conversation_id", ColumnQ: "conversation_id", GoType: "string", SQLType: "TEXT", ResponseType: "string", Kind: "scalar", NotNull: true, Index: true},
		{Name: "SenderID", Column: "sender_id", ColumnQ: "sender_id", GoType: uidGoType, SQLType: sqlTypeForGoType(uidGoType, false), ResponseType: uidGoType, Kind: "scalar", NotNull: true, Index: true},
		{Name: "SenderType", Column: "sender_type", NotNull: true, ColumnQ: "sender_type", GoType: "string", SQLType: "varchar(20)", ResponseType: "string", Kind: "scalar", Default: "'user'"},
		{Name: "Content", Column: "content", ColumnQ: "content", GoType: "string", SQLType: "text", ResponseType: "string", Kind: "scalar", NotNull: true},
		{Name: "IsRead", Column: "is_read", NotNull: true, ColumnQ: "is_read", GoType: "bool", SQLType: "boolean", ResponseType: "bool", Kind: "scalar", Default: "false"},
	}
	return cols
}

// sqlTypeForGoType maps a Go type string to the Postgres column type.
// For pointer types (e.g. "*int64"), strips the * first.
func sqlTypeForGoType(goType string, nullable bool) string {
	t := goType

	if strings.HasPrefix(t, "*") {
		t = t[1:]
	}
	switch t {
	case "int64", "int", "int32", "uint", "uint64":
		return "BIGINT"
	case "string":
		return "TEXT"
	case "bool":
		return "BOOLEAN"
	case "float64", "float32":
		return "DOUBLE PRECISION"
	case "time.Time":
		return "TIMESTAMPTZ"
	default:
		return "TEXT"
	}
}

// buildChatTable constructs a FeatureTable (reusing EmailTable type) from a list
// of columns + refs + soft_delete flag.
func buildChatTable(name string, cols []EmailColumn, softDelete bool, usersTable string, refs map[string]*ColumnRef) *EmailTable {
	normalizeFeatureColumns(cols)
	// Apply refs to the matching columns.
	for i := range cols {
		if ref, ok := refs[cols[i].Column]; ok {
			cols[i].Ref = ref
		}
	}

	insertCols := []EmailColumn{}
	updateCols := []EmailColumn{}
	for _, c := range cols {
		if !c.AutoInc {
			insertCols = append(insertCols, c)
		}
		if !c.PK {
			updateCols = append(updateCols, c)
		}
	}

	// SelectList = all column_q's + created_at, updated_at, deleted_at.
	names := []string{}
	for _, c := range cols {
		names = append(names, c.ColumnQ)
	}
	names = append(names, "created_at", "updated_at")
	if softDelete {
		names = append(names, "deleted_at")
	}

	var pkCol *EmailColumn
	for i := range cols {
		if cols[i].PK {
			pkCol = &cols[i]
			break
		}
	}

	return &EmailTable{
		Name:              name,
		TableQ:            coercion.QuoteIdent(name),
		SQLColumns:        cols,
		InsertColumns:     insertCols,
		UpdateColumns:     updateCols,
		SoftDeleteEnabled: softDelete,
		SelectList:        strings.Join(names, ", "),
		PKColumn:          pkCol,
	}
}

type chatRBACRole struct {
	Name        string
	Permissions map[string][]string
	IsBypass    bool
}

func defaultChatRBACRoles() []chatRBACRole {
	return []chatRBACRole{
		{Name: "super_admin", IsBypass: true},
		{
			Name: "admin",
			Permissions: map[string][]string{
				"send_message":       {"chat.own"},
				"list_conversations": {"chat.listcon"},
				"get_conversation":   {"chat.view"},
				"list_messages":      {"chat.list"},
				"mark_as_read":       {"chat.edit"},
				"close_conversation": {"chat.delete"},
			},
		},
		{
			Name: "user",
			Permissions: map[string][]string{
				"send_message":       {"chat.own"},
				"list_conversations": {"chat.listcon.own"},
				"get_conversation":   {"chat.view.own"},
				"list_messages":      {"chat.list.own"},
				"mark_as_read":       {"chat.edit.own"},
				"close_conversation": {"chat.delete.own"},
			},
		},
	}
}

// resolveEndpointRBAC collapses the chat RBAC roles into what a single endpoint
// needs (full_permissions + own_permissions + bypass_role).
func resolveEndpointRBAC(roles []chatRBACRole, epName string) *ChatEndpointResolved {
	fullPerms := []string{}
	ownPerms := []string{}
	var bypassRole string

	for _, role := range roles {
		if role.IsBypass {
			if bypassRole == "" {
				bypassRole = role.Name
			}
			continue
		}
		for _, perm := range role.Permissions[epName] {
			if strings.HasSuffix(perm, ".own") {
				if !containsStr(ownPerms, perm) {
					ownPerms = append(ownPerms, perm)
				}
			} else {
				if !containsStr(fullPerms, perm) {
					fullPerms = append(fullPerms, perm)
				}
			}
		}
	}

	return &ChatEndpointResolved{
		RBACEnabled:      len(fullPerms) > 0 || len(ownPerms) > 0,
		FullPermissions:  fullPerms,
		OwnPermissions:   ownPerms,
		BypassRole:       bypassRole,
		OwnershipDynamic: len(ownPerms) > 0,
	}
}

// Returns nil when chat is disabled.
func (g *Generator) buildChatContext() *ChatContext {
	cfg := g.Config
	if cfg.Chat == nil || !cfg.Chat.Enabled {
		return nil
	}

	// Default-nil-safe.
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
	if cfg.Middleware == nil {
		cfg.Middleware = &modules.Middleware{}
	}

	ctx := &ChatContext{
		Config:              cfg,
		Project:             &cfg.Project,
		Auth:                auth,
		RBAC:                rbac,
		Chat:                cfg.Chat,
		Middleware:          cfg.Middleware,
		Paths:               g.resolvePaths(),
		UserIDType:          g.resolveUserIDType(),
		ControllerEndpoints: map[string]*ChatEndpointResolved{},
	}

	// Resolve user model + flags.
	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	ctx.HasUserModel = ctx.UserModel != nil
	ctx.AuthEnabled = auth.Enabled && ctx.HasUserModel
	ctx.RBACEnabled = rbac.Enabled && ctx.HasUserModel
	ctx.RealtimeEnabled = cfg.Chat.RealtimeEnabled
	ctx.NotificationsEnabled = cfg.Notifications != nil && cfg.Notifications.Enabled
	ctx.WebSocketEnabled = cfg.WebSocket != nil && cfg.WebSocket.Enabled

	// Modes.
	ctx.SupportMode = cfg.Chat.Modes.Support
	ctx.UserToUserMode = cfg.Chat.Modes.UserToUser
	// Support mode requires rbac.enabled.
	if !ctx.RBACEnabled {
		ctx.SupportMode = false
	}
	// Realtime requires websocket.enabled.
	if ctx.RealtimeEnabled && !ctx.WebSocketEnabled {
		fmt.Println("  ⚠️  WARNING: chat.realtime_enabled is true but global websocket.enabled is false. Disabling realtime.")
		ctx.RealtimeEnabled = false
	}

	// Resolve users table name.
	userTable := ""
	if ctx.UserModel != nil {
		userTable = ctx.UserModel.TableName
	}
	if userTable == "" {
		userTable = snakeCase(cfg.Project.UserModelName) + "s"
	}
	ctx.UsersTable = coercion.QuoteIdent(userTable)

	// Build conversation + message tables.
	uidGo := ctx.UserIDType.GoType
	convCols := conversationBaseFields(uidGo)
	msgCols := messageBaseFields(uidGo)
	retypeUserIDColumns(convCols, ctx.UserIDType.SQLType, "UserID", "ReceiverID")
	retypeUserIDColumns(msgCols, ctx.UserIDType.SQLType, "SenderID")

	convRefs := map[string]*ColumnRef{
		"user_id":     {Table: ctx.UsersTable, OnDelete: "CASCADE"},
		"receiver_id": {Table: ctx.UsersTable, OnDelete: "SET NULL"},
	}
	msgRefs := map[string]*ColumnRef{
		"conversation_id": {Table: coercion.QuoteIdent("conversations"), OnDelete: "CASCADE"},
		"sender_id":       {Table: ctx.UsersTable, OnDelete: "CASCADE"},
	}

	softDeleteConv := true
	softDeleteMsg := true
	if cfg.Chat.Models != nil {
		if cfg.Chat.Models.Conversation != nil && !cfg.Chat.Models.Conversation.SoftDelete {
			softDeleteConv = false
		}
		if cfg.Chat.Models.Message != nil && !cfg.Chat.Models.Message.SoftDelete {
			softDeleteMsg = false
		}
	}

	ctx.ConversationTable = buildChatTable("conversations", convCols, softDeleteConv, ctx.UsersTable, convRefs)
	ctx.MessageTable = buildChatTable("messages", msgCols, softDeleteMsg, ctx.UsersTable, msgRefs)

	// Resolve sort/search/order metadata.
	ctx.ConversationSorts = []string{"updated_at", "created_at", "status", "priority", "conv_type"}
	ctx.MessageSorts = []string{"created_at"}
	ctx.ConversationOrder = "updated_at desc"
	ctx.MessageOrder = "created_at asc"
	ctx.ConversationSearch = []string{"status", "conv_type", "last_message"}
	ctx.MessageSearch = []string{"content"}

	// User preview fields — embed in the list query as JSON.
	previewCandidates := []string{"fullname", "username", "email", "avatar"}
	userColNames := []string{}
	if ctx.UserModel != nil {
		for _, f := range ctx.UserModel.ResolvedFields {
			userColNames = append(userColNames, snakeCase(f.Name))
		}
	}
	ctx.UserPreviewFields = []string{"id"}
	for _, p := range previewCandidates {
		if containsStr(userColNames, p) {
			ctx.UserPreviewFields = append(ctx.UserPreviewFields, p)
		}
	}
	// User search fields.
	ctx.UserSearch = []string{}
	for _, f := range []string{"email", "fullname", "username"} {
		if containsStr(userColNames, f) {
			ctx.UserSearch = append(ctx.UserSearch, f)
		}
	}

	// Build the user_json + receiver_json subqueries (embeds a user as JSON).
	ctx.UserJSON = buildUserJSON(ctx.UsersTable, ctx.UserPreviewFields, "user_id", "c")
	ctx.ReceiverJSON = buildUserJSON(ctx.UsersTable, ctx.UserPreviewFields, "receiver_id", "c")

	// Resolve chat RBAC roles.
	var chatRBACRoles []chatRBACRole
	if ctx.RBACEnabled {
		// If chat.rbac_config is not supplied, use defaults.
		chatRBACRoles = defaultChatRBACRoles()
	}

	// Resolve controller endpoints.
	ctrl := cfg.Chat.Controller
	if ctrl != nil && ctrl.Enabled {
		ctx.ControllerEnabled = true
		ctx.ControllerBasePath = or2(ctrl.BasePath, "/api/v1/chat")
		ctx.ControllerTag = "Chat"
		for _, epName := range chatControllerEndpointNames {
			enabled := true
			middleware := []string{}
			if ctrl.Endpoints != nil {
				if ep, ok := ctrl.Endpoints[epName]; ok {
					enabled = ep.Enabled
					if len(ep.Middleware) > 0 {
						middleware = ep.Middleware
					} else {
						middleware = ctrl.Middleware
					}
				} else {
					middleware = ctrl.Middleware
				}
			}
			resolved := resolveEndpointRBAC(chatRBACRoles, epName)
			resolved.Enabled = enabled
			resolved.Middleware = middleware
			ctx.ControllerEndpoints[epName] = resolved
		}
	}

	// Normalize web dashboard.
	wd := cfg.Chat.WebDashboard
	if wd != nil && wd.Enabled {
		ctx.DashBasePath = wd.BasePath
		if ctx.DashBasePath == "" {
			ctx.DashBasePath = "/dashboard/chat"
		}
		ctx.DashPagesIndex = true
		if wd.Pages != nil {
			if v, ok := wd.Pages["index"]; ok {
				ctx.DashPagesIndex = v
			}
		}
		ctx.DashNeedUser = true
		if wd.Context != nil && wd.Context.NeedUser != nil {
			ctx.DashNeedUser = *wd.Context.NeedUser
		}
	}

	return ctx
}

// buildUserJSON builds the scalar subquery that embeds a user as JSON.
func buildUserJSON(usersTable string, fields []string, fkCol, outer string) string {
	cols := make([]string, 0, len(fields))
	for _, f := range fields {
		cols = append(cols, fmt.Sprintf("u.%s", coercion.QuoteIdent(f)))
	}
	colsStr := strings.Join(cols, ", ")
	return fmt.Sprintf(
		"(SELECT to_json(x) FROM (SELECT %s FROM %s u WHERE u.id = %s.%s LIMIT 1) x)::json",
		colsStr, usersTable, outer, fkCol,
	)
}

// ──────────────────────────────────────────────────────────────────────
// generation entrypoint
// ──────────────────────────────────────────────────────────────────────

// GenerateChat emits the chat schema + queries + DTOs + responses + controller
// + dashboard handler. Called from GenerateAll() after GenerateIMAP().
// No-op when chat is disabled.
func (g *Generator) GenerateChat() error {
	ctx := g.buildChatContext()
	if ctx == nil {
		return nil
	}

	// Prerequisite check: auth enabled AND user model exists.
	if !ctx.AuthEnabled {
		fmt.Println("  ℹ️  Chat disabled (prerequisites not met: authentication.enabled + User model)")
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// schema_chat.sql — conversations + messages tables.
	if err := g.RenderTo("shared/db/chat_schema.sql",
		g.resolvePaths().DBDir+"/schema/schema_chat.sql", ctx); err != nil {
		return err
	}

	// chat.sql — sqlc Chat* queries.
	if err := g.RenderTo("shared/db/chat_queries.sql",
		g.resolvePaths().DBDir+"/queries/chat.sql", ctx); err != nil {
		return err
	}

	// chat_response.go — ConversationResponse / MessageResponse / UserResponse.
	if err := g.RenderTo("shared/pkg/response/chat_response.go",
		g.resolvePaths().ResponseDir+"/chat_response.go", ctx); err != nil {
		return err
	}

	// chat_dto.go — SendMessageRequest / MarkReadRequest.
	if err := g.RenderTo("shared/pkg/dto/chat_dto.go",
		g.resolvePaths().DTODir+"/chat_dto.go", ctx); err != nil {
		return err
	}

	// chat.go controller — when chat.controller.enabled.
	if ctx.ControllerEnabled {
		if err := g.RenderTo("internal/api/handlers/chat.go",
			prefix+"internal/api/handlers/chat.go", ctx); err != nil {
			return err
		}
	}

	// web_chat_handler.go — when chat.web_dashboard.enabled.
	if ctx.Chat.WebDashboard != nil && ctx.Chat.WebDashboard.Enabled {
		if err := g.RenderTo("internal/web/dashboard/web_chat_handler.go",
			prefix+"internal/web/dashboard/web_chat_handler.go", ctx); err != nil {
			return err
		}
	}

	// Chat admin HTML page (the full conversations + messages UI with
	// WebSocket real-time updates, user search, system notifications,
	// search-data autocomplete, typing indicators) — emitted write-once
	// under html/templates/chat/admin.html when chat.web_dashboard.enabled.
	// Hand-maintained after first generation so the user can customize
	// the Alpine.js chatApp() component + the /chat/* API URLs.
	if ctx.Chat.WebDashboard != nil && ctx.Chat.WebDashboard.Enabled {
		if err := g.GenerateChatDashboard(); err != nil {
			return err
		}
	}

	return nil
}

// GenerateChatDashboard emits the chat admin HTML page (the full
// conversations + messages admin UI with WebSocket real-time updates, user
// search, system notifications, search-data autocomplete, typing
// indicators) as a write-once file under html/templates/chat/admin.html.
// Uses the existing writeOnceTmpl mechanism (raw text, not executed) so
// the user can hand-edit the page after first generation and re-running
// the generator keeps their edits.
//
// Runtime context (supplied by the chat dashboard page handler at request
// time, NOT by the generator):
//
//	.dashBase  — exposed via window.DASH_BASE so the JS can prefix every
//	             API URL. The page also references u() from
//	             /static/superadmin/js/base.js.
//	.trans     — i18n strings map.
//	.perms     — RBAC permissions map (gates New Chat + Notify + Send
//	             buttons via perms['chat.manage']).
func (g *Generator) GenerateChatDashboard() error {
	if g.Config == nil || g.Config.Chat == nil {
		return nil
	}
	if g.Config.Chat.WebDashboard == nil || !g.Config.Chat.WebDashboard.Enabled {
		return nil
	}

	ctx := map[string]interface{}{
		"Config": g.Config,
	}
	relPath := "html/templates/chat/admin.html"
	if err := g.writeOnceTmpl("html/chat/admin.html", relPath, ctx); err != nil {
		return fmt.Errorf("emit chat admin page: %w", err)
	}
	return nil
}

// retypeUserIDColumns makes user-id FK columns use the real SQL type of
// the user PK (e.g. UUID). The *BaseFields builders only see the Go type
// ("string") and so always emit TEXT, which cannot reference a uuid
// column — Postgres refuses the FK ("incompatible types: text and uuid").
func retypeUserIDColumns(cols []EmailColumn, sqlType string, names ...string) {
	if sqlType == "" {
		return
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	for i := range cols {
		if want[cols[i].Name] {
			cols[i].SQLType = strings.ToUpper(sqlType)
		}
	}
}

// normalizeFeatureColumns makes SQL nullability follow the Go type.
//
// sqlc derives the Go type of a column from the SQL: nullable columns
// become *T, NOT NULL ones become T. These feature tables declare the Go /
// response type separately, so a column such as `status varchar(20) DEFAULT
// 'unread'` (nullable in SQL) came back from sqlc as *string while the
// generated response struct said `string` — "cannot use m.Status (*string)
// as string value in struct literal". A non-pointer Go type is therefore
// NOT NULL (with a zero-value default); a pointer type stays nullable.
func normalizeFeatureColumns(cols []EmailColumn) {
	for i := range cols {
		c := &cols[i]
		if c.PK || c.AutoInc || c.Kind == "json_raw" {
			continue
		}
		if strings.HasPrefix(c.GoType, "*") || c.Nullable {
			c.NotNull = false
			continue
		}
		c.NotNull = true
		if c.Default == "" {
			c.Default = zeroSQLDefault(c.SQLType)
		}
	}
}

// zeroSQLDefault returns a SQL literal zero value for a column type ("" if
// there is no sensible one).
func zeroSQLDefault(sqlType string) string {
	t := strings.ToLower(strings.TrimSpace(sqlType))
	switch {
	case strings.Contains(t, "char"), t == "text", t == "citext":
		return "''"
	case strings.Contains(t, "int"), strings.Contains(t, "serial"),
		strings.Contains(t, "double"), strings.Contains(t, "numeric"),
		strings.Contains(t, "real"), strings.Contains(t, "float"):
		return "0"
	case t == "boolean", t == "bool":
		return "false"
	case strings.HasPrefix(t, "timestamp"):
		return "now()"
	case t == "uuid", t == "jsonb", t == "json":
		return ""
	}
	return ""
}

package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// ──────────────────────────────────────────────────────────────────────
// context types
// ──────────────────────────────────────────────────────────────────────

// IMAPContext is the per-run template context for every IMAP/email template.
type IMAPContext struct {
	Config     *config.Config
	Project    *modules.Project
	Auth       *modules.Authentication
	RBAC       *modules.RBAC
	Email      *modules.Email
	IMAP       *modules.IMAP
	Middleware *modules.Middleware
	Paths      PathsInfo
	UserIDType UserIDTypeInfo
	UserModel  *modules.Model

	// ── computed ──
	HasUserModel bool
	AuthEnabled  bool
	EmailEnabled bool // email.enabled OR auto-set by email_verification
	RBACEnabled  bool

	// ── per-endpoint resolved controller config ──
	ControllerMethods map[string]*IMAPControllerMethodResolved

	// ── dashboard normalized ──
	DashPagesInbox bool
	DashPagesSent  bool
	DashNeedUser   bool
	DashBasePath   string
	ShowSent       bool // DashPagesSent AND imap.FetchSent

	// ── email_messages table metadata (sql_columns / insert_columns / update_columns) ──
	Table *EmailTable

	// ── SMTP env names with defaults applied ──
	SMTPHostEnv     string
	SMTPPortEnv     string
	SMTPUserEnv     string
	SMTPPasswordEnv string
}

// IMAPControllerMethodResolved is one per-endpoint block with auto_generate_all
// defaulting applied (Enabled defaults to auto flag).
type IMAPControllerMethodResolved struct {
	Enabled    bool
	Middleware []string
}

var imapControllerMethodNames = []string{
	"GetEmailsList", "GetEmailDetail", "SendEmail", "MarkEmailRead", "RefreshEmails",
}

// build_table('email_messages', ...) produces. Drives email_schema.sql.tmpl,
// email_queries.sql.tmpl, email_dto.go.tmpl, and email_response.go.tmpl.
type EmailTable struct {
	Name              string        // "email_messages"
	TableQ            string        // quoted if reserved (email_messages is not → bare)
	SQLColumns        []EmailColumn // 12 base columns (no timestamps)
	InsertColumns     []EmailColumn // excludes auto_inc
	UpdateColumns     []EmailColumn // excludes pk
	SoftDeleteEnabled bool
	SelectList        string       // comma-joined column_q's + created_at, updated_at, deleted_at
	PKColumn          *EmailColumn // pointer to the PK column (id) for quick lookup
}

// EmailColumn is one column on the email_messages table.
type EmailColumn struct {
	Name         string // Go field name (sqlc): "MessageID", "From", "To", "UserID"
	Column       string // snake_case db column: "message_id", "from", "to", "user_id"
	ColumnQ      string // quoted if reserved: "\"from\"" for "from", else bare
	GoType       string // sqlc Go type: "string", "int64", "bool", "*string", "*int64"
	SQLType      string // Postgres column type: "varchar(255)", "text", "bigint", "boolean"
	ResponseType string // response struct type: "string", "*string", "json.RawMessage"
	Kind         string // "scalar" | "time" | "json_raw"
	IsTimeField  bool
	Omitempty    bool
	Nullable     bool
	PK           bool
	AutoInc      bool
	NotNull      bool
	Unique       bool
	Index        bool
	Default      string     // SQL literal: "'unread'", "true", "false", ""
	Ref          *ColumnRef // FK reference (only user_id has one)
}

// ColumnRef is one FK reference — table + ON DELETE action.
type ColumnRef struct {
	Table    string // quoted users table name
	OnDelete string // "SET NULL" | "CASCADE" | "RESTRICT" | ...
}

// buildEmailTable constructs the email_messages table metadata.
// The schema is FIXED (12 base columns + 3 timestamps); only the user_id
// type is dynamic (BIGINT for int64 PKs, TEXT for string PKs) — derived
// from UserIDType.
func buildEmailTable(uid UserIDTypeInfo, usersTable string) *EmailTable {
	// user_id column type depends on the user PK type.
	uidSQLType := "BIGINT"
	uidGoType := "*int64" // nullable (FK with ON DELETE SET NULL)
	uidResponseType := "*int64"
	if uid.GoType == "string" {
		uidSQLType = "TEXT"
		uidGoType = "*string"
		uidResponseType = "*string"
		if uid.SQLType == "uuid" {
			uidSQLType = "UUID" // FK to a uuid PK must itself be uuid
		}
	}

	cols := []EmailColumn{
		{Name: "ID", Column: "id", ColumnQ: "id", GoType: "int64", SQLType: "BIGSERIAL", ResponseType: "int64", Kind: "scalar", PK: true, AutoInc: true, NotNull: true},
		{Name: "MessageID", Column: "message_id", ColumnQ: "message_id", NotNull: true, GoType: "string", SQLType: "varchar(255)", ResponseType: "string", Kind: "scalar", Index: true},
		{Name: "From", Column: "from", ColumnQ: coercion.QuoteIdent("from"), GoType: "string", SQLType: "varchar(255)", ResponseType: "string", Kind: "scalar", NotNull: true, Index: true},
		{Name: "To", Column: "to", ColumnQ: coercion.QuoteIdent("to"), GoType: "string", SQLType: "varchar(255)", ResponseType: "string", Kind: "scalar", NotNull: true, Index: true},
		{Name: "Subject", Column: "subject", ColumnQ: "subject", GoType: "string", SQLType: "varchar(255)", ResponseType: "string", Kind: "scalar", NotNull: true},
		{Name: "Body", Column: "body", ColumnQ: "body", GoType: "string", SQLType: "text", NotNull: true, ResponseType: "string", Kind: "scalar"},
		{Name: "Direction", Column: "direction", ColumnQ: "direction", GoType: "string", NotNull: true, SQLType: "varchar(20)", ResponseType: "string", Kind: "scalar", Index: true},
		{Name: "Status", Column: "status", ColumnQ: "status", GoType: "string", NotNull: true, SQLType: "varchar(20)", ResponseType: "string", Kind: "scalar", Default: "'unread'", Index: true},
		{Name: "IsHTML", Column: "is_html", ColumnQ: "is_html", GoType: "bool", NotNull: true, SQLType: "boolean", ResponseType: "bool", Kind: "scalar", Default: "true"},
		{Name: "IsStarred", Column: "is_starred", ColumnQ: "is_starred", NotNull: true, GoType: "bool", SQLType: "boolean", ResponseType: "bool", Kind: "scalar", Default: "false", Index: true},
		{Name: "IsImportant", Column: "is_important", ColumnQ: "is_important", NotNull: true, GoType: "bool", SQLType: "boolean", ResponseType: "bool", Kind: "scalar", Default: "false", Index: true},
		{Name: "UserID", Column: "user_id", ColumnQ: "user_id", GoType: uidGoType, SQLType: uidSQLType, ResponseType: uidResponseType, Kind: "scalar", NotNull: false, Nullable: false, Omitempty: true, Index: true, Ref: &ColumnRef{Table: usersTable, OnDelete: "SET NULL"}},
	}

	normalizeFeatureColumns(cols)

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
	names = append(names, "created_at", "updated_at", "deleted_at")

	return &EmailTable{
		Name:              "email_messages",
		TableQ:            coercion.QuoteIdent("email_messages"),
		SQLColumns:        cols,
		InsertColumns:     insertCols,
		UpdateColumns:     updateCols,
		SoftDeleteEnabled: true,
		SelectList:        strings.Join(names, ", "),
		PKColumn:          &cols[0], // id is always first
	}
}

// Returns nil when both imap AND email are disabled.
func (g *Generator) buildIMAPContext() *IMAPContext {
	cfg := g.Config
	if cfg.IMAP == nil && cfg.Email == nil {
		return nil
	}
	if cfg.IMAP != nil && !cfg.IMAP.Enabled && (cfg.Email == nil || !cfg.Email.Enabled) {
		return nil
	}

	// Default-nil-safe for templates that dereference .Auth / .RBAC / .Email / .IMAP.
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
	var email *modules.Email
	if cfg.Email != nil {
		email = cfg.Email
	} else {
		email = &modules.Email{}
	}
	var imap *modules.IMAP
	if cfg.IMAP != nil {
		imap = cfg.IMAP
	} else {
		imap = &modules.IMAP{}
	}
	if cfg.Middleware == nil {
		cfg.Middleware = &modules.Middleware{}
	}

	ctx := &IMAPContext{
		Config:            cfg,
		Project:           &cfg.Project,
		Auth:              auth,
		RBAC:              rbac,
		Email:             email,
		IMAP:              imap,
		Middleware:        cfg.Middleware,
		Paths:             g.resolvePaths(),
		UserIDType:        g.resolveUserIDType(),
		ControllerMethods: map[string]*IMAPControllerMethodResolved{},
	}

	// Resolve user model + flags.
	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	ctx.HasUserModel = ctx.UserModel != nil
	ctx.AuthEnabled = auth.Enabled && ctx.HasUserModel
	ctx.RBACEnabled = rbac.Enabled && ctx.HasUserModel

	// Email-enabled: explicit enabled OR auto-set by email_verification.
	ctx.EmailEnabled = email.Enabled
	if auth.EmailVerification.Enabled {
		ctx.EmailEnabled = true
	}

	// as defaults when the user omits smtp_user_env / smtp_password_env).
	ctx.SMTPHostEnv = or2(email.SMTPHostEnv, "SMTP_HOST")
	ctx.SMTPPortEnv = or2(email.SMTPPortEnv, "SMTP_PORT")
	ctx.SMTPUserEnv = or2(email.SMTPUserEnv, "SMTP_EMAIL")
	ctx.SMTPPasswordEnv = or2(email.SMTPPasswordEnv, "SMTP_EMAIL_PASSWORD")

	// Per-endpoint controller config — apply auto_generate_all defaulting.
	ctrl := &imap.Controller
	if ctrl.Enabled {
		auto := ctrl.AutoGenerateAll
		for _, name := range imapControllerMethodNames {
			ep := imapControllerEndpointByName(ctrl, name)
			resolved := &IMAPControllerMethodResolved{
				Enabled:    auto, // default for absent methods = auto flag
				Middleware: []string{},
			}
			if ep != nil {
				resolved.Enabled = ep.Enabled
				resolved.Middleware = ep.Middleware
				if resolved.Middleware == nil {
					resolved.Middleware = []string{}
				}
			}
			ctx.ControllerMethods[name] = resolved
		}
	}

	// Web dashboard normalization (inbox + sent pages, need_user default true).
	wd := imap.WebDashboard
	if wd != nil && wd.Enabled {
		ctx.DashBasePath = wd.BasePath
		if ctx.DashBasePath == "" {
			ctx.DashBasePath = "/dashboard/emails"
		}
		// Pages default: inbox=true, sent=true.
		ctx.DashPagesInbox = true
		ctx.DashPagesSent = true
		if wd.Pages != nil {
			if v, ok := wd.Pages["inbox"]; ok {
				ctx.DashPagesInbox = v
			}
			if v, ok := wd.Pages["sent"]; ok {
				ctx.DashPagesSent = v
			}
		}
		// need_user defaults to true for IMAP (the dashboard needs to identify the user).
		ctx.DashNeedUser = true
		if wd.Context != nil && wd.Context.NeedUser != nil {
			ctx.DashNeedUser = *wd.Context.NeedUser
		}
		// ShowSent = sent page enabled AND imap.fetch_sent=true.
		ctx.ShowSent = ctx.DashPagesSent && imap.FetchSent
	}

	// Build the email_messages table metadata (only when imap is enabled —
	// the schema + queries only emit then).
	if imap.Enabled {
		userTable := ""
		if ctx.UserModel != nil {
			userTable = ctx.UserModel.TableName
		}
		if userTable == "" {
			userTable = snakeCase(cfg.Project.UserModelName) + "s"
		}
		ctx.Table = buildEmailTable(ctx.UserIDType, coercion.QuoteIdent(userTable))
	}

	return ctx
}

// imapControllerEndpointByName looks up the per-endpoint config struct on the
// raw IMAPController. Returns nil when the user didn't configure that endpoint
// (the field is a *IMAPEndpoint — nil when the YAML block is absent).
func imapControllerEndpointByName(ctrl *modules.IMAPController, name string) *modules.IMAPEndpoint {
	switch name {
	case "GetEmailsList":
		return ctrl.GetEmailsList
	case "GetEmailDetail":
		return ctrl.GetEmailDetail
	case "SendEmail":
		return ctrl.SendEmail
	case "MarkEmailRead":
		return ctrl.MarkEmailRead
	case "RefreshEmails":
		return ctrl.RefreshEmails
	}
	return nil
}

// ──────────────────────────────────────────────────────────────────────
// generation entrypoint
// ──────────────────────────────────────────────────────────────────────

// GenerateIMAP emits the email + IMAP artefacts. Called from GenerateAll()
// after GenerateRBAC() so the IMAP artefacts land last.
//
// No-op when both imap AND email are disabled.
func (g *Generator) GenerateIMAP() error {
	ctx := g.buildIMAPContext()
	if ctx == nil {
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// sendMail.go — when email.enabled (SMTP helpers).
	if ctx.EmailEnabled {
		if err := g.RenderTo("shared/pkg/email/sendMail.go",
			g.resolvePaths().EmailDir+"/sendMail.go", ctx); err != nil {
			return err
		}
	}

	// Everything below is gated on imap.enabled.
	if !ctx.IMAP.Enabled {
		return nil
	}

	// email_schema.sql — email_messages table.
	if err := g.RenderTo("shared/db/email_schema.sql",
		g.resolvePaths().DBDir+"/schema/schema_email.sql", ctx); err != nil {
		return err
	}

	// email_queries.sql — sqlc Email* queries.
	if err := g.RenderTo("shared/db/email_queries.sql",
		g.resolvePaths().DBDir+"/queries/email.sql", ctx); err != nil {
		return err
	}

	// service.go — IMAP fetch service.
	if err := g.RenderTo("shared/pkg/email/service.go",
		g.resolvePaths().EmailDir+"/service.go", ctx); err != nil {
		return err
	}

	ctrlEnabled := ctx.IMAP.Controller.Enabled
	wdEnabled := ctx.IMAP.WebDashboard != nil && ctx.IMAP.WebDashboard.Enabled

	// email.go controller — when imap.controller.enabled.
	if ctrlEnabled {
		if err := g.RenderTo("internal/api/handlers/email.go",
			prefix+"internal/api/handlers/email.go", ctx); err != nil {
			return err
		}
	}

	// email.go dashboard — when imap.web_dashboard.enabled.
	if wdEnabled {
		if err := g.RenderTo("internal/web/dashboard/email.go",
			prefix+"internal/web/dashboard/email.go", ctx); err != nil {
			return err
		}
	}

	// email_response.go — when controller OR dashboard enabled.
	if ctrlEnabled || wdEnabled {
		if err := g.RenderTo("shared/pkg/response/email_response.go",
			g.resolvePaths().ResponseDir+"/email_response.go", ctx); err != nil {
			return err
		}
	}

	// email_dto.go — when controller.SendEmail.enabled AND email.enabled.
	if ctrlEnabled && ctx.ControllerMethods["SendEmail"] != nil && ctx.ControllerMethods["SendEmail"].Enabled && ctx.EmailEnabled {
		if err := g.RenderTo("shared/pkg/dto/email_dto.go",
			g.resolvePaths().DTODir+"/email_dto.go", ctx); err != nil {
			return err
		}
	}

	// Email admin HTML page (Inbox + Sent + Starred + Important UI with
	// CKEditor compose modal + user search + bulk actions) — emitted
	// write-once under html/templates/email/admin.html when
	// imap.web_dashboard.enabled. Also emits the 3 superadmin partials
	// the admin page references via {{template "superadmin/partials/..."}}
	// (sidebar, overlay, header) — stubs the user hand-edits to mirror
	// the dashboard's existing sidebar/header/overlay.
	if wdEnabled {
		if err := g.GenerateIMAPDashboard(); err != nil {
			return err
		}
	}

	return nil
}

// GenerateIMAPDashboard emits the IMAP/email admin HTML page (Inbox + Sent +
// Starred + Important admin UI with CKEditor compose modal, user search,
// bulk actions, pagination) as a write-once file under
// html/templates/email/admin.html. Also emits the 3 superadmin partials
// (sidebar, overlay, header) the admin page references via
// {{template "superadmin/partials/..."}}. Uses the existing writeOnceTmpl
// mechanism (raw text, not executed) so the user can hand-edit the page +
// the partials after first generation and re-running the generator keeps
// their edits.
//
// Runtime context (supplied by the email dashboard page handler at request
// time, NOT by the generator):
//
//	.csrfToken    — exposed via the <meta name="csrf-token"> tag.
//	.dashBase     — exposed via window.DASH_BASE so the JS can prefix
//	                every API URL.
//	.inboxType    — initial inbox type ('inbound' | 'outbound' | 'starred'
//	                | 'important') — drives the page title + initial list.
//	.totalCount   — total email count for the initial list.
//	.unreadCount  — unread email count for the Inbox badge.
//	.offset       — pagination offset for the initial list.
//	.limit        — pagination limit (page size).
//	.trans        — i18n strings (hand-edit to add {{.trans.*}} keys).
//	.perms        — RBAC permissions map (gates Compose/Refresh/Delete buttons).
func (g *Generator) GenerateIMAPDashboard() error {
	if g.Config == nil || g.Config.IMAP == nil {
		return nil
	}
	if g.Config.IMAP.WebDashboard == nil || !g.Config.IMAP.WebDashboard.Enabled {
		return nil
	}

	// Context is intentionally minimal — the page's runtime context
	// (.csrfToken, .dashBase, .inboxType, .totalCount, .unreadCount,
	// .offset, .limit, .trans, .perms) is supplied by the email
	// dashboard handler, NOT by the generator. We just need a non-nil
	// ctx so writeOnceTmpl's signature is satisfied.
	ctx := map[string]interface{}{
		"Config": g.Config,
	}

	files := []struct{ tmpl, path string }{
		// The main email admin page.
		{"html/email/admin.html", "html/templates/email/admin.html"},
		// The 3 superadmin partials the admin page references via
		// {{template "superadmin/partials/..."}}. These are STUBS —
		// the user hand-edits them to mirror the dashboard's
		// sidebar/header/overlay after first generation.
		{"html/superadmin/partials/sidebar.html", "html/templates/superadmin/partials/sidebar.html"},
		{"html/superadmin/partials/overlay.html", "html/templates/superadmin/partials/overlay.html"},
		{"html/superadmin/partials/header.html", "html/templates/superadmin/partials/header.html"},
	}
	for _, f := range files {
		if err := g.writeOnceTmpl(f.tmpl, f.path, ctx); err != nil {
			return fmt.Errorf("emit IMAP dashboard file %s: %w", f.path, err)
		}
	}
	return nil
}

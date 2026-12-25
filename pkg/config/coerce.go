package config

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// sortedSocialProviders returns the social-auth provider names in stable
// alphabetical order, so injected user-model fields (and therefore the
// generated users-table column order) are reproducible run to run.
func sortedSocialProviders(m map[string]modules.SocialProvider) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ensureModelFields runs the per-model coercion passes:
//
//  1. Inject an ID field if missing (default: int64, primary, auto_increment).
//  2. On the user model only: inject auth fields (Email, Username, Password,
//     Verified, AuthProvider, <Provider>ID, FCMToken) based on which auth
//     features are enabled — these are the AUTO-INJECTED fields the YAML
//     SECTION 2 documents ("If you define them manually in `models:`,
//     YOUR definition wins.").
//  3. Coerce every field through Registry.CoerceField (gorm: tag → direct
//     attrs, type kind resolution, default literal, omitempty, dto_type).
//
// This is the load-time "use coercions, don't define struct options"
// shim: users can write any of the five spellings of the same idea; the
// coerced Field list is always the canonical one.
func ensureModelFields(c *Config, errs *errors.ErrorList) {
	if c.Project.UserModelName == "" {
		// Already flagged by Project.Validate(). Skip injection so we
		// don't accidentally treat every model as the user model.
		return
	}
	for i := range c.Models {
		m := &c.Models[i]
		ensureIDField(m, errs)
		if m.Name == c.Project.UserModelName {
			injectUserAuthFields(m, c, errs)
		}
	}
	// Needs every model's PK (incl. injected IDs), so it runs last.
	alignForeignKeyTypes(c, errs)
}

// alignForeignKeyTypes makes every relation's foreign-key field carry the
// type of the primary key it points at. The FK field's NAME is free (it is
// whatever `foreign_key:` says) — only its TYPE is forced:
//
//   - belongs_to : FK lives on THIS model → type of rel.Model's PK
//   - has_one / has_many : FK lives on rel.Model → type of THIS model's PK
//
// Example: User.ID is `string` + sql_type uuid, Comment.UserID is declared
// int64 → UserID becomes string / uuid, otherwise the schema has an
// `int64 REFERENCES uuid` FK and every handler mixes int64 and string ids.
// A pointer (`*int64`, nullable FK) stays a pointer. many_to_many has no FK
// field on either model (join table), so it is skipped. A corrected field
// is reported as a warning so the YAML can be fixed at the source.
func alignForeignKeyTypes(c *Config, errs *errors.ErrorList) {
	byName := map[string]*modules.Model{}
	for i := range c.Models {
		byName[c.Models[i].Name] = &c.Models[i]
	}
	pkOf := func(m *modules.Model) *coercion.RawField {
		for i := range m.Fields {
			if m.Fields[i].Primary {
				return &m.Fields[i]
			}
		}
		return nil
	}
	findField := func(m *modules.Model, name string) *coercion.RawField {
		want := lowerNoUnderscore(name)
		for i := range m.Fields {
			if lowerNoUnderscore(m.Fields[i].Name) == want {
				return &m.Fields[i]
			}
		}
		return nil
	}

	for i := range c.Models {
		m := &c.Models[i]
		for _, rel := range m.Relations {
			target := byName[rel.Model]
			if target == nil {
				continue
			}
			var owner, ref *modules.Model
			var fkName string
			switch rel.Type {
			case "belongs_to":
				owner, ref = m, target
				fkName = rel.ForeignKey
				if fkName == "" {
					fkName = rel.Model + "ID"
				}
			case "has_one", "has_many":
				owner, ref = target, m
				fkName = rel.ForeignKey
				if fkName == "" {
					fkName = m.Name + "ID"
				}
			default:
				continue
			}
			pk := pkOf(ref)
			fk := findField(owner, fkName)
			if pk == nil || fk == nil || fk.Primary {
				continue
			}
			base := strings.TrimPrefix(strings.TrimSpace(pk.YAMLType), "*")
			if base == "" {
				base = strings.TrimPrefix(strings.TrimSpace(pk.Type), "*")
			}
			if base == "" {
				continue
			}
			want := base
			if strings.HasPrefix(strings.TrimSpace(fk.YAMLType), "*") {
				want = "*" + base // nullable FK stays nullable
			}
			wantSQL := fkSQLTypeFor(pk)
			curType := strings.TrimSpace(fk.YAMLType)
			if curType == want && strings.EqualFold(strings.TrimSpace(fk.SQLType), wantSQL) {
				continue
			}
			errs.AddWarning("models", owner.Name+"."+fk.Name, "model.fk_type_mismatch",
				"%s.%s references %s.%s (%s) but was declared %s%s — type changed to %s%s.",
				owner.Name, fk.Name, ref.Name, pk.Name, base, curType,
				sqlSuffix(fk.SQLType), want, sqlSuffix(wantSQL))
			fk.YAMLType = want
			fk.Type = want
			fk.SQLType = wantSQL
			fk.AutoIncrement = false
		}
	}
}

// fkSQLTypeFor returns the sql_type an FK column needs to reference pk:
// the PK's explicit sql_type (serial types collapse to their integer
// type), or "" so the column type is inferred from the Go type.
func fkSQLTypeFor(pk *coercion.RawField) string {
	t := strings.TrimSpace(pk.SQLType)
	switch strings.ToLower(t) {
	case "bigserial":
		return "bigint"
	case "serial":
		return "integer"
	case "smallserial":
		return "smallint"
	}
	return t
}

func sqlSuffix(t string) string {
	if strings.TrimSpace(t) == "" {
		return ""
	}
	return " (sql_type " + t + ")"
}

// ensureIDField injects {name: ID, type: int64, primary: true, auto_increment: true, json: id}
// if no field named id (case-insensitive) is declared. If the user DID
// declare an ID field, the user's type, json, and other attrs win — we
// only force `primary: true` and rename the field to `ID`.
func ensureIDField(m *modules.Model, errs *errors.ErrorList) {
	for i := range m.Fields {
		if name := m.Fields[i].Name; strings.EqualFold(name, "id") {
			m.Fields[i].Name = "ID"
			m.Fields[i].Primary = true
			if m.Fields[i].JSON == "" {
				m.Fields[i].JSON = "id"
			}
			return
		}
	}
	m.Fields = append([]coercion.RawField{{
		Field: coercion.Field{
			Name:          "ID",
			YAMLType:      "int64",
			Type:          "int64",
			Kind:          coercion.KindScalar,
			PGType:        "BIGINT",
			Primary:       true,
			AutoIncrement: true,
			JSON:          "id",
		},
	}}, m.Fields...)
}

// injectUserAuthFields auto-injects the auth fields the YAML SECTION 2
// documents as AUTO-INJECTED. For each block (email_password, social_auth,
// email_verification, fcm), if enabled and the corresponding field is
// missing from the user model, append the canonical field. User-defined
// fields ALWAYS win (we don't overwrite an existing field).
func injectUserAuthFields(m *modules.Model, c *Config, errs *errors.ErrorList) {
	if c.Authentication == nil {
		return
	}
	auth := c.Authentication
	existingNames := map[string]bool{}
	for _, f := range m.Fields {
		existingNames[f.Name] = true
		existingNames[lowerNoUnderscore(f.Name)] = true
	}

	addIfMissing := func(name, ftype string, attrs ...func(*coercion.Field)) {
		if existingNames[name] || existingNames[lowerNoUnderscore(name)] {
			return
		}
		f := coercion.Field{
			Name:     name,
			YAMLType: ftype,
			Type:     ftype,
			Kind:     coercion.KindScalar,
			JSON:     coercion.ToSnakeCase(name),
		}
		// apply attr setters (index, unique, not_null, default, ...)
		for _, set := range attrs {
			set(&f)
		}
		// Resolve DTO type now (not via CoerceField since we already
		// know the kind — CoerceField would also be fine, but we want
		// to skip the gorm: parsing path for these synthesised fields).
		f.DTOType = f.Type
		m.Fields = append(m.Fields, coercion.RawField{Field: f})
		// remember it, otherwise a second call with the same name (e.g.
		// AuthProvider once per enabled social provider) re-adds the
		// field and the generated CREATE TABLE gets duplicate columns.
		existingNames[name] = true
		existingNames[lowerNoUnderscore(name)] = true
	}

	// register_fields → model columns. The auth SQL templates emit
	// `SELECT ... WHERE <field> = $1` for every unique register field
	// (e.g. phone → GetUserByPhone); without the column the generated
	// queries reference a column that does not exist and sqlc fails.
	for _, rf := range auth.Identifier.RegisterFields {
		if rf.FileUpload || rf.Field == "" {
			continue
		}
		ftype := rf.Type
		if ftype == "" {
			ftype = "string"
		}
		isPtr := strings.HasPrefix(ftype, "*")
		rf := rf
		addIfMissing(snakeToPascal(rf.Field), ftype,
			func(f *coercion.Field) {
				f.Unique = rf.Unique
				f.Index = rf.Unique
				f.NotNull = rf.Required && !isPtr
				if rf.Validation != "" {
					f.Validate = rf.Validation
				}
			})
	}

	// Identifier login methods → Email / Username
	for _, lm := range auth.Identifier.LoginMethods {
		if !lm.Enabled {
			continue
		}
		switch lm.Field {
		case "email", "email_or_username", "username_or_email":
			addIfMissing("Email", "string",
				func(f *coercion.Field) {
					f.Unique = true
					f.NotNull = true
					f.Index = true
					f.Validate = "required,email"
				})
		}
		switch lm.Field {
		case "username", "email_or_username", "username_or_email":
			addIfMissing("Username", "string",
				func(f *coercion.Field) {
					f.Unique = true
					f.NotNull = true
					f.Index = true
					f.Validate = "required,min=3,max=50,alphanum"
				})
		}
	}

	// email_password → Password
	if auth.EmailPassword.Enabled {
		addIfMissing("Password", "string",
			func(f *coercion.Field) { f.NotNull = true; f.JSON = "-" })
	}

	// email_verification → Verified
	if auth.EmailVerification.Enabled {
		addIfMissing("Verified", "bool",
			func(f *coercion.Field) { f.Default = false })
	}

	// social_auth.<provider> → AuthProvider + <Provider>ID
	// Sorted by provider name: map iteration order is random, and the
	// injected field order determines the users-table column order in the
	// generated schema — without this, two runs of the same config could
	// produce different SQL.
	for _, provider := range sortedSocialProviders(auth.SocialAuth) {
		p := auth.SocialAuth[provider]
		if !p.Enabled {
			continue
		}
		addIfMissing("AuthProvider", "string",
			func(f *coercion.Field) { f.Default = "local" })
		// <Provider>ID — e.g. GoogleID, FacebookID
		pID := provider + "ID"
		// Capitalise the first letter only (GoogleID, FacebookID)
		if len(provider) > 0 {
			pID = upperFirst(provider) + "ID"
		}
		addIfMissing(pID, "*string",
			func(f *coercion.Field) { f.Index = true })
	}

	// rbac → the role column every middleware reads (rbac.model_field). String-typed;
	// declare an enum field with that name in the model to use an enum instead.
	if c.RBAC != nil && c.RBAC.Enabled && c.RBAC.ModelField != "" {
		addIfMissing(snakeToPascal(c.RBAC.ModelField), "string",
			func(f *coercion.Field) {
				f.NotNull = true
				f.Index = true
				if c.RBAC.DefaultRole != "" {
					f.Default = c.RBAC.DefaultRole
				}
			})
	}

	// fcm → FCMToken
	if c.FCM != nil && c.FCM.Enabled {
		addIfMissing("FCMToken", "*string",
			func(f *coercion.Field) { f.Index = true })
	}
}

// validateDependencyMatrix enforces the YAML SECTION 13 MASTER DEPENDENCY
// MATRIX at the config level (cross-module rules a single module's
// Validate() can't see because they span two top-level sections).
func validateDependencyMatrix(c *Config, errs *errors.ErrorList) {
	// 1. user_model_name MUST match a model.
	userFound := false
	for _, m := range c.Models {
		if m.Name == c.Project.UserModelName {
			userFound = true
			break
		}
	}
	if !userFound && c.Project.UserModelName != "" {
		errs.AddError("project", "project.user_model_name", "project.user_model_not_found",
			"project.user_model_name %q matches no model under `models:` — fatal.",
			c.Project.UserModelName)
	}

	// 2. rbac/imap/chat/websocket enabled → authentication.enabled.
	authOn := c.Authentication != nil && c.Authentication.Enabled
	if !authOn {
		if c.RBAC != nil && c.RBAC.Enabled {
			errs.AddError("rbac", "rbac", "rbac.requires_auth",
				"rbac.enabled=true but authentication.enabled is false.")
		}
		if c.IMAP != nil && c.IMAP.Enabled {
			errs.AddError("imap", "imap", "imap.requires_auth",
				"imap.enabled=true but authentication.enabled is false.")
		}
		if c.Chat != nil && c.Chat.Enabled {
			errs.AddError("chat", "chat", "chat.requires_auth",
				"chat.enabled=true but authentication.enabled is false.")
		}
		if c.WebSocket != nil && c.WebSocket.Enabled {
			errs.AddError("websocket", "websocket", "websocket.requires_auth",
				"websocket.enabled=true but authentication.enabled is false.")
		}
	}

	// 3. middleware.dashboard requires rbac.enabled + roles[].dashboard_path.
	if c.Middleware != nil && c.Middleware.Dashboard.Enabled {
		if c.RBAC == nil || !c.RBAC.Enabled {
			errs.AddError("middleware", "middleware.dashboard", "dashboard.requires_rbac",
				"middleware.dashboard.enabled=true requires rbac.enabled=true.")
		}
	}

	// 3a. Every web_auth / api_auth claim is read straight off the user row, so it must
	// be a field of the user model; otherwise the generated code does not compile.
	if authOn && userFound && c.Middleware != nil {
		have := map[string]bool{"created_at": true, "updated_at": true}
		for _, m := range c.Models {
			if m.Name != c.Project.UserModelName {
				continue
			}
			for _, f := range m.Fields {
				have[coercion.ToSnakeCase(f.Name)] = true
			}
		}
		check := func(section string, on bool, claims []modules.WebAuthClaim) {
			for _, cl := range claims {
				if on && !have[coercion.ToSnakeCase(cl.Name)] {
					errs.AddError("middleware", "middleware."+section+".claims["+cl.Name+"]", "middleware.claim_unknown_field",
						"claim %q is not a field of the user model %q — add the field, or remove the claim.", cl.Name, c.Project.UserModelName)
				}
			}
		}
		check("api_auth", c.Middleware.APIAuth.Enabled, c.Middleware.APIAuth.Claims)
		check("web_auth", c.Middleware.WebAuth.Enabled, c.Middleware.WebAuth.Claims)
	}

	// 3b. DTO file uploads → storage.enabled: the handler saves them through the
	// shared storage package, which is only generated when storage is on.
	if c.Storage == nil || !c.Storage.Enabled {
		for _, m := range c.Models {
			for _, d := range m.DTOs {
				for _, f := range slices.Sorted(maps.Keys(d.FileFields)) {
					if d.FileFields[f] == "file" {
						errs.AddError("models", fmt.Sprintf("models[%s].dtos[%s].file_fields[%s]", m.Name, d.Name, f), "model.file_upload_no_storage",
							"%s accepts an uploaded file for %s but storage.enabled is false — turn storage on, or set the field to string to accept a URL.", d.Name, f)
					}
				}
			}
		}
	}

	// 3c. rbac_config only takes effect when rbac is on. Without it the CRUD
	// handlers carry no permission or ownership check at all.
	if c.RBAC == nil || !c.RBAC.Enabled {
		for _, m := range c.Models {
			if m.Controller != nil && m.Controller.Enabled && len(m.Controller.CRUDSettings.RBACConfig) > 0 {
				errs.AddWarning("models", fmt.Sprintf("models[%s].controller.crud_settings.rbac_config", m.Name), "model.rbac_config_ignored",
					"rbac.enabled is false, so the role rules of %s are ignored: callers who pass its middleware can read, change and delete every %s.", m.Name, m.Name)
			}
		}
	}

	// 3d. web_dashboard pages → template_engine.enabled: they are HTML templates.
	// Without the engine Gin and Chi projects do not compile and Fiber cannot render.
	if c.TemplateEngine == nil || !c.TemplateEngine.Enabled {
		need := func(module, owner string, on bool) {
			if on {
				errs.AddError(module, owner+".web_dashboard", "dashboard.requires_template_engine",
					"%s.web_dashboard.enabled=true requires template_engine.enabled=true.", owner)
			}
		}
		on := func(w *modules.WebDashboard) bool { return w != nil && w.Enabled }
		for _, m := range c.Models {
			need("models", "models["+m.Name+"]", on(m.WebDashboard))
			for _, get := range m.CustomGetters {
				need("models", "models["+m.Name+"].custom_getters["+get.Name+"]", on(get.WebDashboard))
			}
		}
		need("rbac", "rbac", c.RBAC != nil && c.RBAC.Enabled && c.RBAC.WebDashboard.Enabled)
		need("chat", "chat", c.Chat != nil && c.Chat.Enabled && on(c.Chat.WebDashboard))
		need("imap", "imap", c.IMAP != nil && c.IMAP.Enabled && on(c.IMAP.WebDashboard))
		need("fcm", "fcm", c.FCM != nil && c.FCM.Enabled && on(c.FCM.WebDashboard))
	}

	// 4. notifications.websocket → websocket.enabled.
	if c.Notifications != nil && c.Notifications.Enabled &&
		c.Notifications.WebSocket != nil && c.Notifications.WebSocket.Enabled {
		if c.WebSocket == nil || !c.WebSocket.Enabled {
			errs.AddError("notifications", "notifications.websocket", "notifications.requires_websocket",
				"notifications.websocket.enabled=true requires websocket.enabled=true (fatal).")
		}
	}

	// 5. notifications.push → fcm.enabled.
	if c.Notifications != nil && c.Notifications.Enabled &&
		c.Notifications.Push != nil && c.Notifications.Push.Enabled {
		if c.FCM == nil || !c.FCM.Enabled {
			errs.AddError("notifications", "notifications.push", "notifications.requires_fcm",
				"notifications.push.enabled=true requires fcm.enabled=true (fatal).")
		}
	}

	// 6. chat realtime → websocket.enabled (warning, REST-only fall-back).
	if c.Chat != nil && c.Chat.Enabled && c.Chat.RealtimeEnabled {
		if c.WebSocket == nil || !c.WebSocket.Enabled {
			errs.AddWarning("chat", "chat.realtime_enabled", "chat.no_websocket",
				"chat.realtime_enabled=true but websocket.enabled is false — chat falls back to REST only.")
		}
	}

	// 7. every middleware name referenced inside rbac.controller.middleware
	//    MUST exist in middleware.definitions (or be a built-in).
	knownMW := map[string]bool{
		"web_auth": true, "api_auth": true,
	}
	if c.Middleware != nil {
		for _, d := range c.Middleware.Definitions {
			knownMW[d.Name] = true
		}
	}
	checkMWRef := func(moduleName, path, mw string) {
		if mw == "" {
			return
		}
		if !knownMW[mw] {
			errs.AddWarning(moduleName, path, "middleware.unknown_reference",
				"middleware name %q is not declared in middleware.definitions and is not a built-in (web_auth, api_auth) — treated as no auth context.",
				mw)
		}
	}
	if c.RBAC != nil && c.RBAC.Controller.Enabled {
		for _, mw := range c.RBAC.Controller.Middleware {
			checkMWRef("rbac", "rbac.controller.middleware", mw)
		}
	}
	for _, m := range c.Models {
		if m.Controller == nil || !m.Controller.Enabled {
			continue
		}
		for _, mw := range m.Controller.Middleware {
			checkMWRef("models", "models["+m.Name+"].controller.middleware", mw)
		}
	}
}

// helpers
func lowerNoUnderscore(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_':
			continue
		case c >= 'A' && c <= 'Z':
			c += 32
		}
		out = append(out, c)
	}
	return string(out)
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	c := s[0]
	if c >= 'a' && c <= 'z' {
		c -= 32
	}
	return string(c) + s[1:]
}

// snakeToPascal turns "phone_number" / "phoneNumber" / "phone" into
// "PhoneNumber" / "PhoneNumber" / "Phone".
func snakeToPascal(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// AuthContext is the per-run template context for every auth template.
type AuthContext struct {
	Config     *config.Config
	Project    *modules.Project
	Auth       *modules.Authentication
	Middleware *modules.Middleware
	RBAC       *modules.RBAC
	Session    *modules.Session
	Email      *modules.Email
	Redis      *modules.Redis
	I18N       *modules.I18N
	Storage    *modules.Storage

	// shared resolved info (mirrors the SQL paths the other templates read)
	Paths      PathsInfo
	UserIDType UserIDTypeInfo

	// the user model + its resolved fields (so templates can scan types)
	UserModel  *modules.Model
	UserFields []*coercion.Field

	HasFileUploads     bool
	FileUploadFields   []AuthFileUploadField
	EnabledLoginMethod *modules.LoginMethod
	SocialIsPointer    map[string]bool // "google_id", "google_Picture", "facebook_id", ...
	UsesEmail          bool
	UsesUsername       bool
	UsesFCM            bool
	NameField          string
	RepoVar            string            // "authRepo"
	ProviderIDField    map[string]string // google→GoogleID, facebook→FacebookID

	// sqlc-backed create / lookup queries used by the auth handlers
	AuthCreate   AuthCreateSpec
	SocialCreate map[string]AuthCreateSpec   // provider → create-user query
	SocialLookup map[string]AuthSocialLookup // provider → find-by-provider-id query
}

// AuthFileUploadField is one register_field with file_upload=true.
type AuthFileUploadField struct {
	Field           string
	FormField       string
	ModelField      string
	DTOType         string
	Required        bool
	MaxSizeMB       int
	AllowedTypes    []string
	StoragePath     string
	FilenamePattern string
	IsPointer       bool
}

func (g *Generator) buildAuthContext() *AuthContext {
	cfg := g.Config
	if cfg.Authentication == nil || !cfg.Authentication.Enabled {
		return nil
	}

	// Default-nil-safe: templates access .Middleware.APIAuth, .RBAC.Enabled,
	// setdefault() behaviour and provide an empty struct so the templates
	// don't nil-deref.
	var mw *modules.Middleware
	if cfg.Middleware != nil {
		mw = cfg.Middleware
	} else {
		mw = &modules.Middleware{}
	}
	var rbac *modules.RBAC
	if cfg.RBAC != nil {
		rbac = cfg.RBAC
	} else {
		rbac = &modules.RBAC{}
	}
	var session *modules.Session
	if cfg.Session != nil {
		session = cfg.Session
	} else {
		session = &modules.Session{}
	}
	var email *modules.Email
	if cfg.Email != nil {
		email = cfg.Email
	} else {
		email = &modules.Email{}
	}
	var redis *modules.Redis
	if cfg.Redis != nil {
		redis = cfg.Redis
	} else {
		redis = &modules.Redis{}
	}
	var i18n *modules.I18N
	if cfg.I18N != nil {
		i18n = cfg.I18N
	} else {
		i18n = &modules.I18N{}
	}
	var storage *modules.Storage
	if cfg.Storage != nil {
		storage = cfg.Storage
	} else {
		storage = &modules.Storage{}
	}

	ctx := &AuthContext{
		Config:     cfg,
		Project:    &cfg.Project,
		Auth:       cfg.Authentication,
		Middleware: mw,
		RBAC:       rbac,
		Session:    session,
		Email:      email,
		Redis:      redis,
		I18N:       i18n,
		Storage:    storage,
		Paths:      g.resolvePaths(),
		UserIDType: g.resolveUserIDType(),
		RepoVar:    "authRepo",
		ProviderIDField: map[string]string{
			"google":   "GoogleID",
			"facebook": "FacebookID",
		},
		SocialIsPointer: map[string]bool{},
	}

	// resolve user model + fields
	ctx.UserModel = g.findModel(cfg.Project.UserModelName)
	if ctx.UserModel != nil {
		ctx.UserFields = ctx.UserModel.ResolvedFields
	}

	auth := cfg.Authentication
	ident := auth.Identifier
	registerFields := ident.RegisterFields
	loginMethods := ident.LoginMethods
	social := auth.SocialAuth

	// _has_file_uploads + _file_upload_fields
	ctx.HasFileUploads = anyRegisterFieldFileUpload(registerFields)
	rawFileUploads := filterFileUploadRegisterFields(registerFields)
	ctx.FileUploadFields = make([]AuthFileUploadField, 0, len(rawFileUploads))
	for _, f := range rawFileUploads {
		isPtr := false
		// Resolve is_pointer from the actual model field's type
		modelFieldName := f.ModelField
		if modelFieldName == "" {
			modelFieldName = f.Field
		}
		if mf := findUserField(ctx.UserFields, modelFieldName); mf != nil {
			isPtr = strings.HasPrefix(mf.YAMLType, "*")
		} else {
			// fallback: dto_type hint
			isPtr = strings.HasPrefix(f.DTOType, "*")
		}
		ctx.FileUploadFields = append(ctx.FileUploadFields, AuthFileUploadField{
			Field:           f.Field,
			FormField:       f.FormField,
			ModelField:      modelFieldName,
			DTOType:         f.DTOType,
			Required:        f.Required,
			MaxSizeMB:       f.MaxSizeMB,
			AllowedTypes:    f.AllowedTypes,
			StoragePath:     f.StoragePath,
			FilenamePattern: f.FilenamePattern,
			IsPointer:       isPtr,
		})
	}

	// _enabled_login_method
	for i := range loginMethods {
		if loginMethods[i].Enabled {
			ctx.EnabledLoginMethod = &loginMethods[i]
			break
		}
	}

	// _social_is_pointer
	for _, provider := range []string{"google", "facebook"} {
		pcfg, ok := social[provider]
		if !ok || !pcfg.Enabled {
			continue
		}
		for _, mapping := range pcfg.FieldMapping {
			if mapping.Source == "picture" {
				target := mapping.Target
				mf := findUserField(ctx.UserFields, target)
				ctx.SocialIsPointer[provider+"_"+target] = mf != nil && strings.HasPrefix(mf.YAMLType, "*")
			}
		}
		// provider ID field (GoogleID / FacebookID) — check the model field
		idField := ctx.ProviderIDField[provider]
		mf := findUserField(ctx.UserFields, idField)
		if mf != nil {
			ctx.SocialIsPointer[provider+"_id"] = strings.HasPrefix(mf.YAMLType, "*")
		} else {
			// model has no explicit provider ID field — default pointer (matches
			ctx.SocialIsPointer[provider+"_id"] = true
		}
	}

	// uses_email / uses_username (scan login methods + register fields + email_verification)
	for _, lm := range loginMethods {
		if !lm.Enabled {
			continue
		}
		switch lm.Field {
		case "email":
			ctx.UsesEmail = true
		case "username":
			ctx.UsesUsername = true
		case "email_or_username", "username_or_email":
			ctx.UsesEmail = true
			ctx.UsesUsername = true
		}
	}
	for _, rf := range registerFields {
		switch rf.Field {
		case "email":
			ctx.UsesEmail = true
		case "username":
			ctx.UsesUsername = true
		}
	}
	if auth.EmailVerification.Enabled {
		ctx.UsesEmail = true
	}

	// uses_fcm
	if cfg.FCM != nil && cfg.FCM.Enabled {
		ctx.UsesFCM = true
	}

	// _name_field — scan the identifier name_pool for any register field
	namePool := ident.NamePool
	if len(namePool) == 0 {
		namePool = []string{"fullname", "name", "display_name", "first_name"}
	}
	for _, pf := range namePool {
		for _, rf := range registerFields {
			if rf.Field == pf {
				ctx.NameField = pf
				break
			}
		}
		if ctx.NameField != "" {
			break
		}
	}

	g.buildAuthSQL(ctx)
	return ctx
}

// findUserField returns the resolved coercion.Field on the user model whose
// Go name matches (case-insensitive). Nil when not found.
func findUserField(fields []*coercion.Field, name string) *coercion.Field {
	if name == "" {
		return nil
	}
	for _, f := range fields {
		if strings.EqualFold(f.Name, name) {
			return f
		}
	}
	return nil
}

func anyRegisterFieldFileUpload(rs []modules.RegisterField) bool {
	for _, r := range rs {
		if r.FileUpload {
			return true
		}
	}
	return false
}

func filterFileUploadRegisterFields(rs []modules.RegisterField) []modules.RegisterField {
	out := make([]modules.RegisterField, 0, len(rs))
	for _, r := range rs {
		if r.FileUpload {
			out = append(out, r)
		}
	}
	return out
}

// ──────────────────────────────────────────────────────────────────────
// generation entrypoint
// ──────────────────────────────────────────────────────────────────────

// GenerateAuth emits the auth-related files. Called from GenerateAll() —
// no-op when authentication.enabled=false or no user model exists.
//
// HTML templates (signin.html, signup.html, ...) are intentionally NOT
// emitted — they live in /html/templates/auth/ as hand-maintained files.
// A README placeholder is written so the user knows where to put them.
func (g *Generator) GenerateAuth() error {
	ctx := g.buildAuthContext()
	if ctx == nil {
		return nil
	}
	if ctx.UserModel == nil {
		// nothing to do — auth enabled but no User model
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// auth_dto.go — always emitted when auth.enabled
	if err := g.RenderTo("shared/pkg/dto/auth_dto.go", g.resolvePaths().DTODir+"/auth_dto.go", ctx); err != nil {
		return err
	}

	// auth.sql — Auth* queries
	if err := g.RenderTo("shared/db/queries_auth.sql", g.resolvePaths().DBDir+"/queries/auth.sql", ctx); err != nil {
		return err
	}

	// pkg/auth/helpers.go — HashPassword, OTP, etc.
	if err := g.RenderTo("pkg/auth/helpers.go", prefix+"pkg/auth/helpers.go", ctx); err != nil {
		return err
	}

	// internal/api/handlers/auth.go — AuthController
	if err := g.RenderTo("internal/api/handlers/auth.go", prefix+"internal/api/handlers/auth.go", ctx); err != nil {
		return err
	}

	// social_auth.go — only when at least one provider is enabled
	if g.socialEnabled() {
		if err := g.RenderTo("internal/api/handlers/social_auth.go",
			prefix+"internal/api/handlers/social_auth.go", ctx); err != nil {
			return err
		}
	}

	// web_auth_handler.go — only when web_auth is enabled
	if ctx.Auth.WebAuth.Enabled {
		if err := g.RenderTo("internal/web/auth/web_auth_handler.go",
			prefix+"internal/web/auth/web_auth_handler.go", ctx); err != nil {
			return err
		}
	}

	// Email HTML templates — verify_email + reset_password.
	// Emitted as write-once files under html/templates/email/ so the
	// user can hand-edit them after first generation. Gated on the
	// same flags the auth controller uses to actually SEND the emails.
	if err := g.GenerateEmailTemplates(); err != nil {
		return err
	}

	return nil
}

// GenerateEmailTemplates emits the transactional email HTML templates
// (verify_email + reset_password) as write-once files under
// html/templates/email/. Called from GenerateAuth() — no-op when neither
// email_verification nor forgot_password is enabled.
//
// The templates use Go text/template syntax at runtime (the user's email
// sender executes them with a map[string]any context containing .trans.*
// i18n strings + .name + .code). At GENERATION time we just write the
// raw template text — we don't execute it — so the runtime sub-templates
// the templates reference (none here, but in case the user adds one)
// don't need to exist in the generator's own template tree.
func (g *Generator) GenerateEmailTemplates() error {
	if g.Config == nil || g.Config.Authentication == nil {
		return nil
	}
	auth := g.Config.Authentication

	// verify_email.html — emitted when email_verification.enabled.
	// (EmailVerification requires the root email module to be enabled
	// too, but config.Validate() already enforces that, so we just
	// trust auth.EmailVerification.Enabled here.)
	files := []struct{ tmpl, path string }{}
	if auth.EmailVerification.Enabled {
		files = append(files, struct{ tmpl, path string }{
			"html/email/verify_email.html",
			"html/templates/email/verify_email.html",
		})
	}
	// reset_password.html — emitted when forgot_password.enabled.
	if auth.EmailPassword.ForgotPassword.Enabled {
		files = append(files, struct{ tmpl, path string }{
			"html/email/reset_password.html",
			"html/templates/email/reset_password.html",
		})
	}
	if len(files) == 0 {
		return nil // neither flow enabled — nothing to emit
	}

	// Context is intentionally minimal — these are write-once files
	// whose runtime context (.trans, .name, .code) is supplied by the
	// email sender, NOT by the generator. We just need a non-nil ctx
	// so writeOnceTmpl's signature is satisfied.
	ctx := map[string]interface{}{
		"Config": g.Config,
	}
	for _, f := range files {
		relPath := f.path
		if err := g.writeOnceTmpl(f.tmpl, relPath, ctx); err != nil {
			return fmt.Errorf("emit email template %s: %w", f.path, err)
		}
	}
	return nil
}

// socialEnabled — at least one social provider (google / facebook) enabled.
func (g *Generator) socialEnabled() bool {
	if g.Config.Authentication == nil {
		return false
	}
	social := g.Config.Authentication.SocialAuth
	for _, p := range social {
		if p.Enabled {
			return true
		}
	}
	return false
}

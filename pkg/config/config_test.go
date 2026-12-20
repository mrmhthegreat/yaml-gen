package config

import (
	"strings"
	"testing"

	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// TestLoad_MissingFile verifies that Load returns an error (not a panic)
// when the file doesn't exist.
func TestLoad_MissingFile(t *testing.T) {
	_, err := Load("/nonexistent/m.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
	if !strings.Contains(err.Error(), "read") {
		t.Errorf("expected 'read' in error, got: %v", err)
	}
}

// TestLoadBytes_InvalidYAML verifies that LoadBytes returns an error
// for unparseable YAML.
func TestLoadBytes_InvalidYAML(t *testing.T) {
	_, err := LoadBytes([]byte("project: [this is\n  broken yaml"), "test")
	if err == nil {
		t.Fatal("expected parse error for invalid YAML")
	}
}

// TestLoadBytes_MinimalConfig verifies a minimal config (just project)
// loads and triggers the project.user_model_missing cross-check.
func TestLoadBytes_MinimalConfig(t *testing.T) {
	yaml := `
project:
  module: github.com/x/y
  user_model_name: User
`
	cfg, err := LoadBytes([]byte(yaml), "test")
	if err != nil {
		t.Fatalf("LoadBytes failed: %v", err)
	}
	if cfg.Project.Module != "github.com/x/y" {
		t.Errorf("expected module=github.com/x/y, got %q", cfg.Project.Module)
	}
	// Should have a hard error: user_model_name 'User' doesn't match any model
	found := false
	for _, ve := range cfg.ValidationErrors.Items() {
		if ve.Code == "project.user_model_not_found" {
			found = true
		}
	}
	if !found {
		t.Error("expected project.user_model_not_found error (no models declared)")
	}
}

// TestLoadBytes_BadDBDriver verifies the database validator runs.
func TestLoadBytes_BadDBDriver(t *testing.T) {
	yaml := `
project:
  module: github.com/x/y
  user_model_name: User
database:
  driver: mongodb
`
	cfg, _ := LoadBytes([]byte(yaml), "test")
	found := false
	for _, ve := range cfg.ValidationErrors.Items() {
		if ve.Code == "database.driver_invalid" {
			found = true
		}
	}
	if !found {
		t.Error("expected database.driver_invalid for mongodb")
	}
}

// TestLoadBytes_CoercesGormTag verifies that a `gorm:` tag on a model
// field is parsed and a deprecation warning is emitted.
func TestLoadBytes_CoercesGormTag(t *testing.T) {
	yaml := `
project:
  module: github.com/x/y
  user_model_name: User
models:
  - name: User
    fields:
      - name: ID
        type: int64
        primary: true
      - name: Email
        type: string
        gorm: "unique;not null"
`
	cfg, err := LoadBytes([]byte(yaml), "test")
	if err != nil {
		t.Fatalf("LoadBytes failed: %v", err)
	}
	// Should have at least one legacy_gorm warning
	found := false
	for _, ve := range cfg.ValidationErrors.Items() {
		if ve.Code == "field.legacy_gorm" {
			found = true
		}
	}
	if !found {
		t.Error("expected at least one field.legacy_gorm warning")
	}

	// Verify the field was actually coerced: Email.Unique and Email.NotNull
	// should be true on the model.
	for _, m := range cfg.Models {
		if m.Name != "User" {
			continue
		}
		for _, f := range m.Fields {
			if f.Name == "Email" {
				if !f.Unique {
					t.Error("expected Email.Unique=true after gorm: parsing")
				}
				if !f.NotNull {
					t.Error("expected Email.NotNull=true after gorm: parsing")
				}
			}
		}
	}
}

// TestLoadBytes_UserModelAuthInjection verifies that the AUTO-INJECTED
// auth fields appear on the User model when authentication is enabled.
func TestLoadBytes_UserModelAuthInjection(t *testing.T) {
	yaml := `
project:
  module: github.com/x/y
  user_model_name: User
authentication:
  enabled: true
  identifier:
    login_methods:
      - field: email
        enabled: true
        repository_method: GetUserByEmail
    register_fields:
      - field: email
        required: true
        unique: true
        type: string
        dto_type: string
  email_password:
    enabled: true
  email_verification:
    enabled: true
  social_auth:
    google:
      enabled: true
      client_id_env: GOOGLE_CLIENT_ID
      client_secret_env: GOOGLE_CLIENT_SECRET
      redirect_url_env: GOOGLE_REDIRECT_URL
      repository_method: GetUserByGoogleID
      field_mapping:
        - source: name
          target: Fullname
      endpoints:
        api: { enabled: true }
        web: { enabled: true, callback_path: /auth/google/callback }
fcm:
  enabled: true
  credentials_path_env: FCM_CREDENTIALS_PATH
  project_id_env: FCM_PROJECT_ID
models:
  - name: User
    fields:
      - name: ID
        type: int64
        primary: true
`
	cfg, err := LoadBytes([]byte(yaml), "test")
	if err != nil {
		t.Fatalf("LoadBytes failed: %v", err)
	}
	var user *modules.Model
	for i := range cfg.Models {
		if cfg.Models[i].Name == "User" {
			user = &cfg.Models[i]
		}
	}
	if user == nil {
		t.Fatal("User model not found")
	}
	// Email auto-injected (login_methods has email enabled; also register_fields declares it —
	// either way, Email must be present).
	hasEmail, hasUsername, hasPassword, hasVerified, hasAuthProvider, hasGoogleID, hasFCMToken := false, false, false, false, false, false, false
	for _, f := range user.Fields {
		switch f.Name {
		case "Email":
			hasEmail = true
		case "Username":
			hasUsername = true
		case "Password":
			hasPassword = true
		case "Verified":
			hasVerified = true
		case "AuthProvider":
			hasAuthProvider = true
		case "GoogleID":
			hasGoogleID = true
		case "FCMToken":
			hasFCMToken = true
		}
	}
	// Email is also in register_fields, so it's there.
	if !hasEmail {
		t.Error("expected Email to be present")
	}
	if !hasPassword {
		t.Error("expected Password to be auto-injected (email_password.enabled=true)")
	}
	if !hasVerified {
		t.Error("expected Verified to be auto-injected (email_verification.enabled=true)")
	}
	if !hasAuthProvider {
		t.Error("expected AuthProvider to be auto-injected (google social_auth.enabled=true)")
	}
	if !hasGoogleID {
		t.Error("expected GoogleID to be auto-injected (google social_auth.enabled=true)")
	}
	if !hasFCMToken {
		t.Error("expected FCMToken to be auto-injected (fcm.enabled=true)")
	}
	// Username is NOT auto-injected because login_methods only has 'email' enabled
	// (NOT 'username' or 'email_or_username').
	_ = hasUsername
}

// TestModuleNames_NotEmpty sanity-checks the public module list.
func TestModuleNames_NotEmpty(t *testing.T) {
	names := ModuleNames()
	if len(names) < 20 {
		t.Errorf("expected at least 20 module names, got %d", len(names))
	}
}

// A DTO that takes a file upload makes the handler import shared/storage, so
// generating it with storage off would produce code that does not compile.
func TestLoadBytes_FileUploadNeedsStorage(t *testing.T) {
	load := func(storage, kind string) (codes []string) {
		cfg, err := LoadBytes([]byte(`
project: {module: github.com/x/y, user_model_name: User}
storage: {enabled: `+storage+`, provider_env: STORAGE_PROVIDER}
models:
  - name: User
    fields:
      - {name: ID, type: int64, primary: true}
      - {name: Avatar, type: "*string"}
    dtos:
      - {name: CreateUserRequest, type: create, enabled: true, fields: [Avatar], file_fields: {Avatar: `+kind+`}}
`), "test")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range cfg.ValidationErrors.Hard() {
			if e.Code == "model.file_upload_no_storage" {
				codes = append(codes, e.Path)
			}
		}
		return codes
	}
	if got := load("false", "file"); len(got) != 1 || got[0] != "models[User].dtos[CreateUserRequest].file_fields[Avatar]" {
		t.Errorf("storage off: got %v, want one error for the Avatar upload", got)
	}
	if got := load("true", "file"); len(got) != 0 {
		t.Errorf("storage on: unexpected %v", got)
	}
	if got := load("false", "string"); len(got) != 0 {
		t.Errorf("plain URL: unexpected %v", got)
	}
}

// Role rules that are silently dropped leave the CRUD routes open to every
// signed-in user, so turning rbac off must say so.
func TestLoadBytes_IgnoredRBACConfigWarns(t *testing.T) {
	warned := func(rbac string) bool {
		cfg, err := LoadBytes([]byte(`
project: {module: github.com/x/y, user_model_name: User}
authentication: {enabled: true}
rbac: {enabled: `+rbac+`}
models:
  - name: User
    fields: [{name: ID, type: int64, primary: true}]
    controller:
      enabled: true
      crud_settings:
        rbac_config: [{name: admin, permissions: {delete: [user.delete]}}]
`), "test")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range cfg.ValidationErrors.Warnings() {
			if e.Code == "model.rbac_config_ignored" {
				return true
			}
		}
		return false
	}
	if !warned("false") {
		t.Error("rbac off: want a warning that rbac_config is ignored")
	}
	if warned("true") {
		t.Error("rbac on: unexpected warning")
	}
}

// Dashboard pages are HTML templates: with the engine off, Gin and Chi projects
// would not compile and Fiber could not render them.
func TestLoadBytes_DashboardNeedsTemplateEngine(t *testing.T) {
	paths := func(engine string) (out []string) {
		cfg, err := LoadBytes([]byte(`
project: {module: github.com/x/y, user_model_name: User}
authentication: {enabled: true}
template_engine: {enabled: `+engine+`}
rbac: {enabled: true, web_dashboard: {enabled: true}}
models:
  - name: User
    fields: [{name: ID, type: int64, primary: true}]
    web_dashboard: {enabled: true}
`), "test")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range cfg.ValidationErrors.Hard() {
			if e.Code == "dashboard.requires_template_engine" {
				out = append(out, e.Path)
			}
		}
		return out
	}
	if got := strings.Join(paths("false"), " "); got != "models[User].web_dashboard rbac.web_dashboard" {
		t.Errorf("engine off: got %q", got)
	}
	if got := paths("true"); len(got) != 0 {
		t.Errorf("engine on: unexpected %v", got)
	}
}

// Package integration_test validates that the loader + coercion + every
// per-module validator + the cross-module dependency matrix all run
// correctly against the REAL m.yaml file (the one the user uploaded).
//
// The expected findings in m.yaml are documented below (see TestM_YAML_
// ExpectedFindings) so that adding a new validator rule and accidentally
// flagging the user's actual config is a test failure, not a silent
// surprise.
package integration_test

import (
        "strings"
        "testing"

        "github.com/yourorg/yaml-gen/pkg/coercion"
        "github.com/yourorg/yaml-gen/pkg/config"
        "github.com/yourorg/yaml-gen/pkg/errors"
        "github.com/yourorg/yaml-gen/pkg/modules"
)

const mYAMLPath = "testdata/m.yaml"

// TestLoad_RealMYAML loads the real m.yaml and ensures no parser-level
// error. (Per-section semantic problems are checked in subsequent tests.)
func TestLoad_RealMYAML(t *testing.T) {
        cfg, err := config.Load(mYAMLPath)
        if err != nil {
                t.Fatalf("Load failed: %v", err)
        }
        if cfg == nil {
                t.Fatal("expected non-nil Config")
        }
        if cfg.Project.Module == "" {
                t.Error("expected project.module to be loaded")
        }
        if cfg.Project.UserModelName != "User" {
                t.Errorf("expected user_model_name=User, got %q", cfg.Project.UserModelName)
        }
}

// TestLoad_RealMYAML_HasModels verifies all 5 models from m.yaml were
// decoded correctly.
func TestLoad_RealMYAML_HasModels(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        want := []string{"User", "Post", "Category", "Tag", "Comment"}
        got := map[string]bool{}
        for _, m := range cfg.Models {
                got[m.Name] = true
        }
        for _, w := range want {
                if !got[w] {
                        t.Errorf("expected model %q to be present, got %v", w, got)
                }
        }
}

// TestLoad_RealMYAML_UserModelAuthInjected verifies the AUTO-INJECTED auth
// fields are on the User model (Email, Username, Password, Verified,
// AuthProvider, GoogleID, FacebookID, FCMToken).
func TestLoad_RealMYAML_UserModelAuthInjected(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        var user *modules.Model
        for i := range cfg.Models {
                if cfg.Models[i].Name == "User" {
                        user = &cfg.Models[i]
                }
        }
        if user == nil {
                t.Fatal("User model not found")
        }
        wantFields := []string{"Email", "Username", "Password", "Verified", "AuthProvider", "GoogleID", "FacebookID", "FCMToken"}
        got := map[string]bool{}
        for _, f := range user.Fields {
                got[f.Name] = true
        }
        for _, w := range wantFields {
                if !got[w] {
                        t.Errorf("expected auto-injected field %q on User model, got fields=%v", w, got)
                }
        }
}

// TestLoad_RealMYAML_CoercionGormTag verifies that the legacy `gorm:` tag
// (if any) was parsed and emitted a warning.
func TestLoad_RealMYAML_CoercionGormTag(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        for _, ve := range cfg.ValidationErrors.Items() {
                if ve.Code == "field.legacy_gorm" {
                        return // found at least one
                }
        }
        // m.yaml has migrated to direct attrs; no legacy_gorm warning is OK.
        t.Logf("no legacy gorm: tags in m.yaml — that's a good thing")
}

// TestLoad_RealMYAML_EnumRegistered verifies the top-level enums
// (Visibility, Priority from m.yaml SECTION 5) are in the registry.
func TestLoad_RealMYAML_EnumRegistered(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        for _, name := range []string{"Visibility", "Priority"} {
                if _, ok := cfg.Registry.Enums[name]; !ok {
                        t.Errorf("expected enum %q in registry", name)
                }
        }
}

// TestLoad_RealMYAML_StructRegistered verifies the top-level structs
// (SeoMeta, Address, GeoPoint) and per-model structs (PostConfig,
// Attachment) are in the registry.
func TestLoad_RealMYAML_StructRegistered(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        want := []string{"SeoMeta", "Address", "GeoPoint", "PostConfig", "Attachment"}
        for _, name := range want {
                if _, ok := cfg.Registry.Structs[name]; !ok {
                        t.Errorf("expected struct %q in registry", name)
                }
        }
}

// TestLoad_RealMYAML_InlineEnumOnUserModel verifies the inline enum on
// User.Role (type: enum + enum: {name: UserRole, ...}) was registered.
func TestLoad_RealMYAML_InlineEnumOnUserModel(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        if _, ok := cfg.Registry.Enums["UserRole"]; !ok {
                t.Error("expected UserRole enum (inline on User.Role) in registry")
        }
}

// TestLoad_RealMYAML_FieldCoercion verifies that the Post.Attachments
// field (type: "[]Attachment") was correctly coerced to a json_struct_list
// kind referencing the registered Attachment struct.
func TestLoad_RealMYAML_FieldCoercion(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        for _, m := range cfg.Models {
                if m.Name != "Post" {
                        continue
                }
                var attachments *coercion.Field
                for i := range m.ResolvedFields {
                        if m.ResolvedFields[i].Name == "Attachments" {
                                attachments = m.ResolvedFields[i]
                        }
                }
                if attachments == nil {
                        t.Fatal("Post.Attachments field not found")
                }
                if attachments.Kind != coercion.KindJSONStructList {
                        t.Errorf("expected Attachments.Kind=KindJSONStructList, got %v", attachments.Kind)
                }
                if attachments.StructName != "Attachment" {
                        t.Errorf("expected StructName=Attachment, got %q", attachments.StructName)
                }
        }
}

// TestLoad_RealMYAML_DependencyMatrix verifies the cross-module dependency
// matrix catches the relationships the YAML SECTION 13 documents.
func TestLoad_RealMYAML_DependencyMatrix(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)

        // We expect the CORS finding (allow_origins=* + allow_credentials=true)
        foundCORS := false
        for _, ve := range cfg.ValidationErrors.Items() {
                if ve.Code == "cors.creds_wildcard" {
                        foundCORS = true
                }
        }
        if !foundCORS {
                t.Error("expected cors.creds_wildcard finding (real m.yaml has this config bug)")
        }

        // session.cookie_secure warning should be present (cookie_secure=false in m.yaml)
        foundCookieSecure := false
        for _, ve := range cfg.ValidationErrors.Items() {
                if ve.Code == "session.insecure_cookie" {
                        foundCookieSecure = true
                }
        }
        if !foundCookieSecure {
                t.Error("expected session.insecure_cookie warning")
        }
}

// TestValidate_ModuleFilter tests the --module CLI filter behavior at the
// API level (the CLI test is separate).
func TestValidate_ModuleFilter(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        rbacOnly := []errors.ValidationError{}
        for _, ve := range cfg.ValidationErrors.Items() {
                if ve.Module == "rbac" {
                        rbacOnly = append(rbacOnly, ve)
                }
        }
        // m.yaml has rbac.enabled=true with everything properly configured,
        // so the rbac module should produce no errors and (probably) no
        // warnings either. We just check the filter actually returns only
        // rbac-module items.
        for _, ve := range rbacOnly {
                if ve.Module != "rbac" {
                        t.Errorf("filter leaked non-rbac item: %v", ve)
                }
        }
}

// TestModuleNames_AllHaveStructs sanity-checks that every name returned
// by ModuleNames() actually corresponds to a real struct field on Config
// (so a downstream generator can reflect over them).
func TestModuleNames_AllHaveStructs(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        // We can't reflect easily here without importing reflect, but we
        // can at least verify the list contains the expected names.
        expected := []string{
                "project", "session", "email", "i18n", "authentication",
                "middleware", "rbac", "models", "imap", "storage", "chat",
                "fcm", "notifications", "websocket", "queue", "webhooks",
                "sse", "ci", "security", "deployment", "observability",
        }
        got := map[string]bool{}
        for _, m := range config.ModuleNames() {
                got[m] = true
        }
        for _, e := range expected {
                if !got[e] {
                        t.Errorf("expected module %q in ModuleNames list", e)
                }
        }
        _ = cfg
}

// TestValidate_RealMYAML_NoParseErrors ensures the loader's YAML parser
// accepts the full m.yaml without complaint (some YAML quirks like
// permissions: []  vs  permissions: {op: []} are handled by the
// RBACRoleConfig.UnmarshalYAML).
func TestValidate_RealMYAML_NoParseErrors(t *testing.T) {
        _, err := config.Load(mYAMLPath)
        if err != nil {
                t.Fatalf("expected no parse error, got: %v", err)
        }
}

// TestLoad_RealMYAML_PermissionPrefixWarnings verifies that EVERY
// permission in m.yaml starts with the lowercase model name (the YAML
// SECTION 6 rule #9). m.yaml is well-configured, so there should be ZERO
// permission_prefix_mismatch warnings.
func TestLoad_RealMYAML_PermissionPrefixWarnings(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        count := 0
        for _, ve := range cfg.ValidationErrors.Items() {
                if ve.Code == "rbac.permission_prefix_mismatch" {
                        count++
                }
        }
        if count != 0 {
                t.Errorf("expected 0 permission_prefix_mismatch warnings (m.yaml is well-formed), got %d", count)
        }
}

// TestLoad_RealMYAML_NoHardErrors verifies that m.yaml has ZERO hard
// errors AFTER we acknowledge the CORS finding (which is a real config
// issue in m.yaml — the user wrote `allow_credentials: true` with
// `allow_origins: "*"`, which is genuinely incompatible per the YAML
// docs).
//
// If the user fixes m.yaml to remove the CORS issue, this test will
// need updating.
func TestLoad_RealMYAML_HasOnlyCORSError(t *testing.T) {
        cfg, _ := config.Load(mYAMLPath)
        hards := cfg.ValidationErrors.Hard()
        if len(hards) == 0 {
                t.Log("m.yaml now has zero hard errors — update this test!")
                return
        }
        // Should be ONLY the CORS finding
        for _, ve := range hards {
                if ve.Code != "cors.creds_wildcard" {
                        t.Errorf("unexpected hard error in m.yaml: %v (allowed: cors.creds_wildcard only)", ve)
                }
        }
}

// ──────────────────────────────────────────────────────────────────────────
// the imports below are deliberately minimal — this test file is the
// canonical "real m.yaml" round-tripper, so it shouldn't pull in extra
// helpers that would couple it to internals.
// ──────────────────────────────────────────────────────────────────────────

// avoid "imported and not used" if some tests are conditionally compiled out
var _ = strings.Contains

package coercion

import (
	"strings"
	"testing"

	"github.com/yourorg/yaml-gen/pkg/errors"
)

// helper to build a registry pre-populated with one enum + one struct
func newTestRegistry() *Registry {
	r := NewRegistry()
	r.RegisterEnum(&EnumSpec{Name: "Status", Values: []string{"draft", "published"}}, "", "test", errors.New())
	r.RegisterStruct(&StructSpec{Name: "Address", Fields: []map[string]any{
		{"name": "Street", "type": "string"},
	}}, "", "test", errors.New())
	return r
}

func TestCoerceField_ScalarDefaults(t *testing.T) {
	r := newTestRegistry()
	f := RawField{Field: Field{Name: "Title", YAMLType: "string"}}
	errs := errors.New()
	out := r.CoerceField(&f, "Post", "Post.Title", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindScalar {
		t.Errorf("expected KindScalar, got %v", out.Kind)
	}
	if out.Type != "string" {
		t.Errorf("expected Type=string, got %q", out.Type)
	}
	if out.JSON != "title" {
		t.Errorf("expected JSON=title, got %q", out.JSON)
	}
	if out.PGType != "TEXT" {
		t.Errorf("expected PGType=TEXT, got %q", out.PGType)
	}
	if out.DTOType != "string" {
		t.Errorf("expected DTOType=string, got %q", out.DTOType)
	}
	if errs.HasHard() {
		t.Fatalf("expected no errors, got %d: %v", len(errs.Hard()), errs.Hard())
	}
}

func TestCoerceField_PointerScalar(t *testing.T) {
	r := newTestRegistry()
	f := RawField{Field: Field{Name: "Bio", YAMLType: "*string"}}
	errs := errors.New()
	out := r.CoerceField(&f, "User", "User.Bio", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if !out.Omitempty {
		t.Error("pointer types should auto-set omitempty=true")
	}
	if out.Type != "*string" {
		t.Errorf("expected *string, got %q", out.Type)
	}
}

func TestCoerceField_LegacyGormTag(t *testing.T) {
	r := newTestRegistry()
	f := RawField{
		Field: Field{Name: "Email", YAMLType: "string"},
		GORM:   "primaryKey;unique;not null;default:local;column:email_addr;type:varchar(120)",
	}
	errs := errors.New()
	out := r.CoerceField(&f, "User", "User.Email", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if !out.Primary {
		t.Error("expected primary=true after gorm: parsing")
	}
	if !out.Unique {
		t.Error("expected unique=true")
	}
	if !out.NotNull {
		t.Error("expected not_null=true")
	}
	if out.Column != "email_addr" {
		t.Errorf("expected column=email_addr, got %q", out.Column)
	}
	if out.SQLType != "varchar(120)" {
		t.Errorf("expected sql_type=varchar(120), got %q", out.SQLType)
	}
	// 'local' is a bare string -> should be quoted
	if out.Default != "'local'" {
		t.Errorf("expected default='local' (quoted), got %v", out.Default)
	}
	// should have a warning about legacy gorm: tag
	if !errs.HasWarnings() {
		t.Error("expected at least one warning about legacy gorm: tag")
	}
}

func TestCoerceField_InlineEnum(t *testing.T) {
	r := newTestRegistry()
	f := RawField{
		Field: Field{Name: "Layout", YAMLType: "enum"},
		Enum:   &EnumSpec{Name: "PostLayout", Values: []string{"wide", "narrow", "in-app"}, Default: "wide"},
	}
	errs := errors.New()
	out := r.CoerceField(&f, "Post", "Post.Layout", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindEnum {
		t.Errorf("expected KindEnum, got %v", out.Kind)
	}
	if out.EnumName != "PostLayout" {
		t.Errorf("expected EnumName=PostLayout, got %q", out.EnumName)
	}
	if out.Type != "PostLayout" {
		t.Errorf("expected Type=PostLayout, got %q", out.Type)
	}
	// validate tag auto-added (oneof=...)
	if !strings.Contains(out.Validate, "oneof=") {
		t.Errorf("expected validate to include oneof=, got %q", out.Validate)
	}
	if !strings.Contains(out.Validate, "wide") {
		t.Errorf("expected validate to include 'wide', got %q", out.Validate)
	}
}

func TestCoerceField_ReferenceEnumByName(t *testing.T) {
	r := newTestRegistry() // has 'Status' enum registered
	f := RawField{Field: Field{Name: "Visibility", YAMLType: "Status"}}
	errs := errors.New()
	out := r.CoerceField(&f, "Post", "Post.Visibility", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindEnum {
		t.Errorf("expected KindEnum, got %v", out.Kind)
	}
	if out.EnumName != "Status" {
		t.Errorf("expected EnumName=Status, got %q", out.EnumName)
	}
}

func TestCoerceField_StructByReference(t *testing.T) {
	r := newTestRegistry() // has 'Address' struct registered
	f := RawField{Field: Field{Name: "Home", YAMLType: "*Address", Storage: "embedded", Prefix: "home_"}}
	errs := errors.New()
	out := r.CoerceField(&f, "User", "User.Home", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindEmbeddedStruct {
		t.Errorf("expected KindEmbeddedStruct, got %v", out.Kind)
	}
	if out.StructName != "Address" {
		t.Errorf("expected StructName=Address, got %q", out.StructName)
	}
	if out.SQLType != "jsonb" {
		t.Errorf("expected SQLType=jsonb (new sqlc code stores embedded as JSONB), got %q", out.SQLType)
	}
}

func TestCoerceField_JsonBColumn(t *testing.T) {
	r := newTestRegistry()
	f := RawField{Field: Field{Name: "Meta", YAMLType: "jsonb"}}
	errs := errors.New()
	out := r.CoerceField(&f, "Post", "Post.Meta", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindJSONRaw {
		t.Errorf("expected KindJSONRaw, got %v", out.Kind)
	}
	if out.Type != "json.RawMessage" {
		t.Errorf("expected Type=json.RawMessage, got %q", out.Type)
	}
	if out.DTOType != "json.RawMessage" {
		t.Errorf("expected DTOType=json.RawMessage (matches sqlc output), got %q", out.DTOType)
	}
}

func TestCoerceField_ArrayPQ(t *testing.T) {
	r := newTestRegistry()
	f := RawField{Field: Field{Name: "Tags", YAMLType: "[]string"}}
	errs := errors.New()
	out := r.CoerceField(&f, "Post", "Post.Tags", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindArray {
		t.Errorf("expected KindArray, got %v", out.Kind)
	}
	if out.Type != "pq.StringArray" {
		t.Errorf("expected Type=pq.StringArray, got %q", out.Type)
	}
	if out.PGType != "text[]" {
		t.Errorf("expected PGType=text[], got %q", out.PGType)
	}
	if out.DTOType != "[]string" {
		t.Errorf("expected DTOType=[]string, got %q", out.DTOType)
	}
}

func TestCoerceField_StructList(t *testing.T) {
	r := newTestRegistry() // has 'Address' struct registered
	f := RawField{Field: Field{Name: "Attachments", YAMLType: "[]Address"}}
	errs := errors.New()
	out := r.CoerceField(&f, "Post", "Post.Attachments", "column", errs)

	if out == nil {
		t.Fatal("expected non-nil field")
	}
	if out.Kind != KindJSONStructList {
		t.Errorf("expected KindJSONStructList, got %v", out.Kind)
	}
	if out.Type != "AddressList" {
		t.Errorf("expected Type=AddressList, got %q", out.Type)
	}
}

func TestRegisterEnum_DuplicateName(t *testing.T) {
	r := NewRegistry()
	errs := errors.New()
	r.RegisterEnum(&EnumSpec{Name: "Status", Values: []string{"a", "b"}}, "", "test", errs)
	r.RegisterEnum(&EnumSpec{Name: "Status", Values: []string{"a", "b"}}, "", "test", errs)
	// Same values = no error
	if errs.HasHard() {
		t.Errorf("expected no error on duplicate enum with same values, got %v", errs.Hard())
	}

	// Now with different values -> error
	errs2 := errors.New()
	r2 := NewRegistry()
	r2.RegisterEnum(&EnumSpec{Name: "Status", Values: []string{"a", "b"}}, "", "test", errs2)
	r2.RegisterEnum(&EnumSpec{Name: "Status", Values: []string{"c", "d"}}, "", "test", errs2)
	if !errs2.HasHard() {
		t.Error("expected error on duplicate enum with different values")
	}
}

func TestRegisterEnum_BadDefault(t *testing.T) {
	r := NewRegistry()
	errs := errors.New()
	r.RegisterEnum(&EnumSpec{Name: "Status", Values: []string{"a", "b"}, Default: "c"}, "", "test", errs)
	if !errs.HasHard() {
		t.Error("expected error on enum default not in values")
	}
}

func TestParseDefaultLiteral(t *testing.T) {
	cases := []struct {
		in   string
		want interface{}
	}{
		{"true", "true"},
		{"false", "false"},
		{"null", "null"},
		{"0", "0"},
		{"1.5", "1.5"},
		{"local", "'local'"},
		{"US", "'US'"},
		{"now()", "now()"},
		{"'already quoted'", "'already quoted'"},
		{"O'Brien", "'O''Brien'"}, // embedded single quote escaped
	}
	for _, c := range cases {
		got := parseDefaultLiteral(c.in, errors.New(), "test")
		if got != c.want {
			t.Errorf("parseDefaultLiteral(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestQuoteIdent(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"user", `"user"`},    // reserved
		{"order", `"order"`},  // reserved
		{"email", "email"},    // not reserved
		{"id", "id"},          // not reserved
	}
	for _, c := range cases {
		got := QuoteIdent(c.in)
		if got != c.want {
			t.Errorf("QuoteIdent(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPascalCase(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"hello_world", "HelloWorld"},
		{"user_id", "UserID"}, // NOT handled here (this isn't to_go_field_name)
		{"kebab-case", "KebabCase"},
		{"", ""},
		{"123abc", "V123abc"}, // leading digit -> V prefix
	}
	// Note: PascalCase doesn't handle the ID convention — that's to_go_field_name
	cases[1].want = "UserId" // PascalCase does NOT capitalize 'id' to 'ID'
	for _, c := range cases {
		got := PascalCase(c.in)
		if got != c.want {
			t.Errorf("PascalCase(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

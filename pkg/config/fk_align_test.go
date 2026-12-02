package config

import (
	"testing"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

func rawField(name, typ, sqlType string, primary bool) coercion.RawField {
	return coercion.RawField{Field: coercion.Field{
		Name: name, YAMLType: typ, Type: typ, SQLType: sqlType, Primary: primary,
	}}
}

func fieldByName(m *modules.Model, name string) coercion.RawField {
	for _, f := range m.Fields {
		if f.Name == name {
			return f
		}
	}
	return coercion.RawField{}
}

// A foreign key takes the type of the PK it references, whatever it is named.
func TestAlignForeignKeyTypes(t *testing.T) {
	cfg := &Config{}
	cfg.Models = []modules.Model{
		{ // PK is a uuid string
			Name:   "User",
			Fields: []coercion.RawField{rawField("ID", "string", "uuid", true)},
			Relations: []modules.Relation{
				// FK lives on Post (target); pointer → nullable, must stay a pointer
				{Name: "Posts", Type: "has_many", Model: "Post", ForeignKey: "WrittenBy"},
			},
		},
		{ // PK int64
			Name: "Post",
			Fields: []coercion.RawField{
				rawField("ID", "int64", "", true),
				rawField("WrittenBy", "*int64", "bigint", false),
				rawField("OwnerRef", "int64", "", false), // custom name, belongs_to User
				rawField("CategoryID", "int64", "", false),
			},
			Relations: []modules.Relation{
				{Name: "Owner", Type: "belongs_to", Model: "User", ForeignKey: "OwnerRef"},
				{Name: "Category", Type: "belongs_to", Model: "Category", ForeignKey: "CategoryID"},
			},
		},
		{Name: "Category", Fields: []coercion.RawField{rawField("ID", "int64", "", true)}},
	}
	errs := errors.New()
	alignForeignKeyTypes(cfg, errs)

	post := &cfg.Models[1]
	if f := fieldByName(post, "WrittenBy"); f.YAMLType != "*string" || f.SQLType != "uuid" {
		t.Errorf("has_many FK: got %q / %q, want *string / uuid", f.YAMLType, f.SQLType)
	}
	if f := fieldByName(post, "OwnerRef"); f.YAMLType != "string" || f.SQLType != "uuid" {
		t.Errorf("belongs_to FK with custom name: got %q / %q, want string / uuid", f.YAMLType, f.SQLType)
	}
	if f := fieldByName(post, "CategoryID"); f.YAMLType != "int64" {
		t.Errorf("already-correct FK must not change, got %q", f.YAMLType)
	}
	if n := len(errs.Warnings()); n != 2 {
		t.Errorf("want 2 warnings (one per corrected FK), got %d", n)
	}
}

package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
)

// AuthColumn is one INSERT column + its SQL value expression.
type AuthColumn struct {
	Column string
	Expr   string
}

// AuthAssign is one field of the sqlc params struct + the Go expression the
// handler fills it with.
type AuthAssign struct {
	Param string
	Expr  string
}

// AuthCreateSpec describes one generated INSERT used by the auth handlers
// (local register, or social first login). The SQL columns and the Go
// assignments are derived together so they can never drift apart.
type AuthCreateSpec struct {
	Query   string // sqlc query name
	Cols    []AuthColumn
	Assigns []AuthAssign
}

// AuthSocialLookup is the "find user by provider id" query of one provider.
type AuthSocialLookup struct {
	Query  string // AuthGetUserByGoogleID
	Column string // google_id
}

func normFieldName(s string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(s))
}

// buildAuthSQL fills ctx.AuthCreate / SocialCreate / SocialLookup. It needs
// the user model's SQL columns (to know the sqlc param names and which
// columns exist), so it uses the same builder the model layer uses.
func (g *Generator) buildAuthSQL(ctx *AuthContext) {
	ctx.SocialCreate = map[string]AuthCreateSpec{}
	ctx.SocialLookup = map[string]AuthSocialLookup{}
	um := ctx.UserModel
	if um == nil {
		return
	}
	mc := buildModelContext(g.Config, um)
	sctx := g.buildSQL(&mc)

	colByNorm := map[string]*SQLColumn{}
	for i := range sctx.SQLColumns {
		c := &sctx.SQLColumns[i]
		colByNorm[normFieldName(c.GoName)] = c
		colByNorm[normFieldName(c.Column)] = c
	}
	fieldByNorm := func(n string) *coercion.Field {
		want := normFieldName(n)
		for _, f := range ctx.UserFields {
			if normFieldName(f.Name) == want {
				return f
			}
		}
		return nil
	}

	auth := g.Config.Authentication
	rbacDefault := ""
	if g.Config.RBAC != nil && g.Config.RBAC.Enabled {
		rbacDefault = g.Config.RBAC.DefaultRole
		if rbacDefault == "" {
			rbacDefault = "user"
		}
	}

	// literal columns shared by every create
	addLiteral := func(spec *AuthCreateSpec, seen map[string]bool, col, expr string) {
		if c := colByNorm[normFieldName(col)]; c != nil && !seen[c.Column] {
			seen[c.Column] = true
			spec.Cols = append(spec.Cols, AuthColumn{Column: c.ColumnQ, Expr: expr})
		}
	}

	// ── local register ──────────────────────────────────────────────
	local := AuthCreateSpec{Query: "AuthCreateUser"}
	seen := map[string]bool{}
	for _, rf := range auth.Identifier.RegisterFields {
		if rf.Sensitive {
			continue // password handled below
		}
		fname := rf.Field
		if rf.FileUpload && rf.ModelField != "" {
			fname = rf.ModelField
		}
		c := colByNorm[normFieldName(fname)]
		fc := fieldByNorm(fname)
		if c == nil || fc == nil || c.AutoInc || seen[c.Column] {
			continue
		}
		seen[c.Column] = true
		if rf.FileUpload {
			def := c.Default
			if def == "" {
				def = "''"
			}
			local.Cols = append(local.Cols, AuthColumn{c.ColumnQ, fmt.Sprintf("COALESCE(sqlc.narg('%s')::%s, %s)", c.Column, castType(c), def)})
			local.Assigns = append(local.Assigns, AuthAssign{c.Param, "authOptString(" + rf.Field + "Path)"})
			continue
		}
		local.Cols = append(local.Cols, AuthColumn{c.ColumnQ, fmt.Sprintf("sqlc.arg('%s')", c.Column)})
		local.Assigns = append(local.Assigns, AuthAssign{c.Param, authGoExpr("input."+goFieldName(rf.Field), rf.DTOType, fc.Type)})
	}
	if pc := colByNorm["password"]; pc != nil && !seen[pc.Column] {
		seen[pc.Column] = true
		local.Cols = append(local.Cols, AuthColumn{pc.ColumnQ, "sqlc.arg('password')"})
		local.Assigns = append(local.Assigns, AuthAssign{pc.Param, "hashedPassword"})
	}
	addLiteral(&local, seen, "auth_provider", "'local'")
	if auth.EmailVerification.Enabled {
		addLiteral(&local, seen, "verified", "false")
	}
	if rbacDefault != "" {
		addLiteral(&local, seen, "role", "'"+rbacDefault+"'")
	}
	ctx.AuthCreate = local

	// ── social providers ────────────────────────────────────────────
	for _, provider := range []string{"google", "facebook"} {
		pcfg, ok := auth.SocialAuth[provider]
		if !ok || !pcfg.Enabled {
			continue
		}
		idField := ctx.ProviderIDField[provider]
		idCol := colByNorm[normFieldName(idField)]
		idFC := fieldByNorm(idField)
		if idCol == nil || idFC == nil {
			continue
		}
		userVar := provider + "User"
		title := strings.ToUpper(provider[:1]) + provider[1:]
		if pcfg.RepositoryMethod != "" {
			ctx.SocialLookup[provider] = AuthSocialLookup{Query: "Auth" + pcfg.RepositoryMethod, Column: idCol.ColumnQ}
		}
		spec := AuthCreateSpec{Query: "AuthCreate" + title + "User"}
		seen := map[string]bool{idCol.Column: true}
		spec.Cols = append(spec.Cols, AuthColumn{idCol.ColumnQ, fmt.Sprintf("sqlc.arg('%s')", idCol.Column)})
		idExpr := userVar + ".ID"
		if strings.HasPrefix(idFC.Type, "*") {
			idExpr = "&" + idExpr
		}
		spec.Assigns = append(spec.Assigns, AuthAssign{idCol.Param, idExpr})

		if ec := colByNorm["email"]; ec != nil && !seen[ec.Column] {
			seen[ec.Column] = true
			spec.Cols = append(spec.Cols, AuthColumn{ec.ColumnQ, "sqlc.arg('email')"})
			spec.Assigns = append(spec.Assigns, AuthAssign{ec.Param, userVar + ".Email"})
		}
		for _, fm := range pcfg.FieldMapping {
			c := colByNorm[normFieldName(fm.Target)]
			fc := fieldByNorm(fm.Target)
			if c == nil || fc == nil || seen[c.Column] {
				continue
			}
			var src string
			switch fm.Source {
			case "name":
				src = userVar + ".Name"
			case "picture":
				if provider != "google" {
					continue // only the Google payload carries a picture
				}
				src = userVar + ".Picture"
			default:
				continue
			}
			seen[c.Column] = true
			spec.Cols = append(spec.Cols, AuthColumn{c.ColumnQ, fmt.Sprintf("sqlc.arg('%s')", c.Column)})
			if strings.HasPrefix(fc.Type, "*") {
				src = "&" + src
			}
			spec.Assigns = append(spec.Assigns, AuthAssign{c.Param, src})
		}
		// A NOT NULL username that no mapping sets would break the INSERT
		// (and clash on UNIQUE for a second social user): derive one.
		if uc := colByNorm["username"]; uc != nil && !seen[uc.Column] && uc.NotNull {
			seen[uc.Column] = true
			spec.Cols = append(spec.Cols, AuthColumn{uc.ColumnQ,
				"split_part(sqlc.arg('email'), '@', 1) || '_' || substr(md5(random()::text), 1, 6)"})
		}
		if pc := colByNorm["password"]; pc != nil && !seen[pc.Column] {
			seen[pc.Column] = true
			spec.Cols = append(spec.Cols, AuthColumn{pc.ColumnQ, "''"}) // social users have no local password
		}
		addLiteral(&spec, seen, "auth_provider", "'"+provider+"'")
		if auth.EmailVerification.Enabled {
			addLiteral(&spec, seen, "verified", "true") // provider emails are pre-verified
		}
		if rbacDefault != "" {
			addLiteral(&spec, seen, "role", "'"+rbacDefault+"'")
		}
		ctx.SocialCreate[provider] = spec
	}
}

// authGoExpr builds the Go expression that turns a DTO field (dtoType) into
// the type the sqlc param (the model field type) expects.
func authGoExpr(src, dtoType, modelType string) string {
	dtoPtr := strings.HasPrefix(dtoType, "*")
	modelPtr := strings.HasPrefix(modelType, "*")
	base := strings.TrimPrefix(modelType, "*")
	switch {
	case dtoPtr == modelPtr:
		return src
	case modelPtr && !dtoPtr:
		return "&" + src
	default: // dto pointer, model value → dereference, zero when nil
		return fmt.Sprintf("func() %s { var z %s; if %s != nil { return *%s }; return z }()", base, base, src, src)
	}
}

// goFieldName converts a snake_case register field ("phone_number") to the
// DTO's Go field name ("PhoneNumber").
func goFieldName(s string) string {
	var b strings.Builder
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ' ' }) {
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

// castType is the SQL type used to cast an untyped sqlc.narg() so sqlc can
// infer a concrete Go type (*string) instead of interface{}.
func castType(c *SQLColumn) string {
	if t := strings.TrimSpace(c.SQLType); t != "" {
		return t
	}
	return "text"
}

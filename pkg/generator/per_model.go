package generator

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// per_model.go wires the per-model + project-wide outputs. The heavy SQL
// logic lives in sqlbuilder.go; validation lines in validate.go; response
// metadata in responses.go.

// GenerateAll runs every per-model generator and the project-wide outputs.
func (g *Generator) GenerateAll() error {
	if g.Config == nil {
		return fmt.Errorf("no Config loaded")
	}
	ctx := NewCtx(g.Config)

	for i := range g.Config.Models {
		m := &g.Config.Models[i]
		if err := g.generateModel(m, ctx); err != nil {
			return err
		}
	}

	if err := g.renderTypes(ctx); err != nil {
		return err
	}
	if err := g.renderStore(ctx); err != nil {
		return err
	}
	if err := g.renderStaticRuntimes(); err != nil {
		return err
	}
	if err := g.renderSchemaCombined(ctx); err != nil {
		return err
	}
	if err := g.renderSQLCYAML(); err != nil {
		return err
	}
	if err := g.renderGoMod(ctx); err != nil {
		return err
	}
	if err := g.GenerateAuth(); err != nil {
		return err
	}
	if err := g.GenerateMiddleware(); err != nil {
		return err
	}
	if err := g.GenerateStorage(); err != nil {
		return err
	}
	if err := g.GenerateWebKit(); err != nil {
		return err
	}
	if err := g.GenerateI18N(); err != nil {
		return err
	}
	if err := g.GenerateRBAC(); err != nil {
		return err
	}
	if err := g.GenerateIMAP(); err != nil {
		return err
	}
	if err := g.GenerateChat(); err != nil {
		return err
	}
	if err := g.GenerateNotifications(); err != nil {
		return err
	}
	if err := g.GenerateWebSocket(); err != nil {
		return err
	}
	if err := g.GenerateApp(); err != nil {
		return err
	}
	if err := g.GenerateRoutes(); err != nil {
		return err
	}
	if err := g.GenerateSecurity(); err != nil {
		return err
	}
	if err := g.GenerateDeployment(); err != nil {
		return err
	}
	if err := g.GenerateCICD(); err != nil {
		return err
	}
	if err := g.GenerateK8s(); err != nil {
		return err
	}
	if err := g.GenerateObservability(); err != nil {
		return err
	}
	if err := g.GenerateWebhooks(); err != nil {
		return err
	}
	if err := g.GenerateQueue(); err != nil {
		return err
	}
	if err := g.GenerateCron(); err != nil {
		return err
	}
	if err := g.GenerateSSE(); err != nil {
		return err
	}
	if err := g.GeneratePayment(); err != nil {
		return err
	}
	// Write-once: shared module's go.mod (when share.module is set).
	if err := g.ensureSharedGoMod(); err != nil {
		return err
	}
	// Shared UI kit: write-once components (button, badge, nav item, table
	// actions) + the YAML-driven SEO templates (regenerated every run).
	if err := g.GenerateUIKit(); err != nil {
		return err
	}
	// Write-once: dashboard layout files (header, sidebar, overlay, preloader, home)
	// — emitted ONCE when any model has web_dashboard enabled.
	if err := g.GenerateDashboardLayout(); err != nil {
		return err
	}
	if err := g.GenerateCRUDPages(); err != nil {
		return err
	}
	// Write-once: error / status pages (404, 404_alt, 500, 503, 403, maintenance)
	// + superadmin/partials/preloader — always emit the universal ones; 403
	// is gated on auth/RBAC; maintenance on middleware.maintenance.enabled.
	if err := g.GenerateErrorPages(); err != nil {
		return err
	}
	return nil
}

// generateModel runs every per-model template for one model.
func (g *Generator) generateModel(m *modules.Model, baseCtx Ctx) error {
	mc := buildModelContext(g.Config, m)
	sctx := g.buildSQL(&mc)
	sctx.DBImportPath = g.dbImportPath()
	sctx.TypesImportPath = g.typesImportPath()
	g.buildFormDTOs(sctx)
	g.buildJoinTables(sctx)

	// controller endpoints → projections (sqlc wiring) → endpoint responses
	ctrl := g.buildControllerContext(sctx)
	sctx.Ctrl = ctrl
	eps := []*CtrlEndpoint{}
	if ctrl != nil {
		eps = append(eps, ctrl.Endpoints...)
		eps = append(eps, ctrl.GetterEndpoints...)
	}
	// dashboard pages (nil without web_dashboard); getter pages feed
	// proxy endpoints through the same projection pass
	dashProxies := g.buildDashboardEndpoints(sctx)
	eps = append(eps, dashProxies...)
	if len(eps) > 0 {
		g.buildProjections(sctx, eps)
	}
	if ctrl != nil {
		apiEps := append(append([]*CtrlEndpoint{}, ctrl.Endpoints...), ctrl.GetterEndpoints...)
		g.buildEndpointResponses(sctx, apiEps)
	}
	g.finishDashboard(sctx)

	// Service-specific layers (handlers + dashboard pages) go UNDER
	// <project.dir>/ when set, OR at the top level when project.dir is
	// empty. Shareable layers (dto, response, db) use paths.<layer>Dir
	// which is <shared>/<layer> when shared, OR the top-level default
	// (pkg/dto, pkg/response, internal/db) when not — matching the
	// so multiple services can share them.
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	if err := g.RenderTo("shared/pkg/dto/dto.go",
		fmt.Sprintf("%s/%s_dto.go", g.resolvePaths().DTODir, sctx.ModelLower), sctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/pkg/response/response.go",
		fmt.Sprintf("%s/%s_response.go", g.resolvePaths().ResponseDir, sctx.ModelLower), sctx); err != nil {
		return err
	}
	if ctrl != nil {
		if err := g.RenderTo("internal/api/handlers/handler.go",
			fmt.Sprintf("%sinternal/api/handlers/%s_handler.go", prefix, sctx.ModelLower), sctx); err != nil {
			return err
		}
	}
	// dashboard pages render whenever the builder produced anything —
	// a model-level web_dashboard OR any getter with its own
	if sctx.Dash != nil {
		if err := g.RenderTo("internal/web/dashboard/web_handler.go",
			fmt.Sprintf("%sinternal/web/dashboard/%s_handler.go", prefix, sctx.ModelLower), sctx); err != nil {
			return err
		}
	}
	if err := g.RenderTo("shared/db/schema.sql",
		fmt.Sprintf("%s/schema/%s.sql", g.resolvePaths().DBDir, sctx.ModelLower), sctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/db/queries.sql",
		fmt.Sprintf("%s/queries/%s.sql", g.resolvePaths().DBDir, sctx.ModelLower), sctx); err != nil {
		return err
	}
	return nil
}

// ──────────────────────────────────────────────────────────────────────
// FormDTOs — multipart envelopes for DTOs with file_fields
// ──────────────────────────────────────────────────────────────────────

// FormDTOField is one regular field on a form envelope (json + form tags).
type FormDTOField struct {
	GoName      string
	GoType      string
	JSONTag     string
	ValidateTag string
}

// FormDTOFile is one *multipart.FileHeader field on a form envelope.
type FormDTOFile struct {
	GoName  string
	FormTag string
}

// FormDTO is the multipart envelope for one DTO.
type FormDTO struct {
	Name   string // CreatePostRequestForm
	Alias  string // CreatePostRequest (the sqlc alias)
	Fields []FormDTOField
	Files  []FormDTOFile
}

// buildFormDTOs fills ctx.FormDTOs + ctx.HasFormDTOs for every enabled DTO
// that declares at least one file_fields entry of kind "file".
func (g *Generator) buildFormDTOs(ctx *SQLModelContext) {
	m := ctx.Model
	for _, d := range m.DTOs {
		if !d.Enabled {
			continue
		}
		hasFile := false
		for _, kind := range d.FileFields {
			if kind == "file" {
				hasFile = true
			}
		}
		if !hasFile {
			continue
		}
		fd := FormDTO{
			Name:  d.Name + "Form",
			Alias: d.Name,
		}
		for _, fname := range d.Fields {
			if ft, isFile := d.FileFields[fname]; isFile {
				if ft == "file" {
					if f := findFieldOn(m, fname); f != nil {
						fd.Files = append(fd.Files, FormDTOFile{
							GoName:  f.Name,
							FormTag: f.JSON,
						})
					}
					continue
				}
			}
			f := findFieldOn(m, fname)
			if f == nil {
				continue
			}
			fd.Fields = append(fd.Fields, FormDTOField{
				GoName:      paramFor(ctx, f),
				GoType:      f.DTOType,
				JSONTag:     f.JSON,
				ValidateTag: f.Validate,
			})
		}
		ctx.FormDTOs = append(ctx.FormDTOs, fd)
		ctx.HasFormDTOs = true
	}
}

// paramFor returns the sqlc param name (PascalCase of the column) for a
// field — the field name on the db.XParams alias.
func paramFor(ctx *SQLModelContext, f *coercion.Field) string {
	for _, c := range ctx.SQLColumns {
		if c.GoName == f.Name {
			return c.Param
		}
	}
	return f.Name
}

func findFieldOn(m *modules.Model, name string) *coercion.Field {
	for _, f := range m.ResolvedFields {
		if strings.EqualFold(f.Name, name) {
			return f
		}
	}
	return nil
}

// JoinTableDef is one many-to-many join table for the schema template.
type JoinTableDef struct {
	Name      string // join table name
	OwnCol    string // <this table>_id
	OtherCol  string // <other model>_id
	OwnType   string // SQL type of this model's PK  (bigint | text | uuid)
	OtherType string // SQL type of the other model's PK
}

// buildJoinTables precomputes the m2m join tables (derived name when the
func (g *Generator) buildJoinTables(ctx *SQLModelContext) {
	m := ctx.Model
	for _, rel := range m.Relations {
		if rel.Type != "many_to_many" {
			continue
		}
		rm := g.findModel(rel.Model)
		other := ""
		if rm != nil {
			other = rm.TableName
		} else {
			other = snakeCase(rel.Model) + "s"
		}
		name := rel.JoinTable
		if name == "" {
			name = joinTableName(ctx.TableName, other)
		}
		ctx.JoinTables = append(ctx.JoinTables, JoinTableDef{
			Name:      name,
			OwnCol:    ctx.TableName + "_id",
			OtherCol:  strings.ToLower(rel.Model) + "_id",
			OwnType:   modelPKSQLType(m),
			OtherType: modelPKSQLType(rm),
		})
	}
}

// GenerateModelLayer runs ONLY one per-model layer (dto / response /
// controller / web_handler / model). Used by the --dto-only /
// --response-only / --controller-only / --web-handler-only / --model-only
// CLI flags. The user gets fast iteration on a single layer without
// re-running every generator.
//
// layer is one of: "dto" | "response" | "controller" | "web_handler" | "model".
// "controller" emits the API handler; "web_handler" emits the dashboard
// page handler; "model" emits the SQL schema + queries only.
func (g *Generator) GenerateModelLayer(layer string) error {
	if g.Config == nil {
		return fmt.Errorf("no Config loaded")
	}
	ctx := NewCtx(g.Config)
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	for i := range g.Config.Models {
		m := &g.Config.Models[i]
		mc := buildModelContext(g.Config, m)
		sctx := g.buildSQL(&mc)
		sctx.DBImportPath = g.dbImportPath()
		sctx.TypesImportPath = g.typesImportPath()
		g.buildFormDTOs(sctx)
		g.buildJoinTables(sctx)

		ctrl := g.buildControllerContext(sctx)
		sctx.Ctrl = ctrl
		eps := []*CtrlEndpoint{}
		if ctrl != nil {
			eps = append(eps, ctrl.Endpoints...)
			eps = append(eps, ctrl.GetterEndpoints...)
		}
		dashProxies := g.buildDashboardEndpoints(sctx)
		eps = append(eps, dashProxies...)
		if len(eps) > 0 {
			g.buildProjections(sctx, eps)
		}
		if ctrl != nil {
			apiEps := append(append([]*CtrlEndpoint{}, ctrl.Endpoints...), ctrl.GetterEndpoints...)
			g.buildEndpointResponses(sctx, apiEps)
		}
		g.finishDashboard(sctx)

		switch layer {
		case "dto":
			if err := g.RenderTo("pkg/dto/dto.go",
				fmt.Sprintf("%s/%s_dto.go", g.resolvePaths().DTODir, sctx.ModelLower), sctx); err != nil {
				return err
			}
		case "response":
			if err := g.RenderTo("pkg/response/response.go",
				fmt.Sprintf("%s/%s_response.go", g.resolvePaths().ResponseDir, sctx.ModelLower), sctx); err != nil {
				return err
			}
		case "controller":
			if ctrl == nil {
				fmt.Printf("  ⏭️  %s: no controller endpoints — skipping\n", sctx.ModelLower)
				continue
			}
			if err := g.RenderTo("internal/api/handlers/handler.go",
				fmt.Sprintf("%sinternal/api/handlers/%s_handler.go", prefix, sctx.ModelLower), sctx); err != nil {
				return err
			}
		case "web_handler":
			if sctx.Dash == nil {
				fmt.Printf("  ⏭️  %s: no web_dashboard — skipping\n", sctx.ModelLower)
				continue
			}
			if err := g.RenderTo("internal/web/dashboard/web_handler.go",
				fmt.Sprintf("%sinternal/web/dashboard/%s_handler.go", prefix, sctx.ModelLower), sctx); err != nil {
				return err
			}
		case "model":
			if err := g.RenderTo("db/schema.sql",
				fmt.Sprintf("%s/schema/%s.sql", g.resolvePaths().DBDir, sctx.ModelLower), sctx); err != nil {
				return err
			}
			if err := g.RenderTo("db/queries.sql",
				fmt.Sprintf("%s/queries/%s.sql", g.resolvePaths().DBDir, sctx.ModelLower), sctx); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown layer %q (use dto | response | controller | web_handler | model)", layer)
		}
	}
	_ = ctx
	return nil
}

// ──────────────────────────────────────────────────────────────────────
// project-wide outputs
// ──────────────────────────────────────────────────────────────────────

// renderTypes renders the shared types.go (all enums + structs).
func (g *Generator) renderTypes(ctx Ctx) error {
	enums := make([]*coercion.EnumSpec, 0, len(g.Config.Registry.Enums))
	for _, e := range g.Config.Registry.Enums {
		ec := e
		enums = append(enums, ec)
	}
	sort.Slice(enums, func(i, j int) bool { return enums[i].Name < enums[j].Name })

	// Struct fields may declare an INLINE enum (`type: enum` +
	// `enum: {name, values}`). The raw type string is the literal word
	// "enum", which is not a Go type, and the enum itself is never
	// registered — so resolve the field to the enum's name and make sure
	// the enum gets emitted too.
	known := map[string]bool{}
	for _, e := range enums {
		known[e.Name] = true
	}
	type structView struct {
		Name   string
		Fields []map[string]any
		IsList bool // used as []Name somewhere → also emit NameList
	}
	srcStructs := make([]*coercion.StructSpec, 0, len(g.Config.Registry.Structs))
	for _, st := range g.Config.Registry.Structs {
		srcStructs = append(srcStructs, st)
	}
	sort.Slice(srcStructs, func(i, j int) bool { return srcStructs[i].Name < srcStructs[j].Name })
	structs := make([]structView, 0, len(srcStructs))
	for _, st := range srcStructs {
		sv := structView{Name: st.Name, IsList: g.Config.Registry.Usage[st.Name]["list"]}
		for _, raw := range st.Fields {
			f := make(map[string]any, len(raw))
			for k, v := range raw {
				f[k] = v
			}
			if t, _ := f["type"].(string); t == "enum" {
				if em, ok := f["enum"].(map[string]any); ok {
					name, _ := em["name"].(string)
					if name != "" {
						f["type"] = name
						if !known[name] {
							var vals []string
							if arr, ok := em["values"].([]any); ok {
								for _, v := range arr {
									vals = append(vals, fmt.Sprint(v))
								}
							}
							def, _ := em["default"].(string)
							enums = append(enums, &coercion.EnumSpec{Name: name, Values: vals, Default: def})
							known[name] = true
						}
					}
				}
			}
			sv.Fields = append(sv.Fields, f)
		}
		structs = append(structs, sv)
	}
	sort.Slice(enums, func(i, j int) bool { return enums[i].Name < enums[j].Name })

	tmplCtx := struct {
		Config  *config.Config
		Enums   []*coercion.EnumSpec
		Structs []structView
	}{
		Config:  g.Config,
		Enums:   enums,
		Structs: structs,
	}
	return g.RenderTo("shared/types/types.go",
		g.resolvePaths().TypesDir+"/types.go", tmplCtx)
}

// renderStore renders the project-wide store.go.
func (g *Generator) renderStore(ctx Ctx) error {
	sctx := struct {
		Ctx
		DBImportPath string
	}{Ctx: ctx, DBImportPath: g.dbImportPath()}
	return g.RenderTo("shared/repository/store.go",
		g.resolvePaths().RepositoryDir+"/store.go", sctx)
}

// renderStaticRuntimes emits the hand-written runtime files that the
// generated code depends on (FieldErrors in dto/, formatTime helpers in
// response/). Never overwritten logic — write-once per project.
func (g *Generator) renderStaticRuntimes() error {
	p := g.resolvePaths()
	if err := g.writeOnce(p.DTODir+"/validate.go", fieldErrorsRuntime); err != nil {
		return err
	}
	return g.writeOnce(p.ResponseDir+"/basic_response.go", basicResponseRuntime)
}

// ensureSharedGoMod writes a go.mod for the shared module when share.enabled
// + share.module are both set. The file is NEVER overwritten — the user
// runs `go mod tidy` in <shared_dir>/ to populate go.sum. Mirrors the
//
// The generated go.mod looks like:
//
//	module <shared_module>
//
//	go 1.22
//
//	// Run `go mod tidy` here. Services require this module and, while
//	// developing locally, use `replace <shared_module> => ./<shared_dir>`.
func (g *Generator) ensureSharedGoMod() error {
	p := g.resolvePaths()
	if !p.SharedEnabled || p.SharedModule == "" {
		return nil
	}
	goModPath := p.SharedDir + "/go.mod"
	abs := filepathJoin(g.OutputDir, goModPath)
	if _, err := os.Stat(abs); err == nil {
		// exists — keep the user's copy
		return nil
	}
	if err := os.MkdirAll(filepathDir(abs), 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf(
		"module %s\n\ngo 1.26.10\n\n// Run `go mod tidy` here. Services require this module and,\n"+
			"// while developing locally, use `replace %s => ./%s`.\n",
		p.SharedModule, p.SharedModule, p.SharedDir,
	)
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		return err
	}
	fmt.Printf("  ✅ %s (separate shared module)\n", goModPath)
	return nil
}

// writeOnce writes body to relPath only if it doesn't already exist (the
// user may have customized it).
func (g *Generator) writeOnce(relPath, body string) error {
	abs := filepathJoin(g.OutputDir, relPath)
	if _, err := os.Stat(abs); err == nil {
		return nil // exists — keep the user's copy
	}
	if err := os.MkdirAll(filepathDir(abs), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		return err
	}
	fmt.Printf("  ✅ %s\n", relPath)
	return nil
}

// small path helpers to avoid importing path/filepath twice under aliases.
func filepathJoin(parts ...string) string { return strings.Join(parts, "/") }
func filepathDir(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return "."
}

// renderSchemaCombined renders one project-wide schema.sql for sqlc:
// enum CREATE TYPE statements + every model's table.
func (g *Generator) renderSchemaCombined(_ Ctx) error {
	type pm struct {
		*SQLModelContext
	}
	models := make([]pm, 0, len(g.Config.Models))
	for i := range g.Config.Models {
		m := &g.Config.Models[i]
		mc := buildModelContext(g.Config, m)
		sctx := g.buildSQL(&mc)
		sctx.DBImportPath = g.dbImportPath()
		g.buildJoinTables(sctx)
		models = append(models, pm{sctx})
	}
	tmplCtx := struct {
		Config *config.Config
		Enums  []string
		Models []pm
	}{Config: g.Config, Enums: g.enumSQLStatements(), Models: models}
	return g.RenderTo("shared/db/schema_combined.sql",
		g.resolvePaths().DBDir+"/schema/schema.sql", tmplCtx)
}

// renderSQLCYAML writes the project-wide sqlc.yaml.
func (g *Generator) renderSQLCYAML() error {
	return g.RenderTo("shared/db/sqlc.yaml", "sqlc.yaml", g.buildSQLCConfig())
}

// renderGoMod writes a go.mod for the generated project.
func (g *Generator) renderGoMod(ctx Ctx) error {
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	if err := g.RenderTo("go.work", "go.work", ctx); err != nil {
		return err
	}

	return g.RenderTo("go.mod", prefix+"go.mod", ctx)
}

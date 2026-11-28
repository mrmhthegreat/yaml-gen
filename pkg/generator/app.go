package generator

import (
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// AppContext is the per-run template context for the app scaffolding.
type AppContext struct {
	Config     *config.Config
	Project    *modules.Project
	Server     *modules.Server
	Database   *modules.Database
	Paths      PathsInfo
	UserIDType UserIDTypeInfo
}

func (g *Generator) buildAppContext() *AppContext {
	cfg := g.Config
	// Nil-safe defaults so templates don't nil-deref on optional modules.
	swagger := cfg.Swagger
	if swagger == nil {
		swagger = &modules.Swagger{}
	}
	return &AppContext{
		Config:     cfg,
		Project:    &cfg.Project,
		Server:     &cfg.Server,
		Database:   &cfg.Database,
		Paths:      g.resolvePaths(),
		UserIDType: g.resolveUserIDType(),
	}
}

// GenerateApp emits the top-level application scaffolding files.
// Called from GenerateAll() AFTER all feature generators (so the config
// struct, main.go, etc. reference the generated packages correctly).
func (g *Generator) GenerateApp() error {
	ctx := g.buildAppContext()
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// config.go — Config struct + Init() + setDefaults() + populateFromViper()
	if err := g.RenderTo("shared/config/config.go", g.resolvePaths().ConfigDir+"/config.go", ctx); err != nil {
		return err
	}

	// database.go — pgx pool init (NO GORM)
	if err := g.RenderTo("shared/config/database.go", g.resolvePaths().ConfigDir+"/database.go", ctx); err != nil {
		return err
	}

	// redis.go — when redis.enabled
	if g.Config.Redis != nil && g.Config.Redis.Enabled {
		if err := g.RenderTo("shared/config/redis.go", g.resolvePaths().ConfigDir+"/redis.go", ctx); err != nil {
			return err
		}
	}

	// config.yaml — env var names with defaults
	if err := g.RenderTo("shared/config/config.yaml", "config.yaml", ctx); err != nil {
		return err
	}

	// permissions.yaml — RBAC permissions + role defaults
	if err := g.RenderTo("shared/config/permissions.yaml", "permissions.yaml", ctx); err != nil {
		return err
	}

	// main.go — server entry point (NO GORM, uses config.Store)
	if err := g.RenderTo("cmd/server/main.go", prefix+"cmd/server/main.go", ctx); err != nil {
		return err
	}

	// utils.go — helper functions
	if err := g.RenderTo("pkg/utils/utils.go", prefix+"pkg/utils/utils.go", ctx); err != nil {
		return err
	}

	// handler.go — error handling
	if err := g.RenderTo("pkg/errors/handler.go", prefix+"pkg/errors/handler.go", ctx); err != nil {
		return err
	}

	// README.md
	if err := g.RenderTo("deploy/infra/README.md", prefix+"README.md", ctx); err != nil {
		return err
	}

	// .gitignore
	if err := g.RenderTo("deploy/infra/gitignore", prefix+".gitignore", ctx); err != nil {
		return err
	}

	return nil
}

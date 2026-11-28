package generator

import (
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// Also emits the SQL schema for the webhooks + webhook_deliveries tables
// (sqlc-native; user runs `sqlc generate` to materialise the typed queries
// the Store exposes).

// WebhooksContext is the per-run template context for webhook generation.
type WebhooksContext struct {
	Config   *config.Config
	Project  *modules.Project
	Webhooks *modules.Webhooks
	Module   string
	Paths    PathsInfo
	UserID   UserIDTypeInfo // webhooks.user_id must match the user PK type

	// Derived / normalized fields.
	TimeoutGo string   // "10 * time.Second" — defaults to 10s
	Events    []string // validated event names (entity.action shape)
}

// eventShapeRE — the same shape as the audit eventRE: `entity.action`.
var webhookEventRE = strings.NewReplacer()

func (g *Generator) buildWebhooksContext() *WebhooksContext {
	cfg := g.Config
	if cfg.Webhooks == nil || !cfg.Webhooks.Enabled {
		return nil
	}

	w := cfg.Webhooks
	ctx := &WebhooksContext{
		Config:   cfg,
		Project:  &cfg.Project,
		Paths:    g.resolvePaths(),
		Webhooks: w,
		Module:   cfg.Project.Module,
		UserID:   g.resolveUserIDType(),
	}

	// Normalize timeout: "10s" / "5m" / 10 (seconds) → "10 * time.Second".
	timeout := strings.TrimSpace(w.Timeout)
	if timeout == "" {
		timeout = "10s"
	}
	secs, err := parseDurationObs(timeout, "webhooks.timeout")
	if err != nil {
		ctx.TimeoutGo = "10 * time.Second"
	} else {
		ctx.TimeoutGo = goDurationObs(secs)
	}

	// Events: pass-through (no normalization — the schema doesn't constrain the
	// shape; the dispatcher just sends the event name in the X-Webhook-Event
	// header and the user wires the routing themselves).
	ctx.Events = w.Events
	return ctx
}

// GenerateWebhooks emits the webhook dispatcher package + the SQL schema when
// webhooks.enabled is true. The schema goes into internal/db/schema/webhooks.sql
// (sqlc-native).
func (g *Generator) GenerateWebhooks() error {
	ctx := g.buildWebhooksContext()
	if ctx == nil {
		return nil
	}

	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// pkg/webhook/dispatcher.go (uses *repopkg.Store for delivery persistence)
	if err := g.RenderTo("shared/pkg/webhooks/dispatcher.go",
		prefix+"pkg/webhook/dispatcher.go", ctx); err != nil {
		return err
	}

	// internal/db/schema/webhooks.sql (sqlc-native — user runs `sqlc generate`)
	if err := g.RenderTo("shared/db/webhooks_schema.sql",
		g.resolvePaths().DBDir+"/schema/webhooks.sql", ctx); err != nil {
		return err
	}

	// internal/db/queries/webhooks.sql (sqlc-native — user runs `sqlc generate`)
	if err := g.RenderTo("shared/db/webhooks_queries.sql",
		g.resolvePaths().DBDir+"/queries/webhooks.sql", ctx); err != nil {
		return err
	}

	return nil
}

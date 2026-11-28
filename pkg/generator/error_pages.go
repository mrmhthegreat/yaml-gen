package generator

import (
	"fmt"
)

// error_pages.go — emits the static error / status HTML pages.
//
// Templates emitted (write-once under html/templates/errors/ + html/templates/superadmin/partials/):
//   - 404.html            — generic 404 Not Found (always emitted)
//   - 404_alt.html        — TailAdmin variant with "Back to Home" button (always emitted)
//   - 500.html            — Internal Server Error (always emitted)
//   - 503.html            — Service Unavailable, static (always emitted)
//   - 403.html            — Forbidden / Not Authorized (only when authentication.enabled OR rbac.enabled)
//   - maintenance.html    — Maintenance page with Alpine.js countdown (only when middleware.maintenance.enabled)
//   - superadmin/partials/preloader.html — the spinner sub-template referenced by all error pages (always emitted)
//
// All emit as write-once files — re-running the generator keeps the user's
// hand-edits. The templates use Go text/template syntax at runtime (the
// error handler executes them with a map[string]any context containing
// .trans.* i18n strings + .maintenance_end_time on the maintenance page).
// At GENERATION time we just write the raw template text — we don't execute
// it — so the runtime sub-templates the templates reference (e.g.
// superadmin/partials/preloader) don't need to exist in the generator's
// own template tree.

// GenerateErrorPages emits the error / status HTML pages as write-once
// files. Called from GenerateAll() — always emits the four universal
// pages (404, 404_alt, 500, 503) + the preloader partial, and emits 403
// and maintenance.html conditionally based on auth/RBAC/maintenance flags.
func (g *Generator) GenerateErrorPages() error {
	if g.Config == nil {
		return nil
	}

	// Build the list of (template, output-path) pairs to emit.
	// Universal pages always emit; 403 is gated on auth OR rbac;
	// maintenance is gated on middleware.maintenance.enabled.
	files := []struct{ tmpl, path string }{
		// Universal error pages — every project needs these.
		{"html/errors/404.html", "html/templates/errors/404.html"},
		{"html/errors/404_alt.html", "html/templates/errors/404_alt.html"},
		{"html/errors/500.html", "html/templates/errors/500.html"},
		{"html/errors/503.html", "html/templates/errors/503.html"},
		// Preloader sub-template — always emit so the error pages
		// can {{template "superadmin/partials/preloader"}}.
		{"html/superadmin/partials/preloader.html", "html/templates/superadmin/partials/preloader.html"},
	}

	// 403.html — only when auth OR RBAC is enabled. Without either, no
	// user-facing route can produce a "not authorized" 403, so emitting
	// the page would be dead weight.
	authEnabled := g.Config.Authentication != nil && g.Config.Authentication.Enabled
	rbacEnabled := g.Config.RBAC != nil && g.Config.RBAC.Enabled
	if authEnabled || rbacEnabled {
		files = append(files, struct{ tmpl, path string }{
			"html/errors/403.html", "html/templates/errors/403.html",
		})
	}

	// maintenance.html — only when middleware.maintenance.enabled. Without
	// the maintenance middleware, no route redirects to /under-maintenance,
	// so the page would be unreachable.
	if g.Config.Middleware != nil && g.Config.Middleware.Maintenance.Enabled {
		files = append(files, struct{ tmpl, path string }{
			"html/errors/maintenance.html", "html/templates/errors/maintenance.html",
		})
	}

	// Context is intentionally minimal — these are write-once files whose
	// runtime context (.trans, .maintenance_end_time) is supplied by the
	// error handler at request time, NOT by the generator. We just need a
	// non-nil ctx so writeOnceTmpl's signature is satisfied.
	ctx := map[string]interface{}{
		"Config": g.Config,
	}
	for _, f := range files {
		if err := g.writeOnceTmpl(f.tmpl, f.path, ctx); err != nil {
			return fmt.Errorf("emit error page %s: %w", f.path, err)
		}
	}
	return nil
}

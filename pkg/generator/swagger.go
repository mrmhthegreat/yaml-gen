package generator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var routeParam = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

// swagPath turns a router path (/api/items/:id) into an OpenAPI one (/api/items/{id}).
func swagPath(p string) string { return routeParam.ReplaceAllString(p, "{$1}") }

// swagInfo renders the general API annotations `swag init` reads above main().
// It is empty unless swagger.enabled is true.
func (g *Generator) swagInfo() string {
	sw := g.Config.Swagger
	if sw == nil || !sw.Enabled {
		return ""
	}
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	var b strings.Builder
	add := func(tag, val string) {
		if val = oneLine(val); val != "" {
			fmt.Fprintf(&b, "// @%s %s\n", tag, val)
		}
	}
	add("title", or2(sw.Title, "API"))
	add("version", or2(sw.Version, "1.0"))
	add("description", sw.Description)
	add("contact.name", sw.Contact.Name)
	add("contact.email", sw.Contact.Email)
	add("license.name", sw.License.Name)
	add("license.url", sw.License.URL)
	add("host", sw.Host)
	// The @Router paths are already absolute, so swagger.base_path must not be added twice.
	add("BasePath", "/")
	add("schemes", strings.Join(sw.Schemes, " "))

	names := map[string]bool{"FullAuth": true, "AuthAuth": true}
	for _, n := range []string{"api_auth", "web_auth"} {
		names[capitalizeWord(n)+"Auth"] = true
	}
	if g.Config.Middleware != nil {
		for _, d := range g.Config.Middleware.Definitions {
			names[capitalizeWord(d.Name)+"Auth"] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		fmt.Fprintf(&b, "// @securityDefinitions.apikey %s\n// @in header\n// @name Authorization\n", n)
	}
	return b.String()
}

// swagOverrides tells swag how to document types it cannot parse itself.
const swagOverrides = "replace encoding/json.RawMessage object\n"

// swagDirs lists, relative to the service folder, what `swag init` reads besides cmd/server.
func (g *Generator) swagDirs() string {
	p := g.resolvePaths()
	dirs := []string{"internal/api/handlers"}
	prefix := g.Config.Project.Dir + "/"
	for _, d := range []string{p.DTODir, p.ResponseDir, p.DBDir, p.TypesDir} {
		if strings.HasPrefix(d, prefix) {
			d = strings.TrimPrefix(d, prefix)
		} else {
			d = "../" + d
		}
		dirs = append(dirs, d)
	}
	return strings.Join(dirs, ",")
}

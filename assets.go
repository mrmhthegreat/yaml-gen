// Package yamlgen embeds the template tree and the web assets, so a single
// compiled binary is self-contained: no templates/ or web/ directory needs
// to sit next to yaml-gen / yaml-gen-server at runtime.
//
// The templates are still plain .tmpl files under templates/ during
// development; this package only bakes them into the binary at build time.
// Pass --templates <dir> to the generator to load a tree from disk instead.
package yamlgen

import (
	"embed"
	"io/fs"
)

//go:embed m.yaml
var example []byte

// Example returns the annotated m.yaml the binaries were built with. It is both
// the Studio starting point and the source of its option descriptions.
func Example() []byte { return example }

// content holds both trees. The "all:" prefix is required: plain patterns
// skip files starting with "." or "_", which would silently drop
// templates/deploy/security/.gosec.json.tmpl and .semgrep.yml.tmpl.
//
//go:embed all:templates all:web
var content embed.FS

// Templates returns the embedded templates/ tree — the .tmpl sources the
// generator renders. Feed it to generator.NewFS.
func Templates() fs.FS {
	sub, err := fs.Sub(content, "templates")
	if err != nil {
		// Unreachable: "templates" is a valid name and //go:embed guarantees
		// the subtree exists at compile time.
		panic("yamlgen: embedded templates missing: " + err.Error())
	}
	return sub
}

// Web returns the embedded web/ tree (index.html, docs.html, assets/) served by
// yaml-gen-server.
func Web() fs.FS {
	sub, err := fs.Sub(content, "web")
	if err != nil {
		panic("yamlgen: embedded web assets missing: " + err.Error()) // unreachable, see above
	}
	return sub
}

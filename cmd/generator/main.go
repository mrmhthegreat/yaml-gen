// Command generator is the unified entry point for loading, coercing, and
//
// Usage:
//
//	yaml-gen --config path/to/m.yaml                 # validate everything
//	yaml-gen --config path/to/m.yaml --strict         # warnings = errors
//	yaml-gen --config path/to/m.yaml --module rbac   # filter to one module
//	yaml-gen --config path/to/m.yaml --validate-only # don't try to generate
//
// Exit codes:
//
//	0  all validations passed (no hard errors; warnings allowed unless --strict)
//	1  one or more hard errors (or warnings under --strict)
//	2  file unreadable / YAML unparseable / CLI misuse
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	yamlgen "github.com/mrmhthegreat/yaml-gen" // embedded templates + web assets
	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/errors"
	"github.com/mrmhthegreat/yaml-gen/pkg/generator"
	"github.com/mrmhthegreat/yaml-gen/pkg/postgen"
	"github.com/mrmhthegreat/yaml-gen/pkg/studio"
)

func main() {
	// `yaml-gen studio [flags]` opens the web UI. It generates by running this
	// same binary, so one file is all you need.
	if len(os.Args) > 1 && os.Args[1] == "studio" {
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ cannot find my own path: %v\n", err)
			os.Exit(2)
		}
		studio.Main(os.Args[2:], self)
		return
	}

	var (
		configPath     string
		moduleFilter   string
		strict         bool
		validateOnly   bool
		listModules    bool
		showSummary    bool
		generate       bool
		formatOnly     bool
		sqlcOnly       bool
		postGen        bool
		tidy           bool
		dtoOnly        bool
		responseOnly   bool
		controllerOnly bool
		webHandlerOnly bool
		modelOnly      bool
		templatesDir   string
		outputDir      string
	)
	flag.StringVar(&configPath, "config", "", "path to m.yaml (required)")
	flag.StringVar(&moduleFilter, "module", "", "filter results to one module (e.g. rbac, models)")
	flag.BoolVar(&strict, "strict", false, "treat warnings as errors")
	flag.BoolVar(&validateOnly, "validate-only", false, "validate only (skip code generation)")
	flag.BoolVar(&listModules, "list-modules", false, "print the list of module names and exit")
	flag.BoolVar(&showSummary, "summary", true, "print a one-line pass/fail summary")
	flag.BoolVar(&generate, "generate", false, "generate code into --output (default: ./generated)")
	flag.BoolVar(&formatOnly, "format-only", false, "run goimports/gofmt on --output (skip generation; doesn't need --config)")
	flag.BoolVar(&sqlcOnly, "sqlc-only", false, "run `sqlc generate` in --output (skip generation; doesn't need --config)")
	flag.BoolVar(&postGen, "post-gen", true, "after --generate: run sqlc generate, then format + fix imports (unused removed, missing std added; goimports too when installed). --post-gen=false skips")
	flag.BoolVar(&tidy, "tidy", false, "with post-gen: also run `go mod tidy` in every generated module (needs network)")
	flag.BoolVar(&dtoOnly, "dto-only", false, "generate only the per-model DTOs (with --generate)")
	flag.BoolVar(&responseOnly, "response-only", false, "generate only the per-model response structs (with --generate)")
	flag.BoolVar(&controllerOnly, "controller-only", false, "generate only the per-model API handlers (with --generate)")
	flag.BoolVar(&webHandlerOnly, "web-handler-only", false, "generate only the per-model web dashboard handlers (with --generate)")
	flag.BoolVar(&modelOnly, "model-only", false, "generate only the per-model SQL schema + queries (with --generate)")
	flag.StringVar(&templatesDir, "templates", "", "load the .tmpl tree from this directory on disk instead of the embedded one (use ./templates to pick up local template edits without rebuilding)")
	flag.StringVar(&outputDir, "output", "generated", "output directory for generated code (default: ./generated)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, `yaml-gen — load, coerce, validate, and (optionally) generate code from a Go-Fiber master config.

Usage:
  yaml-gen --config path/to/m.yaml [flags]
  yaml-gen studio [--port 8080]            open the web UI

Flags:`)
		flag.PrintDefaults()
		fmt.Fprintln(os.Stderr, `
Examples:
  yaml-gen --config m.yaml                                  # validate
  yaml-gen --config m.yaml --strict                          # warnings = errors
  yaml-gen --config m.yaml --module rbac                     # filter to one module
  yaml-gen --config m.yaml --generate                         # validate + generate code
  yaml-gen --config m.yaml --generate --post-gen              # generate + run goimports / sqlc / go mod tidy
  yaml-gen --config m.yaml --generate --dto-only              # generate only DTOs (per-model)
  yaml-gen --config m.yaml --generate --controller-only       # generate only API handlers (per-model)
  yaml-gen --config m.yaml --generate --model-only           # generate only schema + queries (per-model)
  yaml-gen --output ./generated --format-only                 # run goimports/gofmt on existing output
  yaml-gen --output ./generated --sqlc-only                   # run sqlc generate in --output
  yaml-gen --list-modules`)
	}
	flag.Parse()

	if listModules {
		for _, m := range config.ModuleNames() {
			fmt.Println(m)
		}
		os.Exit(0)
	}

	// --format-only and --sqlc-only don't need --config; they operate on existing --output.
	if formatOnly {
		if err := postgen.Run(outputDir, postgen.Options{Format: true}); err != nil {
			fmt.Fprintf(os.Stderr, "❌ format: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if sqlcOnly {
		if err := postgen.Run(outputDir, postgen.Options{SQLC: true}); err != nil {
			fmt.Fprintf(os.Stderr, "❌ sqlc: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if configPath == "" {
		flag.Usage()
		os.Exit(2)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ load failed: %v\n", err)
		os.Exit(2)
	}

	items := cfg.ValidationErrors.Items()

	// Whether we may generate is decided on EVERY finding. --module only filters
	// what is printed: an error it hides must still stop generation.
	blocking := 0
	for _, e := range items {
		if e.IsHard() || strict {
			blocking++
		}
	}
	if moduleFilter != "" {
		filtered := make([]errors.ValidationError, 0, len(items))
		for _, e := range items {
			if e.Module == moduleFilter {
				filtered = append(filtered, e)
			}
		}
		items = filtered
	}

	// Sort: hard errors first, then by module, then by path.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].IsHard() != items[j].IsHard() {
			return items[i].IsHard()
		}
		if items[i].Module != items[j].Module {
			return items[i].Module < items[j].Module
		}
		return items[i].Path < items[j].Path
	})

	// Print
	hardCount, warnCount := 0, 0
	for _, e := range items {
		fmt.Println(e.Error())
		if e.IsHard() {
			hardCount++
		} else {
			warnCount++
		}
	}

	if showSummary {
		fmt.Println()
		if hardCount == 0 && (warnCount == 0 || !strict) {
			fmt.Printf("✅ config valid: %d hard errors, %d warnings\n", hardCount, warnCount)
		} else {
			fmt.Printf("❌ config invalid: %d hard errors, %d warnings\n", hardCount, warnCount)
		}
	}

	// ── code generation ──
	if generate && blocking == 0 {
		// Filter flags: when any of --dto-only / --response-only / etc. is
		// set, run only the per-model emission for that one layer. When
		// none are set, run the full GenerateAll() pipeline (every
		// generator + every model).
		layerFilter := ""
		anyLayer := false
		type layerFlag struct {
			on   bool
			name string
		}
		flags := []layerFlag{
			{dtoOnly, "dto"},
			{responseOnly, "response"},
			{controllerOnly, "controller"},
			{webHandlerOnly, "web_handler"},
			{modelOnly, "model"},
		}
		for _, lf := range flags {
			if lf.on {
				if anyLayer {
					fmt.Fprintln(os.Stderr, "❌ only one of --dto-only / --response-only / --controller-only / --web-handler-only / --model-only may be set at a time")
					os.Exit(2)
				}
				layerFilter = lf.name
				anyLayer = true
			}
		}

		tplSrc := "embedded"
		var gen *generator.Generator
		if templatesDir != "" {
			tplSrc = templatesDir
			gen, err = generator.New(cfg, templatesDir, outputDir)
		} else {
			gen, err = generator.NewFS(cfg, yamlgen.Templates(), outputDir)
		}
		fmt.Printf("\n🚀 generating code into %s/ (templates: %s)\n", outputDir, tplSrc)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ generator init: %v\n", err)
			os.Exit(2)
		}
		if anyLayer {
			if err := gen.GenerateModelLayer(layerFilter); err != nil {
				fmt.Fprintf(os.Stderr, "❌ generation: %v\n", err)
				os.Exit(2)
			}
			fmt.Printf("✅ %s layer generated — output: %s/\n", layerFilter, outputDir)
		} else {
			if err := gen.GenerateAll(); err != nil {
				fmt.Fprintf(os.Stderr, "❌ generation: %v\n", err)
				os.Exit(2)
			}
			fmt.Printf("✅ generation complete — output: %s/\n", outputDir)
		}

		// post-gen (default on): sqlc generate → format + fix imports → [go mod tidy].
		if postGen {
			if err := postgen.Run(outputDir, postgen.Options{SQLC: true, Format: true, Tidy: tidy}); err != nil {
				fmt.Fprintf(os.Stderr, "❌ post-gen: %v\n", err)
				os.Exit(2)
			}
		}
	} else if generate {
		fmt.Fprintf(os.Stderr, "❌ skipping generation — fix %d problem(s) first (run without --module to see all of them)\n", blocking)
		os.Exit(1)
	}

	if moduleFilter != "" {
		// when filtering, exit 0 even on warnings (the user is auditing one module)
		if hardCount == 0 || (strict && hardCount == 0 && warnCount == 0) {
			os.Exit(0)
		}
	}
	if strict && warnCount > 0 {
		os.Exit(1)
	}
	if hardCount > 0 {
		os.Exit(1)
	}
	os.Exit(0)
}

// helper so the unused-import linter doesn't fire if we strip strings later
var _ = strings.Contains

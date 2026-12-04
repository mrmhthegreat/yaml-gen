// Command refgen regenerates web/docs.html (the configuration reference) from m.yaml.
//
//	go run ./cmd/refgen          write web/docs.html
//	go run ./cmd/refgen -check   exit 1 if web/docs.html is out of date (used by CI)
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/docgen"
)

func main() {
	in := flag.String("in", "m.yaml", "annotated example configuration")
	out := flag.String("out", "web/docs.html", "reference page to write")
	check := flag.Bool("check", false, "fail if the page is stale instead of writing it")
	flag.Parse()
	if err := run(*in, *out, *check); err != nil {
		fmt.Fprintln(os.Stderr, "refgen:", err)
		os.Exit(1)
	}
}

func run(in, out string, check bool) error {
	src, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	secs, err := docgen.Load(src, config.SectionTypes())
	if err != nil {
		return err
	}
	page := []byte(docgen.RenderHTML(secs))
	if check {
		cur, err := os.ReadFile(out)
		if err != nil || !bytes.Equal(cur, page) {
			return fmt.Errorf("%s is out of date — run `make reference`", out)
		}
		fmt.Println("reference is up to date")
		return nil
	}
	if err := os.WriteFile(out, page, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d sections)\n", out, len(secs))
	return nil
}

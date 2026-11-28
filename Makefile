.PHONY: test build run validate tidy clean zip

GO ?= go
CONFIG ?= tests/integration/testdata/m.yaml

test:
	$(GO) test ./... -v -count=1

test-short:
	$(GO) test ./... -count=1

build:
	$(GO) build -o bin/yaml-gen ./cmd/generator

run:
	$(GO) run ./cmd/generator --config $(CONFIG) --validate-only

validate: run

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin/

zip:
	cd .. && zip -r yaml-gen.zip yaml-gen -x 'yaml-gen/.git/*' 'yaml-gen/bin/*'

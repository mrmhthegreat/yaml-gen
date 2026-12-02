.PHONY: reference test test-short lint build run validate tidy clean zip docs docs-serve

GO ?= go
CONFIG ?= m.yaml

# Regenerate the configuration reference (web/docs.html) from m.yaml.
# A test fails when it is stale, so run this after editing m.yaml.
reference:
	go run ./cmd/refgen

docs:
	$(GO) run ./cmd/docs

docs-serve:
	$(GO) run ./cmd/docs --serve

test:
	$(GO) test ./... -v -count=1

test-short:
	$(GO) test ./... -count=1

# Same linter set and config as CI (.github/workflows/ci.yml, .golangci.yml).
# Keep it green locally so the CI lint job never surprises you.
lint:
	@command -v golangci-lint >/dev/null 2>&1 || { \
		echo "golangci-lint not found — install it first:"; \
		echo "  https://golangci-lint.run/welcome/install/"; \
		exit 1; }
	golangci-lint run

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

.PHONY: build test coverage-check lint swagger docker docker-build run clean

MODULE=sandbox/backend
IMAGE_NAME=backend
BINARY_NAME=bin/server
DOCKER_IMAGE=$(IMAGE_NAME):latest
PORT=3000
COVERAGE_MIN=70

build:
	go build -o $(BINARY_NAME) ./backend/cmd/server

test:
	go test ./backend/... ./shared/... -race -coverprofile=coverage.out

coverage-check: test
	@total=$$(go tool cover -func=coverage.out | awk '/^total:/ {gsub("%","",$$3); print $$3}'); \
	echo "Total coverage: $$total% (minimum $(COVERAGE_MIN)%)"; \
	awk -v t="$$total" -v m="$(COVERAGE_MIN)" 'BEGIN { exit !(t+0 >= m+0) }'

lint:
	cd backend && golangci-lint run ./...
	cd shared && golangci-lint run ./...

docker-build:
	@echo "Building Docker image..."
	docker build -f infra/docker/Dockerfile -t $(DOCKER_IMAGE) .

docker: docker-build

run:
	docker compose -f infra/docker/docker-compose.yml up --build

clean:
	rm -rf bin/ coverage.out coverage.html

# OpenAPI spec -> backend/docs. Run sqlc first: the request types come from it.
# encoding/json is listed so that swag can resolve json.RawMessage (see .swaggo).
# Needs: go install github.com/swaggo/swag/cmd/swag@latest
swagger:
	cd backend && swag init -g main.go -o docs --outputTypes json,yaml \
		-d cmd/server,$$(ls -d internal/api/handlers ../shared/dto ../shared/response ../shared/db ../shared/types 2>/dev/null | paste -sd, -),$$(go list -f '{{.Dir}}' encoding/json)

-include infra/security/Makefile.security

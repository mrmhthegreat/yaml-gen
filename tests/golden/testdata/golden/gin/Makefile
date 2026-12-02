.PHONY: build test coverage-check lint migrate docker docker-build run clean

MODULE=sandbox/backend
IMAGE_NAME=backend
BINARY_NAME=bin/server
DOCKER_IMAGE=$(IMAGE_NAME):latest
PORT=3000
COVERAGE_MIN=70

build:
	go build -o $(BINARY_NAME) ./cmd/server

test:
	go test ./... -race -coverprofile=coverage.out

coverage-check: test
	@total=$$(go tool cover -func=coverage.out | awk '/^total:/ {gsub("%","",$3); print $3}'); \
	echo "Total coverage: $$total% (minimum $(COVERAGE_MIN)%)"; \
	awk -v t="$$total" -v m="$(COVERAGE_MIN)" 'BEGIN { exit !(t+0 >= m+0) }'

lint:
	golangci-lint run ./...

docker-build:
	@echo "Building Docker image..."
	docker build -t $(DOCKER_IMAGE) .

docker: docker-build

run:
	docker compose up --build

clean:
	rm -rf bin/ coverage.out coverage.html

-include Makefile.security

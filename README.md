<div align="center">

# yaml-gen

**Describe your backend in one YAML file. Get a complete, compiling Go project.**

Models, REST API, auth, RBAC, queues, payments, observability, Docker/Kubernetes and CI —
generated for **Fiber v3**, **Gin** or **Chi**.

[![CI](https://github.com/mrmhthegreat/yaml-gen/actions/workflows/ci.yml/badge.svg)](https://github.com/mrmhthegreat/yaml-gen/actions/workflows/ci.yml)
[![Security](https://github.com/mrmhthegreat/yaml-gen/actions/workflows/security.yml/badge.svg)](https://github.com/mrmhthegreat/yaml-gen/actions/workflows/security.yml)
[![Release](https://img.shields.io/github/v/release/mrmhthegreat/yaml-gen)](https://github.com/mrmhthegreat/yaml-gen/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[Documentation](https://mrmhthegreat.github.io/yaml-gen/) · [Getting started](docs/content/getting-started.md) · [Configuration](docs/content/configuration.md) · [Contributing](CONTRIBUTING.md)

</div>

## Why yaml-gen

- **One source of truth.** A single `m.yaml` drives the schema, SQL, DTOs, handlers, routes and infra.
- **Validated before it generates.** Typed loading, coercion and a cross-module dependency matrix
  ("if I enable X, what else must be on?") catch mistakes with clear messages.
- **Pick your framework.** Switch `project.framework` between `fiber`, `gin` and `chi`; CI builds all three on every commit.
- **Type-safe SQL.** Queries are generated for [sqlc](https://sqlc.dev) with pgx/v5 — no ORM, no reflection.
- **Batteries included.** Auth (email/password, OTP, social), RBAC, sessions, i18n, email, IMAP, storage,
  chat/WebSocket/SSE, queues, cron, webhooks, payments, Swagger, observability, security, Docker/K8s, GitHub Actions.

## Quick start

```bash
git clone https://github.com/mrmhthegreat/yaml-gen.git && cd yaml-gen
go build -o bin/yaml-gen ./cmd/generator

bin/yaml-gen --config m.yaml --validate-only      # check the config
bin/yaml-gen --config m.yaml --generate           # writes ./generated
```

Requires **Go 1.26+**. Install [`sqlc`](https://docs.sqlc.dev/en/stable/overview/install.html) to get the
database layer generated in the same run (otherwise use `--post-gen=false`).

Prefer a UI? `go run ./cmd/server --port 8080` opens **yaml-gen Studio**: guided forms, live validation, file preview and zip download.

## What you get

```
generated/
├── backend/   # cmd/, internal/ (handlers, routes, middleware), pkg/, config/
├── shared/    # db (sqlc), dto, response, jwt, email, queue, cron, payment ...
├── html/      # dashboard templates
├── infra/     # docker, k8s, deploy, security
├── .github/   # generated CI workflows
├── sqlc.yaml  config.yaml  permissions.yaml  go.work  Makefile
```

## Documentation

| Guide | |
|---|---|
| [Getting started](docs/content/getting-started.md) | install, first generation, run the result |
| [Configuration](docs/content/configuration.md) | every `m.yaml` section explained |
| [CLI reference](docs/content/cli.md) | all flags with examples |
| [Frameworks & output](docs/content/frameworks.md) | Fiber vs Gin vs Chi, generated layout |
| [UI kit & SEO](docs/content/ui-kit.md) | shared components and the `seo:` section |
| [Releasing](docs/content/releasing.md) | how CI, security checks and releases work |

## Project health

Every pull request runs tests (Linux + macOS), `golangci-lint`, `govulncheck`, CodeQL, dependency review,
and generates + builds a project for each framework. Releases are fully automatic from
[Conventional Commits](https://www.conventionalcommits.org) — see [CONTRIBUTING.md](CONTRIBUTING.md).
Report vulnerabilities privately per [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE) © yaml-gen contributors

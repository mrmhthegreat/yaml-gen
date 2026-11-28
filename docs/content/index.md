---
title: Introduction
description: What yaml-gen is, what it generates, and when to use it.
---

# Introduction

**yaml-gen** turns one YAML file into a complete, compiling Go backend. You describe your models and switch on the
features you need; yaml-gen validates the configuration, then generates the schema, SQL, DTOs, handlers, routes,
middleware, infrastructure and CI for your project.

```yaml
project:
  module: github.com/acme/shop
  framework: fiber        # fiber | gin | chi

models:
  - name: Product
    table_name: products
    fields:
      - { name: ID,    type: int64,  primary: true, auto_increment: true, json: id }
      - { name: Name,  type: string, not_null: true, json: name }
      - { name: Price, type: float64, json: price }
```

```bash
yaml-gen --config m.yaml --generate
```

## What you get

| Layer | Generated for you |
|---|---|
| **Data** | PostgreSQL schema and queries for [sqlc](https://sqlc.dev) with pgx/v5, typed Go repositories |
| **API** | DTOs, response structs, REST controllers, routes, request validation |
| **Security** | Email/password, OTP and social login, JWT, sessions, RBAC, CORS, CSRF, rate limiting |
| **Realtime** | WebSocket hub, SSE, chat, in-app and push notifications (FCM) |
| **Background work** | Queues, cron jobs (optionally stored in the database), outgoing webhooks |
| **Integrations** | Payments, file storage, SMTP, IMAP, i18n |
| **Operations** | Swagger, metrics/logs/traces, Docker, Kubernetes manifests, GitHub Actions workflows |

## Why use it

- **One source of truth.** The same file drives the schema, SQL, DTOs, handlers, routes and infrastructure, so they
  cannot drift apart.
- **Validated before it generates.** Typed loading, shorthand coercion and a cross-module dependency matrix catch
  mistakes such as “websocket notifications need the websocket module” with a precise message.
- **No runtime magic.** The output is ordinary Go: no ORM, no reflection-heavy framework, nothing that depends on
  yaml-gen at runtime. You can read it, change it, and keep it.
- **Pick your HTTP framework.** Switch `project.framework` between `fiber` (v3), `gin` and `chi`. The data layer,
  auth and infrastructure are shared; CI builds all three on every commit.
- **Safe to regenerate.** Files meant for you to edit are *write-once* and never overwritten. Everything else is
  regenerated and clearly marked.

## How the docs are organized

<div class="cards">
<a class="card" href="installation/"><h3>Installation</h3><p>Binaries, building from source and requirements.</p></a>
<a class="card" href="quickstart/"><h3>Quickstart</h3><p>From an empty folder to a running API in five minutes.</p></a>
<a class="card" href="configuration/"><h3>Configuration</h3><p>The structure of <code>m.yaml</code> and the shorthand it understands.</p></a>
<a class="card" href="cli/"><h3>CLI reference</h3><p>Every flag of the generator and the Studio server.</p></a>
</div>

!!! note "Project status"
    yaml-gen is under active development and follows [semantic versioning](https://semver.org). Releases are
    published automatically from [Conventional Commits](https://www.conventionalcommits.org); see
    [Releases & CI](releasing/).

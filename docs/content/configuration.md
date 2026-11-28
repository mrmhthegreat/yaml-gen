---
title: Configuration
description: The structure of m.yaml, its sections, and the shorthand it understands.
---

# Configuration

`m.yaml` is the single input. Every top-level section is a **module** with its own typed struct and validation.
`yaml-gen --config m.yaml --list-modules` prints them all.

!!! tip "Start from the bundled example"
    The `m.yaml` shipped with the project is both a valid config **and** inline documentation. Every key is
    explained in a comment, and the whole file passes validation. Copy it and delete what you do not need.

## Reading the comments

| Marker | Meaning |
|---|---|
| `[C]` | Compulsory: generation fails or produces broken code without it |
| `[O]` | Optional: has a sensible default |
| `[D: value]` | The default used when the key is omitted |
| `[!]` | Warning: a wrong value causes a compile-time or runtime error |
| `[?]` | Conditional: only relevant when its parent feature is on |
| `[X]` | Example block: copy it or delete it |

## Sections

| Section | Purpose |
|---|---|
| `project` | Go module path, output `dir`, `framework` (`fiber`, `gin`, `chi`), `user_model_name`, `repository_name` |
| `helpers`, `template_engine`, `static_files`, `i18n` | Shared helpers, HTML templating, static files, translations |
| `session` | Cookie/session store. Required for browser (web) auth; not needed for a pure JWT API |
| `email` | SMTP sending |
| `server`, `features` | HTTP server limits and feature toggles |
| `database`, `redis` | PostgreSQL settings; Redis for OTP and RBAC cache (falls back to memory with a warning) |
| `swagger` | OpenAPI documentation |
| `share` | Layers shared between services through a separate Go module |
| `authentication` | Email/password, OTP, social providers, web auth |
| `middleware` | Built-in and custom middleware |
| `rbac` | Roles, permissions, cache, admin controller |
| `enums`, `structs`, `models` | Your data model: enums, embedded structs, tables, relations, DTOs |
| `imap`, `storage` | Mailbox integration; file storage providers |
| `chat`, `websocket`, `sse`, `notifications`, `fcm` | Realtime features and push |
| `queue`, `cron`, `webhooks` | Background jobs, scheduled jobs, outgoing webhooks |
| `ci`, `security`, `deployment`, `observability` | Generated workflows, hardening, deployment, metrics/logs/traces |
| `payment` | Payment providers |

For every key of every section, see the interactive [Configuration reference](../../reference/).

## Secrets are never written in YAML

Keys that end in `_env` hold the **name** of an environment variable, not its value:

```yaml
database:
  driver: postgres
  url_env: DATABASE_URL     # the generated service reads $DATABASE_URL
```

## Shorthand (coercion)

The loader normalizes common shorthand so you do not repeat yourself.

| You write | You get |
|---|---|
| `type: enum` with `enum: { name: X, values: [...] }` | an inline enum registered and referenced by name |
| `type: "[]Attachment"` | a JSONB list of the `Attachment` struct |
| `type: "*GeoPoint"` | a nullable struct |
| `type: "[]string"`, `"[]int64"` | PostgreSQL arrays |
| `jsonb`, `jsonmap`, `map[string]any` | `json.RawMessage` |
| `soft_delete: true` | soft delete with default options |
| a model without an `ID` field | `ID int64`, primary key, auto-increment |
| a user model without auth fields | the fields your enabled auth features need |
| `storage: embedded` with `prefix: home_` | real columns such as `home_street`, `home_city` |

## Dependencies between sections

Turning a feature on can require others. The validator tells you exactly what is missing; the full list is in the
[dependency matrix](../dependency-matrix/).

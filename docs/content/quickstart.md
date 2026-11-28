---
title: Quickstart
description: Generate and run your first backend.
---

# Quickstart

This walkthrough creates a small product catalog API. It takes about five minutes.

## 1. Write a config

Create `m.yaml`:

```yaml
project:
  module: github.com/acme/shop     # Go module path used in every import
  dir: backend                     # folder for the service
  framework: fiber                 # fiber | gin | chi
  user_model_name: User            # must match a model below

server:
  port: 8080

database:
  driver: postgres
  url_env: DATABASE_URL            # the NAME of the env var, never the secret

models:
  - name: User
    table_name: users
    timestamps: true
    fields:
      - { name: ID,       type: int64,  primary: true, auto_increment: true, json: id }
      - { name: Fullname, type: string, not_null: true, json: fullname }

  - name: Product
    table_name: products
    timestamps: true
    pagination: true
    fields:
      - { name: ID,    type: int64,   primary: true, auto_increment: true, json: id }
      - { name: Name,  type: string,  not_null: true, json: name }
      - { name: Price, type: float64, json: price }
```

## 2. Validate

```bash
yaml-gen --config m.yaml --validate-only
```

```text
✅ config valid: 0 hard errors, 0 warnings
```

Errors stop generation; warnings are reported but do not. See [Validation](../validation/).

## 3. Generate

```bash
yaml-gen --config m.yaml --generate --output generated
```

yaml-gen writes the project, then runs `sqlc generate`, formats the code and fixes imports. No `sqlc`? Add
`--post-gen=false` and run it yourself later.

## 4. Build and run

```bash
cd generated/backend
go mod tidy
go build ./...
```

!!! tip "Multi-module output"
    With the `share:` section enabled, shared code lives in a second Go module and `go.work` wires both together.
    The generated project’s own `README` has the authoritative commands for your settings.

## 5. Iterate

Edit `m.yaml`, validate, and generate again. Generated files are overwritten; files marked *write-once* are
created the first time and then left alone, so your edits are safe. See [How it works](../how-it-works/).

## Where next?

- Turn on features such as authentication, RBAC or queues: [Recipes](../recipes/).
- Learn the model syntax: [Models & fields](../models/).
- Prefer forms to YAML? Try the [Studio](../studio/).

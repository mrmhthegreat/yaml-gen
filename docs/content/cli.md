---
title: CLI reference
description: Every flag of yaml-gen and yaml-gen-server.
---

# CLI reference

```text
yaml-gen --config m.yaml [flags]
```

## Generator (`yaml-gen`)

| Flag | Default | Description |
|---|---|---|
| `--config` | — | Path to `m.yaml`. Required, except with `--format-only` and `--sqlc-only` |
| `--validate-only` | `false` | Validate and exit; nothing is written |
| `--strict` | `false` | Treat warnings as errors |
| `--module NAME` | — | Show results for a single module (e.g. `rbac`, `models`) |
| `--list-modules` | `false` | Print module names and exit |
| `--summary` | `true` | Print a one-line pass/fail summary |
| `--generate` | `false` | Generate code into `--output` |
| `--output DIR` | `generated` | Output directory |
| `--templates DIR` | `templates` | Root of the template tree |
| `--post-gen` | `true` | After generating: run `sqlc generate`, format and fix imports |
| `--tidy` | `false` | With post-gen: run `go mod tidy` in each generated module (needs network) |
| `--format-only` | `false` | Only format and fix imports in `--output`; no config needed |
| `--sqlc-only` | `false` | Only run `sqlc generate` in `--output`; no config needed |
| `--model-only` | `false` | With `--generate`: only per-model SQL schema and queries |
| `--dto-only` | `false` | With `--generate`: only per-model DTOs |
| `--response-only` | `false` | With `--generate`: only per-model response structs |
| `--controller-only` | `false` | With `--generate`: only per-model API handlers |
| `--web-handler-only` | `false` | With `--generate`: only per-model dashboard handlers |

### Exit status

`0` on success. Non-zero when validation fails (or warns, with `--strict`) or generation fails.

### Examples

```bash
yaml-gen --config m.yaml --list-modules
yaml-gen --config m.yaml --validate-only --module middleware
yaml-gen --config m.yaml --validate-only --strict
yaml-gen --config m.yaml --generate --post-gen=false     # no sqlc installed
yaml-gen --config m.yaml --generate --tidy               # also run go mod tidy
yaml-gen --format-only --output generated
```

## Studio server (`yaml-gen-server`) {#studio-server-yaml-gen-server}

| Flag | Default | Description |
|---|---|---|
| `--port` | `8080` | HTTP port |
| `--templates` | `templates` | Template root |
| `--sessions` | temp dir | Where generation sessions are stored |
| `--generator-bin` | `yaml-gen` | Generator binary to invoke |
| `--verbose` | `false` | Log requests and spawned commands |

| Environment variable | Description |
|---|---|
| `API_KEY` | When set, every `/api/*` request must send a matching `X-API-Key` header |

See [Studio](../studio/) for the HTTP API.

# CLI reference

```
yaml-gen --config m.yaml [flags]
```

| Flag | Default | Description |
|---|---|---|
| `--config` | — | Path to `m.yaml` (required, except with `--format-only` / `--sqlc-only`) |
| `--validate-only` | false | Validate and exit; no code generation |
| `--strict` | false | Treat warnings as errors |
| `--module NAME` | — | Show results for one module (e.g. `rbac`, `models`) |
| `--list-modules` | false | Print module names and exit |
| `--summary` | true | Print a one-line pass/fail summary |
| `--generate` | false | Generate code into `--output` |
| `--output DIR` | `generated` | Output directory |
| `--templates DIR` | `templates` | Template tree root |
| `--post-gen` | true | After generating: `sqlc generate`, format, fix imports |
| `--tidy` | false | With post-gen: run `go mod tidy` in each generated module (needs network) |
| `--format-only` | false | Only format and fix imports in `--output` |
| `--sqlc-only` | false | Only run `sqlc generate` in `--output` |
| `--dto-only`, `--response-only`, `--model-only`, `--controller-only`, `--web-handler-only` | false | Generate just that layer (with `--generate`) |

## Examples
```bash
yaml-gen --config m.yaml --list-modules
yaml-gen --config m.yaml --module middleware --validate-only
yaml-gen --config m.yaml --generate --post-gen=false     # no sqlc installed
yaml-gen --format-only --output generated
```

## Web server (`cmd/server`)
| Flag | Default | Description |
|---|---|---|
| `--port` | 8080 | HTTP port |
| `--templates` | `templates` | Template root |
| `--sessions` | temp dir | Where generation sessions are stored |
| `--generator-bin` | `yaml-gen` | Generator binary to invoke |
| `--verbose` | false | Log requests and spawned commands |

API: `GET /api/example` (bundled `m.yaml`), `GET /api/schema` (every option: type, default, choices, description), `GET /api/modules`, `POST /api/validate`, `POST /api/generate`, `GET /api/session/…`.

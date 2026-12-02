---
title: Studio (web UI)
description: Configure and generate from the browser.
---

# Studio

Studio is a local web UI for people who prefer forms to YAML.

```bash
go run ./cmd/server --port 8080
# or, from a release archive:
./yaml-gen-server --port 8080
```

Open <http://localhost:8080>.

## What it does

- Choose a framework and toggle features. Missing requirements are flagged with a one-click fix.
- Edit models in a table.
- See validation results live.
- Preview generated files and download them as a `.zip`.
- Switch to the **raw YAML** tab at any time.

!!! important "Start it from the project folder"
    Studio looks for `m.yaml` and `templates/` relative to the working directory.

## HTTP API

| Endpoint | Purpose |
|---|---|
| `GET /api/example` | The bundled example config |
| `GET /api/modules` | Module names and descriptions |
| `POST /api/validate` | Validate a config |
| `POST /api/generate` | Generate into a session |
| `GET /api/session/…` | Browse or download a session’s files |
| `GET /docs` | The configuration reference |

## Security

Studio is a developer tool intended for `localhost`; do not expose it to the internet as-is. By default the `/api/*`
endpoints are open. Set the `API_KEY` environment variable to require an `X-API-Key` header on every API request:

```bash
API_KEY=change-me ./yaml-gen-server --port 8080
curl -H "X-API-Key: change-me" http://localhost:8080/api/modules
```

All server flags are listed in the [CLI reference](../cli/#studio-server-yaml-gen-server).

# sandbox/backend

> Go Fiber backend generated with yaml-gen (sqlc + pgx, NO GORM)

## Quick Start

Run `go mod tidy` in each module folder, set your values in `config.yaml`, then start the server
**from the project root** (it opens `./config.yaml`, `./html` and `./static`):

```bash
go run ./backend/cmd/server
```

## Database

Schema files are in `internal/db/schema/`. Apply them with:
```bash
psql -f internal/db/schema/schema.sql
psql -f internal/db/schema/schema_rbac.sql
psql -f internal/db/schema/schema_chat.sql
psql -f internal/db/schema/schema_email.sql
psql -f internal/db/schema/schema_notification.sql
```

Then run `sqlc generate` to produce the typed query methods.

## Configuration

Copy `config.yaml` and fill in your real values. Every key is an env-var name.

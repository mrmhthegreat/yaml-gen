# sandbox/backend

> Go Fiber backend generated with yaml-gen (sqlc + pgx, NO GORM)

## Quick Start

```bash
go mod tidy
go run cmd/server/main.go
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

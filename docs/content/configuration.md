# Configuration (`m.yaml`)

`m.yaml` is the single input. Every top-level section is a **module** with its own typed struct and
validation (`yaml-gen --list-modules` prints them). In the bundled file, comments mark each key:
`[C]` compulsory, `[O]` optional, `[D: …]` the default used when omitted.

!!! tip "Every option, always up to date"
    The [interactive configuration reference](../reference/) lists **every** option of every module with its
    type, default, choices and whether it is required. It is generated from the annotated `m.yaml`, so it cannot
    fall behind the code. Use its search box to find an option by name or description.

## Sections

| Section | Purpose |
|---|---|
| `project` | Go module path (`module`), output `dir`, `framework` (`fiber`, `gin`, `chi`), `user_model_name`, `repository_name` |
| `helpers`, `template_engine`, `static_files` | Shared helpers, HTML templating and static file serving |
| `session` | Cookie/session store. Required for web (browser) social-auth endpoints; not needed for a pure JWT API |
| `email` | SMTP sending; generates `pkg/email/sendMail.go` (`SendVerificationCode`, `SendEmail`, `SendRawEmail`) |
| `server`, `features` | **Required** HTTP server limits and feature toggles |
| `database`, `redis` | PostgreSQL settings; Redis for OTP and RBAC cache (disabled → in-memory fallback with a warning) |
| `swagger` | OpenAPI documentation |
| `share` | Which layers (domain, models, …) several services share through a separate module |
| `authentication` | Email/password, OTP, social providers. Missing user fields (`Email`, `Username`, `Password`, `Verified`, `AuthProvider`, …) are auto-injected |
| `middleware` | Built-in and custom middleware; must resolve `user_id` (and `role` when RBAC is on) |
| `rbac` | Roles, permissions, optional cache and generated admin controller |
| `enums`, `structs`, `models` | Your data model: inline enums/structs, tables, relations, DTOs, endpoints |
| `imap`, `storage` | Mailbox integration; file storage providers (only the provider named by `provider_env` needs credentials) |
| `chat`, `websocket`, `sse`, `notifications`, `fcm` | Realtime features and push notifications |
| `seo` | Titles, descriptions, canonical, Open Graph, Twitter cards and JSON-LD per page — see [UI kit & SEO](ui-kit.md) |
| `queue`, `cron`, `webhooks` | Background jobs, scheduled jobs (`dynamic: true` stores them in a table), outgoing webhooks |
| `ci`, `security`, `deployment`, `observability` | Generated GitHub workflows, hardening, load balancer/deployment, metrics/logs/traces |
| `payment` | Payment providers; each `*_env` key holds the **name** of an environment variable, never the secret |

## Coercion: write less YAML
The loader normalizes shorthand so you do not repeat yourself.

| You write | You get |
|---|---|
| `type: enum` + `enum: {name: X, …}` | an inline enum registered and referenced by name |
| `type: "[]Attachment"` | a JSONB list of `Attachment` |
| `type: "*GeoPoint"` | a nullable struct |
| `[]string`, `[]int64` | PostgreSQL arrays |
| `jsonb`, `jsonmap`, `map[string]any` | `json.RawMessage` |
| `soft_delete: true` | soft delete with default options |
| a model without `ID` | `ID int64`, primary key, auto-increment |
| a user model without auth fields | the fields your enabled auth features need |

## Dependencies between sections
Enabling a feature can require others; the validator reports this with a clear message. Examples:
- `notifications.websocket.enabled` requires `websocket.enabled`; `notifications.push.enabled` requires `fcm.enabled`.
- `chat` support mode requires `rbac.enabled` and `chat.realtime_enabled`.
- `fcm.enabled` requires `credentials_path_env` and `project_id_env`.

Run `yaml-gen --config m.yaml --validate-only` any time to check your file.

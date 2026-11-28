---
title: Validation
description: Errors, warnings and how to read them.
---

# Validation

Validation runs before anything is written. Run it on its own at any time:

```bash
yaml-gen --config m.yaml --validate-only
```

## Output format

```text
[error] authentication.identifier.login_methods: at least one login_method must have enabled: true. (authentication; code=auth.no_login_method)
[error] database.driver: database.driver is required (postgres | mysql | sqlite). (database; code=database.driver_required)

❌ config invalid: 2 hard errors, 0 warnings
```

Each finding has a **path**, a **message**, the **module** and a stable **code** you can search for.

| Severity | Effect |
|---|---|
| **error** (hard) | Generation stops and the exit status is non-zero |
| **warning** | Printed, generation continues. With `--strict`, warnings fail the run too |

## Useful flags

```bash
yaml-gen --config m.yaml --validate-only --module rbac   # only findings for one module
yaml-gen --config m.yaml --validate-only --strict        # warnings become errors (good for CI)
```

## Typical findings

| Code | Meaning |
|---|---|
| `auth.no_login_method` | Authentication is on but no login method is enabled |
| `database.driver_required` | `database.driver` is missing |
| `cors.creds_wildcard` | `allow_origins: "*"` combined with `allow_credentials: true` is rejected by browsers |
| `session.insecure_cookie` | `cookie_secure` is false; fine for local development, not for production |

!!! tip "Use it in CI"
    `yaml-gen --config m.yaml --validate-only --strict` makes a cheap pre-merge check that your configuration stays
    consistent.

---
title: Frameworks
description: Fiber, Gin and Chi: what differs and what is shared.
---

# Frameworks

Set `project.framework` in `m.yaml`:

| Value | Router | Notes |
|---|---|---|
| `fiber` | Fiber **v3** | Express-style routing; uses Fiber v3 middleware (session, healthcheck, storage) |
| `gin` | Gin | Uses `gin-contrib` middleware |
| `chi` | Chi | Standard `net/http` handlers |

`net/http` is accepted by validation, but no templates ship for it yet.

## What is shared

The database layer, DTOs, responses, auth logic and infrastructure are identical across frameworks. Only the HTTP
layer (router, handlers, middleware adapters) differs. This is verified on every commit: CI generates a project for
each framework and builds it.

## Switching

Change one line and generate again:

```yaml
project:
  framework: gin
```

!!! note
    Hand-written code you added to write-once handler stubs is framework-specific and is not translated.
    Plan to switch early, or port those stubs yourself.

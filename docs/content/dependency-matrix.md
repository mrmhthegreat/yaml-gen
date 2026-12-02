---
title: Dependency matrix
description: If I turn this on, what else must be on?
---

# Dependency matrix

The validator enforces these relationships. The last column is what happens when the requirement is missing.

| Turn on | You also need | If missing |
|---|---|---|
| anything | `project.module` and `user_model_name` | error |
| `user_model_name` | a model with that exact name | error |
| `rbac` | `authentication.enabled: true` | error |
| `imap`, `chat`, `websocket` | `authentication.enabled: true` | error |
| `imap.controller`, `imap.web_dashboard` | `rbac.enabled: true` | warning |
| `authentication.web_auth` | `session.enabled: true` | error (aborts) |
| `social_auth.*.endpoints.web` | `session.enabled: true` | error (aborts) |
| `email_verification` | `email.enabled: true` | error (aborts) |
| `email_password.forgot_password` | `email.enabled: true` | error (aborts) |
| `register_fields[].file_upload` | `storage.enabled: true` | runtime panic |
| `redis` (optional) | nothing | falls back to memory; OTP is lost on restart |
| `rbac.cache: redis` | `redis.enabled: true` | falls back to a local cache |
| `auto_generate_routes` / `_all: true` | non-empty `controller.middleware` | controller disabled |
| any middleware you reference | declared in `middleware.definitions` (only `web_auth` and `api_auth` are built in) | ignored (no auth context) |
| ownership / `.own` permissions | middleware that provides `user_id` and `role` | ownership disabled |
| `middleware.dashboard` | `rbac.enabled` and `roles[].dashboard_path` | broken redirects |
| FCM admin endpoints | `rbac.enabled: true` | error |
| `notifications.websocket.enabled` | `websocket.enabled: true` | error (fatal) |
| `notifications.push.enabled` | `fcm.enabled: true` | error (fatal) |
| chat realtime | `chat.realtime_enabled` and `websocket` | REST only |
| `chat.modes.support` | `rbac.enabled` and `chat.realtime_enabled` | warning, skipped |
| websocket role pools / support | `rbac.enabled` and roles defined | error / skipped |
| websocket rooms | a pool with `key_by: room_id` | no rooms |
| presence channel | `websocket.presence.enabled: true` | channel dropped |
| notify channel | `notifications.websocket.enabled` | channel dropped |

---
title: Recipes
description: Common setups and which sections of m.yaml to keep.
---

# Recipes

You rarely need every module. Start from the bundled `m.yaml`, delete (or set `enabled: false` on) what you do not
need, and keep the prerequisites listed below.

## A. JSON API with JWT login

The smallest useful setup.

- **Keep:** `project`, `authentication.email_password`, `middleware` (`api_auth`, CORS, logging), `models` (User and yours)
- **Turn off:** email verification, forgot password, web auth, social auth
- **Delete:** `rbac`, `imap`, `storage`, `chat`, `fcm`, `notifications`, `websocket`

## B. Server-rendered web app

Cookies and HTML pages.

- **Keep:** `session.enabled: true`, `authentication.web_auth.enabled: true`, `middleware` (`web_auth`, `csrf`)
- **Add** `email.enabled: true` if you verify email addresses

## C. Role-based admin panel

- **Keep:** recipe A or B, plus `rbac` and the `rbac` / `dashboard` middleware
- **Add** `rbac_config` blocks inside each model controller

## D. Chat and live updates

- **Keep:** recipe A or B, plus `chat` and `websocket` with `chat.realtime_enabled: true`
- **Add** `notifications` with `websocket.enabled: true` for in-app toasts, and `fcm` plus `notifications.push` for
  offline push

## E. Inbox and mailer

- **Keep:** `email.enabled`, `imap`, `rbac` and `api_auth`

!!! warning "The golden rule for middleware"
    Whatever middleware protects a route **must** place `user_id` (always) and `role` (when RBAC is on) into the
    request context. Otherwise the generator warns and disables ownership checks.

Each feature has prerequisites. The complete list is in the [dependency matrix](../dependency-matrix/).

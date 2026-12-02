---
title: UI kit & SEO
description: Shared dashboard components and the YAML-driven SEO block.
---

# UI kit & SEO

Dashboard pages are built from **shared components** and a **YAML-driven SEO block**, so you change something
once and it changes everywhere.

## Components
Generated once into `html/templates/components/components.html` and **never overwritten** — edit it freely.

| Component | Use |
|---|---|
| `ui/button`, `ui/link_button` | Buttons and link-buttons (`Variant`: `primary`, `secondary`, `danger`) |
| `ui/badge` | Status pills (`Color`: `success`, `warning`, `error`, or gray) |
| `ui/nav_item` | One sidebar menu entry (icon, label, permission check, active state) |
| `ui/table_actions` | View / Edit / Delete cell for a table row, gated by permissions |

```html
{{template "ui/button" (dict "Label" "Save" "Variant" "primary" "Type" "submit")}}
{{template "ui/badge" (dict "Label" "Active" "Color" "success")}}
{{template "ui/table_actions" (dict "Base" "/admin/post" "ID" .ID "Perm" "post")}}
```

The sidebar already uses `ui/nav_item` for every entry. To restyle all menu items, edit that one block.
To add your own component, add a `{{define "ui/my_card"}}…{{end}}` block to the same file and call it with `dict`.
The `dict` and `safe` helpers are registered by the generated app for Fiber, Gin and Chi.

## Dashboard pages (generated from your models)
For every model with `web_dashboard.enabled: true`, each run writes four pages to
`html/templates/dashboard/<model>/`: `list`, `create`, `edit` and `show` (turn one off with `web_dashboard.pages`).
They are built in two layers:

| Decided at generation time (from `m.yaml`) | Decided at runtime |
|---|---|
| Table columns, sort headers, form inputs (text, textarea, number, checkbox, date, dropdown, list, JSON) | Rows, the record being edited, permissions, CSRF token |
| Dropdown choices from an enum type or `validate: oneof=a b c` | Buttons, badges, menu items and row actions (shared components) |
| Menu entries and their links (`dashboard/menu.html`) | |

Generated every run (do not edit): the four pages and `dashboard/menu.html`.
Written once (yours to edit): `dashboard/layout.html` (page shell), `components/components.html` and
`static/js/crud.js` (what the pages do: load, search, sort, delete, validate, save).

The pages load and save through session-authenticated JSON routes under `/_data/<dashboard path>`
(for example `/_data/dashboard/posts`). They call the **same controller methods as the REST API**, so
validation, DTOs and RBAC checks are identical, but they are protected by the web session middleware
(`web_auth`, with CSRF) instead of a bearer token. Nothing is duplicated and the REST API is unchanged.

The dashboard middleware comes from `web_dashboard.middleware` (default `[web_auth]`). If a framework does
not generate `Web_authMiddleware` — today Gin and Chi — no session middleware or data routes are emitted,
so no unauthenticated endpoints are ever created.

## SEO (`seo:` in `m.yaml`)
```yaml
seo:
  enabled: true
  site_name: "My App"
  base_url: "https://example.com"        # canonical, og:url, absolute image URLs
  default_title: "My App — build faster"
  title_template: "%s | My App"          # exactly one %s
  default_description: "Up to 160 characters."
  default_image: "/static/og-image.png"
  locale: "en_US"
  twitter_handle: "@myapp"
  theme_color: "#4f46e5"
  robots: "index,follow"
  organization: {name: "My App", logo: "https://example.com/logo.png", same_as: ["https://github.com/you"]}
  pages:
    pricing: {title: "Pricing", description: "Simple plans.", path: "/pricing", robots: "index,follow"}
```

It generates `html/templates/seo/seo.html` (**regenerated every run — edit `m.yaml`, not this file**) with:
- `ui/seo`: `<title>`, description, robots, canonical, Open Graph, Twitter card, theme colour and JSON-LD.
- `seo/<page>`: one template per page key, ready to drop into `<head>`.

```html
<head>
  {{template "seo/pricing" .}}                                  <!-- static page from YAML -->
  {{template "ui/seo" (dict "Title" .Post.Title "Path" .Path)}} <!-- dynamic page -->
</head>
```

Built-in keys: `signin`, `signup`, `forgot_password`, `reset_password`, `verify_email`, `admin`, `error`.
Login, admin and error pages default to `noindex`. With `enabled: false` every page is `noindex,nofollow`.

`yaml-gen --validate-only` checks the base URL, the `%s` placeholder, robots directives, and warns about titles over
60 and descriptions over 160 characters.

**Not generated yet:** `robots.txt` and `sitemap.xml`.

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

## The wizard

Studio walks you through six short steps. A stepper on the left shows where you are, marks finished steps ✓, and
flags a step with ! when it contains a problem.

| Step | What you do |
|---|---|
| **1. Start** | Start from the bundled example, import your own `m.yaml` (choose a file, drop it, or paste), or resume your saved draft. |
| **2. Project** | Pick Fiber v3, Gin or Chi, and set the Go module path, output folder and user model. **More project options…** opens every other `project` setting. |
| **3. Features** | Switch capabilities on or off. Use a preset (*API only*, *SaaS starter*, *Realtime app*, *Everything*), filter by category or search. A feature whose requirement is off shows **Needs authentication (enable)** — one click fixes it. Every enabled feature has a **Settings…** button, and **Core settings** covers the always-on sections (server, database, middleware, enums, structs…). |
| **4. Models** | Add a model blank or from a template (Blog post, Product, Customer), edit fields (type, JSON name, primary, unique, required, index) and turn **Admin dashboard pages** on per model. **Model options…** and each field's **⋯** button open every other model and field setting. |
| **5. Review** | See what you chose, read validation problems (each one has a **Fix in …** button that jumps to the right step), preview or download the `m.yaml`. |
| **6. Generate** | One click builds the project. Browse and preview the files, download a `.zip`, and copy the commands to run it. |

### Settings: every option, not just switches

**Settings…**, **Model options…** and the field **⋯** buttons open a drawer with the real options of that part of
your configuration:

- the right input for each option: switch, dropdown for fixed choices, number, text, comma-separated list, and a
  repeater for lists of objects (add and remove items);
- a **required** badge, the default value, and a one-line description under each option;
- nested groups you can collapse, and a **search box** that filters options by name or description;
- **+ Add an option…** at the end of each group lists the options your file doesn't set yet, so nothing is hidden
  just because the example omitted it, and ✕ removes an optional one;
- changes apply immediately, validation updates live, and **Esc** closes the drawer.

The options and their descriptions come from the server's `/api/schema` (built from the same sources as the
[configuration reference](../reference/)), so they always match what the generator accepts.

Good to know:

- **Your work is saved automatically** in this browser (a *draft saved* badge flashes). Close the tab and choose
  *Resume your draft* next time.
- **Validation is live.** The badge in the top bar shows *valid*, warnings, or the number of problems.
- Editing through the forms rewrites the YAML, so **comments in an imported file are not kept**. Use *Edit raw YAML…*
  on the Review step for full control.
- Admin dashboard pages are generated for Fiber today; Gin and Chi do not get them yet.
- The previous single-page interface is still available at <http://localhost:8080/legacy>.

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
| `GET /legacy` | The previous single-page interface |

## Security

Studio is a developer tool intended for `localhost`; do not expose it to the internet as-is. By default the `/api/*`
endpoints are open. Set the `API_KEY` environment variable to require an `X-API-Key` header on every API request:

```bash
API_KEY=change-me ./yaml-gen-server --port 8080
curl -H "X-API-Key: change-me" http://localhost:8080/api/modules
```

All server flags are listed in the [CLI reference](../cli/#studio-server-yaml-gen-server).

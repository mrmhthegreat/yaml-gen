---
title: Studio (web UI)
description: Configure and generate from the browser.
---

# Studio

Studio is a local web UI for people who prefer forms to YAML.

```bash
yaml-gen studio --port 8080
# or, from a source checkout:
go run ./cmd/generator studio --port 8080
```

Open <http://localhost:8080>.

## The steps

Every choice is written to one file, and you can watch it happen: the `m.yaml` sits next to the forms, shows the part
you are working on, and highlights the lines you just changed.

| Step | What you do |
|---|---|
| **1. Start** | Start from the full example or a preset (*API only*, *SaaS starter*, *Realtime app*), open your own `m.yaml` (choose, drop or paste), or resume your saved draft. |
| **2. Project** | Pick Fiber v3, Gin or Chi, and set the Go module path, service folder and user model. |
| **3. Features** | Switch features on or off, grouped by area, or apply a preset. A feature whose requirement is off says what it needs, with a **Turn on** link. **Settings** opens every option of a feature. Features your file does not mention are listed too; switching one on adds its section. *Shared settings* covers server, database, middleware, enums and structs. |
| **4. Models** | Add a model blank or from a template, edit and reorder fields, and turn on admin dashboard pages. **Model options** and a field's **⋯** button open everything else. |
| **5. Review** | Read the problems and fix most of them with one click, then download the `m.yaml`. |
| **6. Generate** | Build the project, browse the files as a tree, download a `.zip`, and copy the commands to run it. |

### Presets and fixes

Turning a feature off often leaves options behind that still rely on it, for example email verification when email is
off. A preset settles these for you: it turns such options off and tells you how many it changed. When you hit the same
problem by hand, Review offers both ways out: **Turn on Email / SMTP** or **Turn off Email verification**.

Presets keep `rbac` on. Without it, the role rules in a model's `rbac_config` are ignored and any signed-in user can
change or delete any record; validation warns about this.

### The YAML pane

- **Edit** lets you type into the section you are looking at, or the whole file. Mistakes are reported with their line number.
- **Undo** and **Redo** cover every change, from the forms and from the YAML.
- On a narrow window the pane is behind the **YAML** button in the top bar.

### Settings: every option, not just switches

**Settings**, **Model options** and the field **⋯** buttons open a drawer with the real options of that part of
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

- **Your work is saved automatically** in this browser. Close the tab and choose
  *Resume your draft* next time.
- **Validation is live.** The status in the top bar shows *valid*, warnings, or the number of problems.
- Studio rewrites the YAML, so **comments in an imported file are not kept**.
- Admin dashboard pages need the **Template engine** feature; validation says so when it is off.
- The previous single-page interface is still available at <http://localhost:8080/legacy>.

Studio works from any folder and without internet access: the example, the templates and the page itself are built into
the one `yaml-gen` binary. An `m.yaml` in the working directory, or one of its parents, replaces the built-in example.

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

Studio is a developer tool. It listens on `127.0.0.1` only, refuses requests sent by other websites, and limits request
size. To reach it from another machine or from Docker, pass `--host 0.0.0.0` **and** set an API key; do not expose it to
the internet as-is. By default the `/api/*` endpoints are open. Set the `API_KEY` environment variable to require an `X-API-Key` header on every API request:

```bash
API_KEY=change-me yaml-gen studio --port 8080
curl -H "X-API-Key: change-me" http://localhost:8080/api/modules
```

All server flags are listed in the [CLI reference](../cli/#studio-yaml-gen-studio).

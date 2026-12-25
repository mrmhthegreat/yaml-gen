---
title: Getting started
description: Install, configure, validate and generate your first backend in four steps.
---

# Getting started

## 1. Install
Download a binary from the [Releases](https://github.com/mrmhthegreat/yaml-gen/releases) page, or build from source:

```bash
git clone https://github.com/mrmhthegreat/yaml-gen.git && cd yaml-gen
go build -o bin/yaml-gen ./cmd/generator
```

Release archives include the `templates/` folder the generator reads at runtime. Run the binary from the
unpacked folder, or point at it with `--templates /path/to/templates`.

**Requirements:** Go 1.26+. Optional: `sqlc` (database layer) and `goimports` (extra import fixing).

## 2. Configure
Start from the bundled `m.yaml`. The most important block is `project`:

```yaml
project:
  framework: fiber     # fiber | gin | chi
```

Then enable the features you need (`authentication`, `rbac`, `queue`, `payment`, ...) and describe your
`models`. See [Configuration](configuration.md).

## 3. Validate
```bash
bin/yaml-gen --config m.yaml --validate-only
```
Errors stop generation; warnings are printed. Add `--strict` to treat warnings as errors.

## 4. Generate
```bash
bin/yaml-gen --config m.yaml --generate --output generated
```
After generation the tool runs `sqlc generate`, formats the code and fixes imports (`--post-gen`, on by default).

## 5. Run the result
```bash
cd generated
cd shared  && go mod tidy
cd ../backend && go mod edit -require=sandbox/shared@v0.0.0 -replace=sandbox/shared=../shared && go mod tidy
cd ..
go run ./backend/cmd/server
```
Put your database URL and secrets in `config.yaml` first. Start the server from the project root, as above: it opens
`./config.yaml`, `./html` and `./static` relative to the working directory.

> The module name (`sandbox/...`) and folder names depend on your `project` and `share` settings. Studio shows
> the exact commands for your project after generating.

## Web UI
```bash
go run ./cmd/generator studio --port 8080
```
Open <http://localhost:8080> for **yaml-gen Studio**: pick a framework, toggle features (missing requirements
get a one-click fix), edit models in a table, see validation live, preview the generated files and download a `.zip`.
The `m.yaml` you are building stays visible next to the forms, and you can edit it there too.

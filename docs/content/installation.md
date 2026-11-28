---
title: Installation
description: Install yaml-gen from a release archive or build it from source.
---

# Installation

## Requirements

| Requirement | Needed for |
|---|---|
| **Go 1.26+** | Building yaml-gen from source and building the project it generates |
| [`sqlc`](https://docs.sqlc.dev/en/stable/overview/install.html) | The database layer. Optional: use `--post-gen=false` to skip it |
| `goimports` | Optional. Extra import fixing; a built-in fixer is used when it is missing |
| PostgreSQL | Running the generated service (not needed to generate it) |

## Option 1: release archive

Download the archive for your platform from the
[Releases](https://github.com/mrmhthegreat/yaml-gen/releases) page (Linux, macOS and Windows; amd64 and arm64).
Each archive contains:

```text
yaml-gen             the generator
yaml-gen-server      the Studio web UI
templates/           the template tree the generator reads at runtime
web/                 Studio assets
m.yaml               a fully commented example configuration
LICENSE  README.md
```

!!! important "Keep `templates/` next to the binary"
    The generator reads templates from disk. Run it from the unpacked folder, or pass
    `--templates /path/to/templates`.

## Option 2: build from source

```bash
git clone https://github.com/mrmhthegreat/yaml-gen.git
cd yaml-gen
go build -o bin/yaml-gen ./cmd/generator
go build -o bin/yaml-gen-server ./cmd/server
```

## Verify the install

```bash
bin/yaml-gen --config m.yaml --list-modules   # prints every config module
bin/yaml-gen --config m.yaml --validate-only  # ✅ config valid: 0 hard errors
```

## Next step

Continue with the [Quickstart](../quickstart/).

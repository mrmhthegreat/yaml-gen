---
title: Troubleshooting
description: Fixes for the most common problems.
---

# Troubleshooting

## `read templates/…: no such file or directory`
The generator reads the `templates/` folder at runtime. Run it from the repository or unpacked release folder, or
pass `--templates /path/to/templates`.

## `sqlc not installed`
Install [sqlc](https://docs.sqlc.dev/en/stable/overview/install.html), or generate with `--post-gen=false` and run
`sqlc generate` yourself. You can re-run just that step later:

```bash
yaml-gen --sqlc-only --output generated
```

## Import errors after generating
Run the formatter and import fixer again, then resolve modules:

```bash
yaml-gen --format-only --output generated
cd generated/backend && go mod tidy
```

With the `share:` section enabled, run `go mod tidy` in `shared/` first and point `backend` at it:

```bash
cd generated/shared  && go mod tidy
cd ../backend        && go mod edit -require=<module>/shared@v0.0.0 -replace=<module>/shared=../shared && go mod tidy
```

## “model … not found” / user model errors
`project.user_model_name` must equal the `name` of a model under `models:`.

## A validation error I do not understand
Search for its `code=` on the [Validation](../validation/) page, check the
[dependency matrix](../dependency-matrix/), or limit output with `--module <name>`.

## Still stuck?
[Open an issue](https://github.com/mrmhthegreat/yaml-gen/issues/new/choose) with your `m.yaml` (without secrets),
the command you ran and the full output.

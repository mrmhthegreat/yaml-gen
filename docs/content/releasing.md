---
title: Releases & CI
description: How CI, security scanning and releases work.
---

# Releases & CI

For maintainers. Everything below is configured in `.github/` and runs automatically.

## Continuous integration (`ci.yml`)
- **Test** on Linux and macOS with the race detector.
- **Lint** with `golangci-lint` (`.golangci.yml`) and a `gofmt` check.
- **Generate + build** for `fiber`, `gin` and `chi`: generates a project from `m.yaml`, resolves modules and runs
  `go build` and `go vet` on it.

## Security (`security.yml`)
- `govulncheck` for known vulnerabilities in reachable code.
- CodeQL static analysis (results appear under *Security → Code scanning*).
- Dependency review blocks pull requests that add high-severity vulnerable dependencies.
- Runs weekly as well as on every change. Dependabot opens grouped weekly PRs for Go modules and Actions.

## Releases (`release.yml`) — fully automatic
Every push to `main` runs `scripts/next-version.sh`, which reads the Conventional Commits since the last `v*` tag:

| Commits since last release | Result |
|---|---|
| `feat:` | minor bump (`v0.1.0` → `v0.2.0`) |
| `fix:` / `perf:` | patch bump (`v0.1.0` → `v0.1.1`) |
| `feat!:` or `BREAKING CHANGE:` | major bump (minor while still `0.x`) |
| only `docs:`, `chore:`, `ci:`, `test:`, `refactor:` | no release |

If there is a new version, the workflow tags it and **GoReleaser** builds Linux/macOS/Windows archives
(amd64 + arm64) with `yaml-gen`, `yaml-gen-server`, `templates/`, `web/`, `m.yaml` and checksums, then publishes the
GitHub Release with notes grouped into Features / Fixes. There is no Release PR and no manual step.
The first `feat:` commit produces `v0.1.0`. To skip a release, use a non-release type such as `chore:`.

## Docs site (`pages.yml`)
Publishes the `docs/` folder to GitHub Pages on every push to `main`.
One-time setup: *Settings → Pages → Source: GitHub Actions*.

## One-time repository setup
- Replace the `mrmhthegreat` placeholder (GitHub owner) and the example e-mail addresses everywhere:
  ```bash
  grep -rl mrmhthegreat . --exclude-dir=.git | xargs sed -i 's/mrmhthegreat/YOUR-GITHUB-NAME/g'
  ```
  On macOS use `sed -i ''`. Also set a real address in `SECURITY.md` and `CODE_OF_CONDUCT.md`, and create
  the `@YOUR-GITHUB-NAME/maintainers` team (or put your username) in `.github/CODEOWNERS`.
  Note: the Go module path in `go.mod` (`github.com/mrmhthegreat/yaml-gen`) is covered by the same command.
- Enable *Settings → Code security*: Dependabot alerts, private vulnerability reporting, code scanning.
- Branch protection on `main`: require the CI jobs and Security jobs to pass.
- Give workflows write access: *Settings → Actions → General → Workflow permissions → Read and write*
  (the release job pushes the tag). If you protect tags, allow `github-actions[bot]` to create `v*` tags.

---
title: Contributing
description: From clone to pull request.
---

# Contributing

Thanks for helping improve yaml-gen! The full guide is
[CONTRIBUTING.md](https://github.com/mrmhthegreat/yaml-gen/blob/main/CONTRIBUTING.md); this is the short version.

## Set up

```bash
git clone https://github.com/mrmhthegreat/yaml-gen.git && cd yaml-gen
make test
```

## Workflow

1. Open an issue first for anything bigger than a small fix.
2. Branch: `git checkout -b feat/short-description`.
3. Make the change **with tests**.
4. Run `make test`, `gofmt -l .` (must print nothing) and `golangci-lint run`.
5. Open a pull request.

## Verify template changes

```bash
for fw in fiber gin chi; do
  sed -E "0,/^  framework: .*/s//  framework: $fw/" m.yaml > /tmp/$fw.yaml
  go run ./cmd/generator --config /tmp/$fw.yaml --generate --output /tmp/out-$fw
done
```

## Commit messages

Releases are automatic and driven by [Conventional Commits](https://www.conventionalcommits.org):

| Prefix | Effect |
|---|---|
| `feat:` | minor release |
| `fix:`, `perf:` | patch release |
| `feat!:` or `BREAKING CHANGE:` | major release |
| `docs:`, `chore:`, `test:`, `ci:`, `refactor:` | no release |

## Build the docs locally

```bash
pip install markdown pygments jinja2
python scripts/build-docs.py --serve        # http://localhost:8000
```

## Code of conduct and license

Contributions are MIT-licensed and governed by the
[Code of Conduct](https://github.com/mrmhthegreat/yaml-gen/blob/main/CODE_OF_CONDUCT.md). Report vulnerabilities
privately as described in the [Security policy](https://github.com/mrmhthegreat/yaml-gen/blob/main/SECURITY.md).

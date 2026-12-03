# Studio wizard end-to-end test

Drives the real web UI (`web/index.html`) in jsdom against a running `yaml-gen-server` + generator:
start → project → features → models → review → generate → download, plus draft resume and bad input.

```bash
go build -o /tmp/yg ./cmd/generator && go build -o /tmp/ys ./cmd/server
/tmp/ys --port 8099 --generator-bin /tmp/yg &      # run from the repo root
cd tests/wizard_e2e && npm install && BASE=http://localhost:8099 npm test
```

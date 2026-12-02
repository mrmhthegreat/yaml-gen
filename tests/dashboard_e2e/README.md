# Dashboard end-to-end test

Generates the example project, renders the Post pages through Go's `html/template`, and exercises them in
jsdom with Alpine against a mock API (list, search, sort, delete, create, edit, show, 401 handling).

```bash
go run ./cmd/generator --config m.yaml --generate --post-gen=false --output /tmp/out
go run ./tests/dashboard_e2e/render /tmp/out/html/templates /tmp/pages
cd tests/dashboard_e2e && npm install && CRUD_JS=/tmp/out/static/js/crud.js PAGES=/tmp/pages npm test
```
The test assumes the example `m.yaml` `Post` model; update it if you change that model's fields.

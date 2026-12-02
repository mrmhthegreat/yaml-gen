---
title: Models & fields
description: Describe tables, relations, DTOs and listing behaviour.
---

# Models & fields

Models are the heart of `m.yaml`. Each entry under `models:` becomes a table, SQL queries, DTOs, response structs
and (optionally) REST controllers and dashboard pages.

```yaml
models:
  - name: Post
    table_name: posts
    timestamps: true
    soft_delete: true
    pagination: true
    filters: [status, author_id, search]
    sort_by: [created_at, title]
    search_fields: [title, body]
    default_sort_field: created_at
    default_sort_order: desc
    fields:
      - { name: ID,    type: int64,  primary: true, auto_increment: true, json: id }
      - { name: Title, type: string, not_null: true, index: true, json: title, validate: "required,min=3,max=200" }
      - { name: Body,  type: "*string", sql_type: text, json: body }
      - name: Status
        type: enum
        enum: { name: PostStatus, values: [draft, published, archived], default: draft }
```

## Model options

| Key | Purpose |
|---|---|
| `name`, `table_name` | Go type name and SQL table |
| `timestamps` | Adds `created_at` / `updated_at` |
| `soft_delete` | `true`, or a map (`include_hard_delete`, `include_restore`) |
| `pagination` | Paginated list endpoints |
| `filters` | Columns that can be filtered on; `search` enables text search |
| `sort_by`, `default_sort_field`, `default_sort_order` | Allowed sort columns and the default |
| `search_fields` | Columns searched by the `search` filter |
| `file_upload_defaults` | Defaults for upload fields (path, max size, allowed types) |
| `relations` | `has_many` and other relations to other models |
| `dtos` | Request shapes; see below |

## Field options

| Key | Purpose |
|---|---|
| `name`, `type` | Go field name and type. Prefix `*` for nullable, `[]` for lists |
| `sql_type` | Override the SQL type (`uuid`, `text`, `varchar(20)` …) |
| `primary`, `auto_increment` | Primary key settings |
| `unique`, `not_null`, `index` | Column constraints |
| `default` | Default value |
| `json` | JSON name. Use `"-"` to never expose a field (e.g. passwords) |
| `validate` | [go-playground/validator](https://github.com/go-playground/validator) tag |
| `storage: embedded`, `prefix` | Flatten a struct into prefixed columns |

!!! warning "Never expose secrets"
    Give password hashes and tokens `json: "-"`. The example config does this for `Password`.

## Relations

```yaml
relations:
  - name: Posts
    type: has_many
    model: Post
    foreign_key: AuthorID     # column on the TARGET table
    # on_delete: CASCADE      # SET NULL | RESTRICT | NO ACTION | CASCADE
```

## DTOs

DTOs describe request bodies. Pick fields from the model and add request-only fields:

```yaml
dtos:
  - name: RegisterUserRequest
    type: create
    enabled: true
    fields: [Username, Email, Password, Fullname]
    custom_fields:
      - { name: ConfirmPassword, type: string, json: confirm_password, validate: "required,eqfield=Password" }
```

## The user model

The model named by `project.user_model_name` is special: it owns its own record and receives the fields your
enabled authentication features need (`Email`, `Username`, `Password`, `Verified`, `AuthProvider`, …) automatically.
If the name does not match a model, generation stops with an error.

See the full, commented examples in the bundled `m.yaml` (section 6) or in the
[Configuration reference](../../reference/).

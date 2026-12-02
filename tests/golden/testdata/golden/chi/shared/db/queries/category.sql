-- name: GetCategory :one
SELECT id, "name", slug, color, "order", is_active, post_count, created_at, updated_at, deleted_at FROM categories
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL;

-- name: GetCategoryByIDs :many
SELECT id, "name", slug, color, "order", is_active, post_count, created_at, updated_at, deleted_at FROM categories
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL;

-- name: ListCategory :many
SELECT id, "name", slug, color, "order", is_active, post_count, created_at, updated_at, deleted_at FROM categories
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('id')::bigint IS NULL OR id = sqlc.narg('id')::bigint)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'name' AND sqlc.arg('sort_dir')::text = 'asc'  THEN "name" END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'name' AND sqlc.arg('sort_dir')::text = 'desc' THEN "name" END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'order' AND sqlc.arg('sort_dir')::text = 'asc'  THEN "order" END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'order' AND sqlc.arg('sort_dir')::text = 'desc' THEN "order" END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- Default order (created_at DESC, id DESC): index-backed, no dynamic CASE sort. Call this when the request has no sort_by.
-- name: ListCategoryLatest :many
SELECT id, "name", slug, color, "order", is_active, post_count, created_at, updated_at, deleted_at FROM categories
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('id')::bigint IS NULL OR id = sqlc.narg('id')::bigint)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;


-- name: CreateCategory :one
INSERT INTO categories ("name", slug, color, "order", is_active, post_count)
VALUES (sqlc.arg('name'), sqlc.arg('slug'), sqlc.arg('color'), sqlc.arg('order'), sqlc.arg('is_active'), sqlc.arg('post_count'))
RETURNING id, "name", slug, color, "order", is_active, post_count, created_at, updated_at, deleted_at;
-- name: UpdateCategory :one
UPDATE categories SET
	"name" = sqlc.arg('name'),
	slug = sqlc.arg('slug'),
	color = sqlc.arg('color'),
	"order" = sqlc.arg('order'),
	is_active = sqlc.arg('is_active'),
	post_count = sqlc.arg('post_count')
	, updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL
RETURNING id, "name", slug, color, "order", is_active, post_count, created_at, updated_at, deleted_at;
-- name: DeleteCategory :execrows
UPDATE categories SET deleted_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL;

-- name: DeleteMultipleCategory :execrows
UPDATE categories SET deleted_at = now()
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL;

-- name: RestoreCategory :execrows
UPDATE categories SET deleted_at = NULL
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NOT NULL;

-- name: HardDeleteCategory :execrows
DELETE FROM categories WHERE id = sqlc.arg('id')::bigint;

-- name: HardDeleteMultipleCategory :execrows
DELETE FROM categories WHERE id = ANY(sqlc.arg('ids')::bigint[]);

-- name: CountCategory :one
SELECT count(*) FROM categories
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('id')::bigint IS NULL OR id = sqlc.narg('id')::bigint)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz);

-- name: GetTag :one
SELECT id, "name", slug, created_at, updated_at FROM tags
WHERE id = sqlc.arg('id')::bigint;

-- name: GetTagByIDs :many
SELECT id, "name", slug, created_at, updated_at FROM tags
WHERE id = ANY(sqlc.arg('ids')::bigint[]);

-- name: ListTag :many
SELECT id, "name", slug, created_at, updated_at FROM tags
WHERE true
  AND (sqlc.narg('name')::text IS NULL OR "name" = sqlc.narg('name')::text)
  AND (sqlc.narg('slug')::text IS NULL OR slug = sqlc.narg('slug')::text)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'name' AND sqlc.arg('sort_dir')::text = 'asc'  THEN "name" END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'name' AND sqlc.arg('sort_dir')::text = 'desc' THEN "name" END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'slug' AND sqlc.arg('sort_dir')::text = 'asc'  THEN slug END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'slug' AND sqlc.arg('sort_dir')::text = 'desc' THEN slug END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- Default order (created_at DESC, id DESC): index-backed, no dynamic CASE sort. Call this when the request has no sort_by.
-- name: ListTagLatest :many
SELECT id, "name", slug, created_at, updated_at FROM tags
WHERE true
  AND (sqlc.narg('name')::text IS NULL OR "name" = sqlc.narg('name')::text)
  AND (sqlc.narg('slug')::text IS NULL OR slug = sqlc.narg('slug')::text)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;


-- name: CreateTag :one
INSERT INTO tags ("name", slug)
VALUES (sqlc.arg('name'), sqlc.arg('slug'))
RETURNING id, "name", slug, created_at, updated_at;
-- name: UpdateTag :one
UPDATE tags SET
	"name" = sqlc.arg('name'),
	slug = sqlc.arg('slug')
	, updated_at = now()
WHERE id = sqlc.arg('id')::bigint
RETURNING id, "name", slug, created_at, updated_at;
-- name: DeleteTag :execrows
DELETE FROM tags WHERE id = sqlc.arg('id')::bigint;

-- name: DeleteMultipleTag :execrows
DELETE FROM tags WHERE id = ANY(sqlc.arg('ids')::bigint[]);

-- name: HardDeleteTag :execrows
DELETE FROM tags WHERE id = sqlc.arg('id')::bigint;

-- name: HardDeleteMultipleTag :execrows
DELETE FROM tags WHERE id = ANY(sqlc.arg('ids')::bigint[]);

-- name: CountTag :one
SELECT count(*) FROM tags
WHERE true
  AND (sqlc.narg('name')::text IS NULL OR "name" = sqlc.narg('name')::text)
  AND (sqlc.narg('slug')::text IS NULL OR slug = sqlc.narg('slug')::text)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz);

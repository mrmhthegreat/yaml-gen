-- name: GetComment :one
SELECT id, post_id, user_id, parent_id, content, status, like_count, mention_ids, created_at, updated_at, deleted_at FROM comments
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- name: GetCommentByIDs :many
SELECT id, post_id, user_id, parent_id, content, status, like_count, mention_ids, created_at, updated_at, deleted_at FROM comments
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL;

-- name: ListComment :many
SELECT id, post_id, user_id, parent_id, content, status, like_count, mention_ids, created_at, updated_at, deleted_at FROM comments
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('post_id')::bigint IS NULL OR post_id = sqlc.narg('post_id')::bigint)
  AND (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('parent_id')::bigint IS NULL OR parent_id = sqlc.narg('parent_id')::bigint)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- Default order (created_at DESC, id DESC): index-backed, no dynamic CASE sort. Call this when the request has no sort_by.
-- name: ListCommentLatest :many
SELECT id, post_id, user_id, parent_id, content, status, like_count, mention_ids, created_at, updated_at, deleted_at FROM comments
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('post_id')::bigint IS NULL OR post_id = sqlc.narg('post_id')::bigint)
  AND (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('parent_id')::bigint IS NULL OR parent_id = sqlc.narg('parent_id')::bigint)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- Detail: id, post_id, user_id, content, created_at, updated_at, deleted_at
-- name: GetCommentDetail :one
SELECT id,
       post_id,
       user_id,
       content,
       created_at,
       updated_at,
       deleted_at
FROM comments t
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- Summary: id, content
-- name: ListCommentSummary :many
SELECT id,
       content
FROM comments t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('post_id')::bigint IS NULL OR post_id = sqlc.narg('post_id')::bigint)
  AND (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('parent_id')::bigint IS NULL OR parent_id = sqlc.narg('parent_id')::bigint)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListCommentSummaryLatest :many
SELECT id,
       content
FROM comments t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('post_id')::bigint IS NULL OR post_id = sqlc.narg('post_id')::bigint)
  AND (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('parent_id')::bigint IS NULL OR parent_id = sqlc.narg('parent_id')::bigint)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;


-- name: CreateComment :one
INSERT INTO comments (post_id, user_id, parent_id, content, status, like_count, mention_ids)
VALUES (sqlc.arg('post_id'), sqlc.arg('user_id'), sqlc.arg('parent_id'), sqlc.arg('content'), sqlc.arg('status'), sqlc.arg('like_count'), sqlc.arg('mention_ids'))
RETURNING id, post_id, user_id, parent_id, content, status, like_count, mention_ids, created_at, updated_at, deleted_at;
-- name: UpdateComment :one
UPDATE comments SET
	post_id = sqlc.arg('post_id'),
	user_id = sqlc.arg('user_id'),
	parent_id = sqlc.arg('parent_id'),
	content = sqlc.arg('content'),
	status = sqlc.arg('status'),
	like_count = sqlc.arg('like_count'),
	mention_ids = sqlc.arg('mention_ids')
	, updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid)
RETURNING id, post_id, user_id, parent_id, content, status, like_count, mention_ids, created_at, updated_at, deleted_at;
-- name: DeleteComment :execrows
UPDATE comments SET deleted_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- name: DeleteMultipleComment :execrows
UPDATE comments SET deleted_at = now()
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- name: RestoreComment :execrows
UPDATE comments SET deleted_at = NULL
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NOT NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- name: HardDeleteComment :execrows
DELETE FROM comments WHERE id = sqlc.arg('id')::bigint AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- name: HardDeleteMultipleComment :execrows
DELETE FROM comments WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid);

-- name: CountComment :one
SELECT count(*) FROM comments
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR user_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('post_id')::bigint IS NULL OR post_id = sqlc.narg('post_id')::bigint)
  AND (sqlc.narg('user_id')::text IS NULL OR user_id = sqlc.narg('user_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('parent_id')::bigint IS NULL OR parent_id = sqlc.narg('parent_id')::bigint)
  AND (sqlc.narg('created_from')::timestamptz IS NULL OR created_at >= sqlc.narg('created_from')::timestamptz)
  AND (sqlc.narg('created_to')::timestamptz IS NULL OR created_at <= sqlc.narg('created_to')::timestamptz);

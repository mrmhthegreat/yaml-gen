-- name: GetPost :one
SELECT id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at FROM posts
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- name: GetPostByIDs :many
SELECT id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at FROM posts
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL;

-- name: ListPost :many
SELECT id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at FROM posts
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN published_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN published_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN view_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN view_count END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- Default order (created_at DESC, id DESC): index-backed, no dynamic CASE sort. Call this when the request has no sort_by.
-- name: ListPostLatest :many
SELECT id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at FROM posts
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- ForCreateWithAuthor: id, title, slug, author_id, created_at, updated_at, deleted_at, author
-- name: GetPostForCreateWithAuthor :one
SELECT id,
       title,
       slug,
       author_id,
       created_at,
       updated_at,
       deleted_at,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.avatar, COALESCE((SELECT json_agg(x) FROM (SELECT r1.id, r1.title FROM posts r1 WHERE r1.author_id = r0.id AND r1.deleted_at IS NULL ORDER BY r1.created_at DESC LIMIT 5) x), '[]'::json)::json AS posts FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author
FROM posts t
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- DetailWithAuthorWithCategory: id, title, slug, content, author_id, category_id, status, published_at, created_at, updated_at, deleted_at, author, category
-- name: GetPostDetailWithAuthorWithCategory :one
SELECT id,
       title,
       slug,
       content,
       author_id,
       category_id,
       status,
       published_at,
       created_at,
       updated_at,
       deleted_at,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.fullname, r0.avatar, COALESCE((SELECT json_agg(x) FROM (SELECT r1.id, r1.title FROM posts r1 WHERE r1.author_id = r0.id AND r1.deleted_at IS NULL ORDER BY r1.created_at DESC LIMIT 5) x), '[]'::json)::json AS posts FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author,
       (SELECT to_json(x) FROM (SELECT r0.id, r0."name", r0.slug FROM categories r0 WHERE r0.id = t.category_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS category
FROM posts t
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- SummaryWithAuthor: id, title, slug, author_id, status, featured, view_count, author
-- name: ListPostSummaryWithAuthor :many
SELECT id,
       title,
       slug,
       author_id,
       status,
       featured,
       view_count,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.avatar FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author
FROM posts t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN published_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN published_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN view_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN view_count END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListPostSummaryWithAuthorLatest :many
SELECT id,
       title,
       slug,
       author_id,
       status,
       featured,
       view_count,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.avatar FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author
FROM posts t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- GetBySlugWithAuthorWithCategoryWithTags: id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, author, category, tags
-- name: GetPostGetBySlugWithAuthorWithCategoryWithTags :one
SELECT id,
       title,
       slug,
       excerpt,
       content,
       featured_image,
       author_id,
       category_id,
       status,
       featured,
       published_at,
       view_count,
       like_count,
       comment_count,
       visibility,
       priority,
       scores,
       flags,
       ratings,
       config,
       location,
       attachments,
       extra,
       meta,
       shipping,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.fullname, r0.avatar, COALESCE((SELECT json_agg(x) FROM (SELECT r1.id, r1.slug FROM posts r1 WHERE r1.author_id = r0.id AND r1.deleted_at IS NULL ORDER BY r1.created_at DESC LIMIT 5) x), '[]'::json)::json AS posts FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author,
       (SELECT to_json(x) FROM (SELECT r0.id, r0."name", r0.slug FROM categories r0 WHERE r0.id = t.category_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS category,
       COALESCE((SELECT json_agg(x) FROM (SELECT r0.id, r0."name", r0.slug FROM tags r0 WHERE r0.id IN (SELECT j.tag_id FROM post_tags j WHERE j.posts_id = t.id) ORDER BY r0."name" ASC LIMIT 10) x), '[]'::json)::json AS tags
FROM posts t
WHERE slug = sqlc.arg('slug')::text AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- GetPublishedPostsWithAuthorWithCategory: id, title, slug, author_id, category_id, published_at, author, category
-- name: ListPostGetPublishedPostsWithAuthorWithCategory :many
SELECT id,
       title,
       slug,
       author_id,
       category_id,
       published_at,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.fullname, r0.avatar FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author,
       (SELECT to_json(x) FROM (SELECT r0.id, r0."name", r0.color, r0.slug FROM categories r0 WHERE r0.id = t.category_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS category
FROM posts t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN published_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN published_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN view_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN view_count END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListPostGetPublishedPostsWithAuthorWithCategoryLatest :many
SELECT id,
       title,
       slug,
       author_id,
       category_id,
       published_at,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.fullname, r0.avatar FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author,
       (SELECT to_json(x) FROM (SELECT r0.id, r0."name", r0.color, r0.slug FROM categories r0 WHERE r0.id = t.category_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS category
FROM posts t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- GetPostsByAuthor: id, category_id, status, view_count
-- name: ListPostGetPostsByAuthor :many
SELECT id,
       category_id,
       status,
       view_count
FROM posts t
WHERE author_id = sqlc.arg('author_id')::uuid AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL) AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid) AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint) AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text) AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text) AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean) AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz) AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz) AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN published_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN published_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN view_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN view_count END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListPostGetPostsByAuthorLatest :many
SELECT id,
       category_id,
       status,
       view_count
FROM posts t
WHERE author_id = sqlc.arg('author_id')::uuid AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL) AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid) AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint) AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text) AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text) AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean) AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz) AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz) AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- GetUserPostsWithAuthorWithCategory: id, title, slug, author_id, category_id, published_at, author, category
-- name: ListPostGetUserPostsWithAuthorWithCategory :many
SELECT id,
       title,
       slug,
       author_id,
       category_id,
       published_at,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.fullname, r0.avatar FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author,
       (SELECT to_json(x) FROM (SELECT r0.id, r0."name", r0.color, r0.slug FROM categories r0 WHERE r0.id = t.category_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS category
FROM posts t
WHERE author_id = sqlc.arg('author_id')::uuid AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL) AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid) AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint) AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text) AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text) AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean) AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz) AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz) AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN published_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'published_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN published_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN view_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'view_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN view_count END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'asc'  THEN like_count END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'like_count' AND sqlc.arg('sort_dir')::text = 'desc' THEN like_count END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListPostGetUserPostsWithAuthorWithCategoryLatest :many
SELECT id,
       title,
       slug,
       author_id,
       category_id,
       published_at,
       (SELECT to_json(x) FROM (SELECT r0.id, r0.username, r0.fullname, r0.avatar FROM users r0 WHERE r0.id = t.author_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS author,
       (SELECT to_json(x) FROM (SELECT r0.id, r0."name", r0.color, r0.slug FROM categories r0 WHERE r0.id = t.category_id AND r0.deleted_at IS NULL LIMIT 1) x)::json AS category
FROM posts t
WHERE author_id = sqlc.arg('author_id')::uuid AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL) AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid) AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint) AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text) AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text) AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean) AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz) AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz) AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;


-- name: CreateDraft :one
INSERT INTO posts (title, content, author_id)
VALUES (sqlc.arg('title'), sqlc.arg('content'), sqlc.arg('author_id'))
RETURNING id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at;


-- name: CreatePost :one
INSERT INTO posts (title, content, featured_image, status, author_id)
VALUES (sqlc.arg('title'), sqlc.arg('content'), sqlc.narg('featured_image'), sqlc.arg('status'), sqlc.arg('author_id'))
RETURNING id;


-- name: CreatePostWithURL :one
INSERT INTO posts (title, content, featured_image, status, author_id)
VALUES (sqlc.arg('title'), sqlc.arg('content'), sqlc.arg('featured_image'), sqlc.arg('status'), sqlc.arg('author_id'))
RETURNING id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at;


-- name: UpdateContent :one
UPDATE posts SET
	title = COALESCE(sqlc.narg('title'), title),
	content = COALESCE(sqlc.narg('content'), content),
	updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
RETURNING id, title, slug, status, created_at, updated_at, deleted_at;


-- name: UpdateFeaturedImage :one
UPDATE posts SET
	featured_image = COALESCE(sqlc.narg('featured_image'), featured_image),
	updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
RETURNING id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at;


-- name: PublishPost :one
UPDATE posts SET
	status = COALESCE(sqlc.narg('status'), status),
	updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
RETURNING id, title, slug, excerpt, content, featured_image, author_id, category_id, status, featured, published_at, view_count, like_count, comment_count, visibility, priority, scores, flags, ratings, config, location, attachments, extra, meta, shipping, created_at, updated_at, deleted_at;


-- name: DeletePost :execrows
UPDATE posts SET deleted_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- name: DeleteMultiplePost :execrows
UPDATE posts SET deleted_at = now()
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- name: RestorePost :execrows
UPDATE posts SET deleted_at = NULL
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NOT NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- name: HardDeletePost :execrows
DELETE FROM posts WHERE id = sqlc.arg('id')::bigint AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- name: HardDeleteMultiplePost :execrows
DELETE FROM posts WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid);

-- name: CountPost :one
SELECT count(*) FROM posts
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR author_id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('category_id')::bigint IS NULL OR category_id = sqlc.narg('category_id')::bigint)
  AND (sqlc.narg('visibility')::text IS NULL OR visibility::text = sqlc.narg('visibility')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority::text = sqlc.narg('priority')::text)
  AND (sqlc.narg('featured')::boolean IS NULL OR featured = sqlc.narg('featured')::boolean)
  AND (sqlc.narg('published_at_from')::timestamptz IS NULL OR published_at >= sqlc.narg('published_at_from')::timestamptz)
  AND (sqlc.narg('published_at_to')::timestamptz IS NULL OR published_at <= sqlc.narg('published_at_to')::timestamptz)
  AND (sqlc.narg('search')::text IS NULL OR (title::text ILIKE '%' || sqlc.narg('search')::text || '%' OR excerpt::text ILIKE '%' || sqlc.narg('search')::text || '%' OR content::text ILIKE '%' || sqlc.narg('search')::text || '%'));

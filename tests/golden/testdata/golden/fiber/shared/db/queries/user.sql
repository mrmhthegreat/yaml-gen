-- name: GetUser :one
SELECT id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at FROM users
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- name: GetUserByIDs :many
SELECT id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at FROM users
WHERE id = ANY(sqlc.arg('ids')::uuid[]) AND deleted_at IS NULL;

-- name: ListUser :many
SELECT id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at FROM users
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'fullname' AND sqlc.arg('sort_dir')::text = 'asc'  THEN fullname END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'fullname' AND sqlc.arg('sort_dir')::text = 'desc' THEN fullname END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'email' AND sqlc.arg('sort_dir')::text = 'asc'  THEN email END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'email' AND sqlc.arg('sort_dir')::text = 'desc' THEN email END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'username' AND sqlc.arg('sort_dir')::text = 'asc'  THEN username END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'username' AND sqlc.arg('sort_dir')::text = 'desc' THEN username END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- Default order (created_at DESC, id DESC): index-backed, no dynamic CASE sort. Call this when the request has no sort_by.
-- name: ListUserLatest :many
SELECT id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at FROM users
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- ForCreateWithPosts: id, email, fullname, created_at, updated_at, deleted_at, posts
-- name: GetUserForCreateWithPosts :one
SELECT id,
       email,
       fullname,
       created_at,
       updated_at,
       deleted_at,
       COALESCE((SELECT json_agg(x) FROM (SELECT r0.id, r0.title, (SELECT to_json(x) FROM (SELECT r1.id, r1.username FROM users r1 WHERE r1.id = r0.author_id AND r1.deleted_at IS NULL LIMIT 1) x)::json AS author FROM posts r0 WHERE r0.author_id = t.id AND r0.deleted_at IS NULL ORDER BY r0.created_at DESC LIMIT 5) x), '[]'::json)::json AS posts
FROM users t
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- DetailWithPosts: id, email, created_at, updated_at, deleted_at, posts
-- name: GetUserDetailWithPosts :one
SELECT id,
       email,
       created_at,
       updated_at,
       deleted_at,
       COALESCE((SELECT json_agg(x) FROM (SELECT r0.id, r0.title FROM posts r0 WHERE r0.author_id = t.id AND r0.deleted_at IS NULL ORDER BY r0.created_at DESC LIMIT 5) x), '[]'::json)::json AS posts
FROM users t
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- Summary: id, username, email, fullname, bio, avatar, verified, is_active, post_count, follower_count, role, home, phone, auth_provider, facebook_id, google_id, fcm_token
-- name: ListUserSummary :many
SELECT id,
       username,
       email,
       fullname,
       bio,
       avatar,
       verified,
       is_active,
       post_count,
       follower_count,
       "role",
       home,
       phone,
       auth_provider,
       facebook_id,
       google_id,
       fcm_token
FROM users t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'fullname' AND sqlc.arg('sort_dir')::text = 'asc'  THEN fullname END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'fullname' AND sqlc.arg('sort_dir')::text = 'desc' THEN fullname END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'email' AND sqlc.arg('sort_dir')::text = 'asc'  THEN email END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'email' AND sqlc.arg('sort_dir')::text = 'desc' THEN email END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'username' AND sqlc.arg('sort_dir')::text = 'asc'  THEN username END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'username' AND sqlc.arg('sort_dir')::text = 'desc' THEN username END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListUserSummaryLatest :many
SELECT id,
       username,
       email,
       fullname,
       bio,
       avatar,
       verified,
       is_active,
       post_count,
       follower_count,
       "role",
       home,
       phone,
       auth_provider,
       facebook_id,
       google_id,
       fcm_token
FROM users t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- GetByEmailWithPosts: id, username, email, fullname, bio, avatar, verified, is_active, post_count, follower_count, role, home, phone, auth_provider, facebook_id, google_id, fcm_token, posts
-- name: GetUserGetByEmailWithPosts :one
SELECT id,
       username,
       email,
       fullname,
       bio,
       avatar,
       verified,
       is_active,
       post_count,
       follower_count,
       "role",
       home,
       phone,
       auth_provider,
       facebook_id,
       google_id,
       fcm_token,
       COALESCE((SELECT json_agg(x) FROM (SELECT r0.id, r0.title FROM posts r0 WHERE r0.author_id = t.id AND r0.deleted_at IS NULL ORDER BY r0.created_at DESC LIMIT 5) x), '[]'::json)::json AS posts
FROM users t
WHERE email = sqlc.arg('email')::text AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- GetByUsername: id, username, email, fullname, bio, avatar, verified, is_active, post_count, follower_count, role, home, phone, auth_provider, facebook_id, google_id, fcm_token
-- name: GetUserGetByUsername :one
SELECT id,
       username,
       email,
       fullname,
       bio,
       avatar,
       verified,
       is_active,
       post_count,
       follower_count,
       "role",
       home,
       phone,
       auth_provider,
       facebook_id,
       google_id,
       fcm_token
FROM users t
WHERE username = sqlc.arg('username')::text AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- GetActiveAuthors: id, email, verified
-- name: ListUserGetActiveAuthors :many
SELECT id,
       email,
       verified
FROM users t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'created_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN created_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'asc'  THEN updated_at END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'updated_at' AND sqlc.arg('sort_dir')::text = 'desc' THEN updated_at END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'fullname' AND sqlc.arg('sort_dir')::text = 'asc'  THEN fullname END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'fullname' AND sqlc.arg('sort_dir')::text = 'desc' THEN fullname END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'email' AND sqlc.arg('sort_dir')::text = 'asc'  THEN email END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'email' AND sqlc.arg('sort_dir')::text = 'desc' THEN email END DESC,
  CASE WHEN sqlc.arg('sort_by')::text = 'username' AND sqlc.arg('sort_dir')::text = 'asc'  THEN username END ASC,
  CASE WHEN sqlc.arg('sort_by')::text = 'username' AND sqlc.arg('sort_dir')::text = 'desc' THEN username END DESC,
  id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ListUserGetActiveAuthorsLatest :many
SELECT id,
       email,
       verified
FROM users t
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.narg('lim')::integer OFFSET sqlc.arg('off')::integer;


-- name: RegisterUser :one
INSERT INTO users (username, email, password, fullname)
VALUES (sqlc.arg('username'), sqlc.arg('email'), sqlc.arg('password'), sqlc.arg('fullname'))
RETURNING id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at;


-- name: CreateUserByAdmin :one
INSERT INTO users (username, email, password, fullname, avatar, bio)
VALUES (sqlc.arg('username'), sqlc.arg('email'), sqlc.arg('password'), sqlc.arg('fullname'), COALESCE(sqlc.narg('avatar')::TEXT, 'https://api.dicebear.com/7.x/avataaars/svg'), sqlc.arg('bio'))
RETURNING id;


-- name: UpdateProfile :one
UPDATE users SET
	fullname = COALESCE(sqlc.narg('fullname'), fullname),
	avatar = COALESCE(sqlc.narg('avatar'), avatar),
	bio = COALESCE(sqlc.narg('bio'), bio),
	updated_at = now()
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
RETURNING id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at;


-- name: UpdateAvatar :one
UPDATE users SET
	avatar = COALESCE(sqlc.narg('avatar'), avatar),
	updated_at = now()
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
RETURNING id, username, email, password, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at;


-- name: AdminUpdateUser :one
UPDATE users SET
	username = COALESCE(sqlc.narg('username'), username),
	email = COALESCE(sqlc.narg('email'), email),
	fullname = COALESCE(sqlc.narg('fullname'), fullname),
	bio = COALESCE(sqlc.narg('bio'), bio),
	updated_at = now()
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
RETURNING id, username, email, fullname, bio, avatar, verified, is_active, post_count, follower_count, "role", home, phone, auth_provider, facebook_id, google_id, fcm_token, created_at, updated_at, deleted_at;


-- name: DeleteUser :execrows
UPDATE users SET deleted_at = now()
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- name: DeleteMultipleUser :execrows
UPDATE users SET deleted_at = now()
WHERE id = ANY(sqlc.arg('ids')::uuid[]) AND deleted_at IS NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- name: RestoreUser :execrows
UPDATE users SET deleted_at = NULL
WHERE id = sqlc.arg('id')::uuid AND deleted_at IS NOT NULL AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- name: HardDeleteUser :execrows
DELETE FROM users WHERE id = sqlc.arg('id')::uuid AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- name: HardDeleteMultipleUser :execrows
DELETE FROM users WHERE id = ANY(sqlc.arg('ids')::uuid[]) AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid);

-- name: CountUser :one
SELECT count(*) FROM users
WHERE true
  AND (sqlc.arg('include_deleted')::boolean OR deleted_at IS NULL)
  AND (sqlc.narg('owner_id')::uuid IS NULL OR id = sqlc.narg('owner_id')::uuid)
  AND (sqlc.narg('email')::text IS NULL OR LOWER(email) = LOWER(sqlc.narg('email')::text))
  AND (sqlc.narg('username')::text IS NULL OR username = sqlc.narg('username')::text)
  AND (sqlc.narg('role')::text IS NULL OR "role"::text = sqlc.narg('role')::text)
  AND (sqlc.narg('verified')::boolean IS NULL OR verified = sqlc.narg('verified')::boolean)
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR email::text ILIKE '%' || sqlc.narg('search')::text || '%'));

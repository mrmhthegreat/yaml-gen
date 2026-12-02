-- ── Hot path: ONE round trip decides a permission (was 4 sequential GORM queries) ──
-- No row            -> the permission key does not exist  -> deny
-- override_state    -> -1 none/expired, 0 deny, 1 allow    (a valid override always wins)
-- role_exists       -> false -> deny
-- role_state        -> -1 no row in role_permissions (fall back to permissions.yaml role_defaults), 0 deny, 1 allow
-- name: RbacGetPermissionDecision :one
SELECT
    p.id AS permission_id,
    COALESCE((
        SELECT CASE WHEN o.allow THEN 1 ELSE 0 END
        FROM user_permission_overrides o
        WHERE o.user_id = sqlc.arg('user_id')::uuid AND o.permission_id = p.id
          AND (o.expires_at IS NULL OR o.expires_at > now())
    ), -1)::int AS override_state,
    EXISTS (SELECT 1 FROM roles r WHERE r.name = sqlc.arg('role_name')::text) AS role_exists,
    COALESCE((
        SELECT CASE WHEN rp.allow THEN 1 ELSE 0 END
        FROM role_permissions rp JOIN roles r ON r.id = rp.role_id
        WHERE r.name = sqlc.arg('role_name')::text AND rp.permission_id = p.id
    ), -1)::int AS role_state
FROM permissions p
WHERE p."key" = sqlc.arg('permission_key')::text;

-- The role is a column of the user model (rbac.model_field).
-- name: RbacGetUserRole :one
SELECT COALESCE("role"::text, '')::text AS role_name
FROM users WHERE id = sqlc.arg('user_id')::uuid;

-- ── Permissions ──
-- name: RbacListPermissions :many
SELECT * FROM permissions ORDER BY category, "key";

-- name: RbacGetPermissionByKey :one
SELECT * FROM permissions WHERE "key" = sqlc.arg('permission_key')::text;

-- Fetch multiple permissions by key (used by bulk update endpoints).
-- name: RbacGetPermissionsByKeys :many
SELECT * FROM permissions WHERE "key" = ANY(sqlc.arg('permission_keys')::text[]) ORDER BY "key";

-- Idempotent seed: existing rows are left as they are (same as FirstOrCreate); RETURNING id works either way.
-- name: RbacUpsertPermission :one
INSERT INTO permissions ("key", display_name, description, category)
VALUES (sqlc.arg('permission_key')::text, sqlc.arg('display_name')::text, sqlc.arg('description')::text, sqlc.arg('category')::text)
ON CONFLICT ("key") DO UPDATE SET "key" = EXCLUDED."key"
RETURNING id;

-- ── Roles ──
-- name: RbacListRoles :many
SELECT * FROM roles ORDER BY name;

-- name: RbacGetRole :one
SELECT * FROM roles WHERE id = sqlc.arg('id')::bigint;

-- name: RbacGetRoleByName :one
SELECT * FROM roles WHERE name = sqlc.arg('name')::text;

-- name: RbacCreateRole :one
INSERT INTO roles (name, display_name, is_system)
VALUES (sqlc.arg('name')::text, sqlc.arg('display_name')::text, sqlc.arg('is_system')::boolean)
RETURNING *;

-- name: RbacUpsertRole :one
INSERT INTO roles (name, display_name, is_system)
VALUES (sqlc.arg('name')::text, sqlc.arg('display_name')::text, sqlc.arg('is_system')::boolean)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- System roles are protected: 0 rows affected = not found OR system.
-- name: RbacDeleteRole :execrows
DELETE FROM roles WHERE id = sqlc.arg('id')::bigint AND NOT is_system;

-- Count roles by name (duplicate check for CreateRole).
-- name: RbacCountRolesByName :one
SELECT count(*) FROM roles WHERE name = sqlc.arg('name')::text;

-- Count users assigned to a role (in-use check for DeleteRole).
-- name: RbacCountUsersByRole :one
SELECT count(*) FROM users WHERE "role" = sqlc.arg('role_name')::text;

-- ── Role permissions ──
-- name: RbacListRolePermissions :many
SELECT p.id, p."key", p.display_name, p.description, p.category, rp.allow
FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = sqlc.arg('role_id')::bigint
ORDER BY p.category, p."key";

-- Seed: never overwrites an edited row.
-- name: RbacSeedRolePermission :exec
INSERT INTO role_permissions (role_id, permission_id, allow)
VALUES (sqlc.arg('role_id')::bigint, sqlc.arg('permission_id')::bigint, true)
ON CONFLICT DO NOTHING;

-- Admin edit. BulkUpdateRolePermissions = store.InTx { RbacDeleteRolePermissions, RbacSetRolePermission per item }.
-- name: RbacSetRolePermission :exec
INSERT INTO role_permissions (role_id, permission_id, allow)
VALUES (sqlc.arg('role_id')::bigint, sqlc.arg('permission_id')::bigint, sqlc.arg('allow')::boolean)
ON CONFLICT (role_id, permission_id) DO UPDATE SET allow = EXCLUDED.allow;

-- name: RbacDeleteRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = sqlc.arg('role_id')::bigint;

-- ── User overrides ──
-- name: RbacListUserOverrides :many
SELECT o.id, o.user_id, o.permission_id, p."key" AS permission_key, o.allow, o.reason, o.expires_at
FROM user_permission_overrides o JOIN permissions p ON p.id = o.permission_id
WHERE o.user_id = sqlc.arg('user_id')::uuid
ORDER BY p."key";

-- Upsert: includes reason (used by Create + BulkUpdate).
-- name: RbacSetUserOverride :exec
INSERT INTO user_permission_overrides (user_id, permission_id, allow, reason, expires_at)
VALUES (sqlc.arg('user_id')::uuid, sqlc.arg('permission_id')::bigint, sqlc.arg('allow')::boolean, sqlc.arg('reason')::text, sqlc.narg('expires_at')::timestamptz)
ON CONFLICT (user_id, permission_id) DO UPDATE SET allow = EXCLUDED.allow, reason = EXCLUDED.reason, expires_at = EXCLUDED.expires_at;

-- Create with RETURNING (used by CreateOverride which needs to return the created row).
-- name: RbacCreateUserOverride :one
INSERT INTO user_permission_overrides (user_id, permission_id, allow, reason, expires_at)
VALUES (sqlc.arg('user_id')::uuid, sqlc.arg('permission_id')::bigint, sqlc.arg('allow')::boolean, sqlc.arg('reason')::text, sqlc.narg('expires_at')::timestamptz)
ON CONFLICT (user_id, permission_id) DO UPDATE SET allow = EXCLUDED.allow, reason = EXCLUDED.reason, expires_at = EXCLUDED.expires_at
RETURNING *;

-- Delete a specific (user_id, permission_id) override (used by CreateOverride to replace existing).
-- name: RbacDeleteSpecificUserOverride :exec
DELETE FROM user_permission_overrides
WHERE user_id = sqlc.arg('user_id')::uuid AND permission_id = sqlc.arg('permission_id')::bigint;

-- Delete all overrides for a user (used by BulkUpdateUserOverrides).
-- name: RbacDeleteAllUserOverrides :exec
DELETE FROM user_permission_overrides WHERE user_id = sqlc.arg('user_id')::uuid;

-- Fetch a single override by its own ID (used by DeleteUserPermissionOverride).
-- name: RbacGetOverrideByID :one
SELECT * FROM user_permission_overrides WHERE id = sqlc.arg('id')::bigint;

-- Delete a single override by its own ID.
-- name: RbacDeleteOverrideByID :execrows
DELETE FROM user_permission_overrides WHERE id = sqlc.arg('id')::bigint;

-- name: RbacRemoveUserOverride :execrows
DELETE FROM user_permission_overrides
WHERE user_id = sqlc.arg('user_id')::uuid AND permission_id = sqlc.arg('permission_id')::bigint;

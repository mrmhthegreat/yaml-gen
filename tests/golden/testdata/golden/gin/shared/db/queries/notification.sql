-- name: GetNotification :one
SELECT * FROM notifications
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE user_id = sqlc.arg('user_id')::uuid AND deleted_at IS NULL
ORDER BY created_at DESC
LIMIT sqlc.arg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: CountNotifications :one
SELECT count(*) FROM notifications
WHERE user_id = sqlc.arg('user_id')::uuid AND deleted_at IS NULL;

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications
WHERE user_id = sqlc.arg('user_id')::uuid AND is_read = false AND deleted_at IS NULL;

-- name: CreateNotification :one
INSERT INTO notifications (user_id,title,message,type,is_read,priority,reference_id,reference_type,action_url,metadata)
VALUES (sqlc.arg('user_id'),sqlc.arg('title'),sqlc.arg('message'),sqlc.arg('type'),sqlc.arg('is_read'),sqlc.arg('priority'),sqlc.arg('reference_id'),sqlc.arg('reference_type'),sqlc.arg('action_url'),sqlc.arg('metadata'))
RETURNING *;

-- name: MarkNotificationRead :one
UPDATE notifications SET is_read = true, updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND user_id = sqlc.arg('user_id')::uuid AND deleted_at IS NULL
RETURNING *;

-- name: MarkAllNotificationsRead :exec
UPDATE notifications SET is_read = true, updated_at = now()
WHERE user_id = sqlc.arg('user_id')::uuid AND is_read = false AND deleted_at IS NULL;

-- name: BulkMarkNotificationsRead :exec
UPDATE notifications SET is_read = true, updated_at = now()
WHERE user_id = sqlc.arg('user_id')::uuid AND id = ANY(sqlc.arg('ids')::bigint[]) AND deleted_at IS NULL;

-- name: DeleteNotification :exec
UPDATE notifications SET deleted_at = now()
WHERE id = sqlc.arg('id')::bigint AND user_id = sqlc.arg('user_id')::uuid;

-- name: DeleteAllNotifications :exec
UPDATE notifications SET deleted_at = now()
WHERE id = ANY(sqlc.arg('ids')::bigint[]) AND user_id = sqlc.arg('user_id')::uuid;

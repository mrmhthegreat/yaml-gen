-- name: WebhookInsert :exec
INSERT INTO webhooks (user_id, url, events, secret, is_active)
VALUES ($1, $2, $3, $4, $5);

-- name: WebhookListByUser :many
SELECT * FROM webhooks WHERE user_id = $1 ORDER BY created_at DESC;

-- name: WebhookListActive :many
SELECT * FROM webhooks WHERE is_active = true ORDER BY created_at DESC;

-- name: WebhookSetActive :exec
UPDATE webhooks SET is_active = $2 WHERE id = $1;

-- name: WebhookDelete :execrows
DELETE FROM webhooks WHERE id = $1;

-- name: WebhookDeliveryInsert :exec
INSERT INTO webhook_deliveries (webhook_id, event, payload, status_code, response, attempt)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: WebhookDeliveryListFailed :many
SELECT * FROM webhook_deliveries
WHERE status_code >= 400
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

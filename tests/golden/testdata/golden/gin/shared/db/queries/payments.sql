-- name: PaymentInsert :one
INSERT INTO payments (
  user_id, provider, provider_intent_id, provider_charge_id,
  amount, currency, status, description, metadata
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, user_id, provider, provider_intent_id, provider_charge_id,
          amount, currency, status, description, metadata, created_at, updated_at;

-- name: PaymentGetByIntentID :one
SELECT id, user_id, provider, provider_intent_id, provider_charge_id,
       amount, currency, status, description, metadata, created_at, updated_at
FROM payments
WHERE provider_intent_id = $1;

-- name: PaymentGetByChargeID :one
SELECT id, user_id, provider, provider_intent_id, provider_charge_id,
       amount, currency, status, description, metadata, created_at, updated_at
FROM payments
WHERE provider_charge_id = $1;

-- name: PaymentUpdateStatus :execrows
UPDATE payments
SET status = $2, provider_charge_id = COALESCE(NULLIF($3, ''), provider_charge_id), updated_at = now()
WHERE provider_intent_id = $1;

-- name: PaymentListByUser :many
SELECT id, user_id, provider, provider_intent_id, provider_charge_id,
       amount, currency, status, description, metadata, created_at, updated_at
FROM payments
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: PaymentListByStatus :many
SELECT id, user_id, provider, provider_intent_id, provider_charge_id,
       amount, currency, status, description, metadata, created_at, updated_at
FROM payments
WHERE status = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: EmailGet :one
SELECT * FROM email_messages
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL;

-- Dedup check used by the IMAP fetcher before inserting a fetched message.
-- name: EmailGetByMessageID :one
SELECT * FROM email_messages
WHERE message_id = sqlc.arg('message_id')::text
LIMIT 1;

-- Inbound mail is shared (it is not filtered by user).
-- name: EmailListInbox :many
SELECT * FROM email_messages
WHERE direction = 'inbound' AND deleted_at IS NULL
ORDER BY
  CASE WHEN sqlc.narg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.narg('sort_dir')::text = 'desc' THEN created_at END DESC,
  created_at DESC, id DESC
LIMIT sqlc.arg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: EmailCountInbox :one
SELECT count(*) FROM email_messages
WHERE direction = 'inbound' AND deleted_at IS NULL;
-- name: EmailListSent :many
SELECT * FROM email_messages
WHERE direction = 'outbound' AND user_id = sqlc.arg('user_id')::uuid AND deleted_at IS NULL
ORDER BY
  CASE WHEN sqlc.narg('sort_dir')::text = 'asc'  THEN created_at END ASC,
  CASE WHEN sqlc.narg('sort_dir')::text = 'desc' THEN created_at END DESC,
  created_at DESC, id DESC
LIMIT sqlc.arg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: EmailCountSent :one
SELECT count(*) FROM email_messages
WHERE direction = 'outbound' AND user_id = sqlc.arg('user_id')::uuid AND deleted_at IS NULL;

-- name: EmailCreate :one
INSERT INTO email_messages (message_id,"from","to",subject,body,direction,status,is_html,is_starred,is_important,user_id)
VALUES (sqlc.arg('message_id'),sqlc.arg('from'),sqlc.arg('to'),sqlc.arg('subject'),sqlc.arg('body'),sqlc.arg('direction'),sqlc.arg('status'),sqlc.arg('is_html'),sqlc.arg('is_starred'),sqlc.arg('is_important'),sqlc.arg('user_id'))
RETURNING *;

-- name: EmailUpdate :one
UPDATE email_messages SET
  message_id = sqlc.arg('message_id'),
  "from" = sqlc.arg('from'),
  "to" = sqlc.arg('to'),
  subject = sqlc.arg('subject'),
  body = sqlc.arg('body'),
  direction = sqlc.arg('direction'),
  status = sqlc.arg('status'),
  is_html = sqlc.arg('is_html'),
  is_starred = sqlc.arg('is_starred'),
  is_important = sqlc.arg('is_important'),
  user_id = sqlc.arg('user_id'),
  updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL
RETURNING *;

-- name: EmailMarkRead :exec
UPDATE email_messages SET status = 'read', updated_at = now()
WHERE id = sqlc.arg('id')::bigint AND deleted_at IS NULL;

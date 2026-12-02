-- name: ChatGetConversation :one
SELECT * FROM conversations
WHERE id = sqlc.arg('id')::text AND deleted_at IS NULL;

-- name: ChatGetConversationBetween :one
SELECT * FROM conversations
WHERE ((user_id = sqlc.arg('user_a')::uuid AND receiver_id = sqlc.arg('user_b')::uuid)
    OR (user_id = sqlc.arg('user_b')::uuid AND receiver_id = sqlc.arg('user_a')::uuid)) AND deleted_at IS NULL
LIMIT 1;

-- user_id NULL = unscoped (admin) view; otherwise only that user's conversations. User and receiver come back as JSON.
-- name: ChatListConversations :many
SELECT c.*,
       (SELECT to_json(x) FROM (SELECT u.id, u.fullname, u.username, u.email, u.avatar FROM users u WHERE u.id = c.user_id LIMIT 1) x)::json AS "user",
       (SELECT to_json(x) FROM (SELECT u.id, u.fullname, u.username, u.email, u.avatar FROM users u WHERE u.id = c.receiver_id LIMIT 1) x)::json AS receiver
FROM conversations c
WHERE true AND c.deleted_at IS NULL
  AND (sqlc.narg('user_id')::uuid IS NULL OR c.user_id = sqlc.narg('user_id')::uuid OR c.receiver_id = sqlc.narg('user_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR c.status = sqlc.narg('status')::text)
  AND (sqlc.narg('conv_type')::text IS NULL OR c.conv_type = sqlc.narg('conv_type')::text)
  AND (sqlc.narg('has_unread')::boolean IS NULL OR NOT sqlc.narg('has_unread')::boolean OR EXISTS (
        SELECT 1 FROM messages m WHERE m.conversation_id = c.id AND m.is_read = false AND m.sender_type <> 'user' AND m.deleted_at IS NULL))
  AND (sqlc.narg('search')::text IS NULL OR (c.status::text ILIKE '%' || sqlc.narg('search')::text || '%' OR c.conv_type::text ILIKE '%' || sqlc.narg('search')::text || '%' OR c.last_message::text ILIKE '%' || sqlc.narg('search')::text || '%' OR 
        EXISTS (SELECT 1 FROM users su WHERE su.id = c.user_id AND (su.email::text ILIKE '%' || sqlc.narg('search')::text || '%' OR su.fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR su.username::text ILIKE '%' || sqlc.narg('search')::text || '%')))
  )
ORDER BY
  CASE WHEN sqlc.narg('sort_by')::text = 'updated_at' AND sqlc.narg('sort_dir')::text = 'asc'  THEN c.updated_at END ASC,
  CASE WHEN sqlc.narg('sort_by')::text = 'updated_at' AND sqlc.narg('sort_dir')::text = 'desc' THEN c.updated_at END DESC,
  CASE WHEN sqlc.narg('sort_by')::text = 'created_at' AND sqlc.narg('sort_dir')::text = 'asc'  THEN c.created_at END ASC,
  CASE WHEN sqlc.narg('sort_by')::text = 'created_at' AND sqlc.narg('sort_dir')::text = 'desc' THEN c.created_at END DESC,
  CASE WHEN sqlc.narg('sort_by')::text = 'status' AND sqlc.narg('sort_dir')::text = 'asc'  THEN c.status END ASC,
  CASE WHEN sqlc.narg('sort_by')::text = 'status' AND sqlc.narg('sort_dir')::text = 'desc' THEN c.status END DESC,
  CASE WHEN sqlc.narg('sort_by')::text = 'priority' AND sqlc.narg('sort_dir')::text = 'asc'  THEN c.priority END ASC,
  CASE WHEN sqlc.narg('sort_by')::text = 'priority' AND sqlc.narg('sort_dir')::text = 'desc' THEN c.priority END DESC,
  CASE WHEN sqlc.narg('sort_by')::text = 'conv_type' AND sqlc.narg('sort_dir')::text = 'asc'  THEN c.conv_type END ASC,
  CASE WHEN sqlc.narg('sort_by')::text = 'conv_type' AND sqlc.narg('sort_dir')::text = 'desc' THEN c.conv_type END DESC,
  c.updated_at desc, c.id DESC
LIMIT sqlc.arg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ChatCountConversations :one
SELECT count(*) FROM conversations c
WHERE true AND c.deleted_at IS NULL
  AND (sqlc.narg('user_id')::uuid IS NULL OR c.user_id = sqlc.narg('user_id')::uuid OR c.receiver_id = sqlc.narg('user_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR c.status = sqlc.narg('status')::text)
  AND (sqlc.narg('conv_type')::text IS NULL OR c.conv_type = sqlc.narg('conv_type')::text)
  AND (sqlc.narg('has_unread')::boolean IS NULL OR NOT sqlc.narg('has_unread')::boolean OR EXISTS (
        SELECT 1 FROM messages m WHERE m.conversation_id = c.id AND m.is_read = false AND m.sender_type <> 'user' AND m.deleted_at IS NULL))
  AND (sqlc.narg('search')::text IS NULL OR (c.status::text ILIKE '%' || sqlc.narg('search')::text || '%' OR c.conv_type::text ILIKE '%' || sqlc.narg('search')::text || '%' OR c.last_message::text ILIKE '%' || sqlc.narg('search')::text || '%' OR 
        EXISTS (SELECT 1 FROM users su WHERE su.id = c.user_id AND (su.email::text ILIKE '%' || sqlc.narg('search')::text || '%' OR su.fullname::text ILIKE '%' || sqlc.narg('search')::text || '%' OR su.username::text ILIKE '%' || sqlc.narg('search')::text || '%')))
  );

-- name: ChatCreateConversation :one
INSERT INTO conversations (id,user_id,receiver_id,status,conv_type,is_read_only,last_message,priority)
VALUES (sqlc.arg('id'),sqlc.arg('user_id'),sqlc.arg('receiver_id'),sqlc.arg('status'),sqlc.arg('conv_type'),sqlc.arg('is_read_only'),sqlc.arg('last_message'),sqlc.arg('priority'))
RETURNING *;

-- name: ChatUpdateConversationStatus :one
UPDATE conversations SET status = sqlc.arg('status')::text, updated_at = now()
WHERE id = sqlc.arg('id')::text AND deleted_at IS NULL
RETURNING *;

-- Bumps the conversation after a message: run it with ChatCreateMessage inside store.InTx.
-- name: ChatTouchConversation :exec
UPDATE conversations SET last_message = sqlc.arg('last_message')::text, updated_at = now()
WHERE id = sqlc.arg('id')::text;

-- Sets conv_type when it's empty (auto-detected from the first message's mode).
-- name: ChatSetConvType :exec
UPDATE conversations SET conv_type = sqlc.arg('conv_type')::text, updated_at = now()
WHERE id = sqlc.arg('id')::text AND (conv_type IS NULL OR conv_type = '');

-- name: ChatListMessages :many
SELECT m.* FROM messages m
WHERE m.conversation_id = sqlc.arg('conversation_id')::text AND m.deleted_at IS NULL
  AND (sqlc.narg('sender_type')::text IS NULL OR m.sender_type = sqlc.narg('sender_type')::text)
  AND (sqlc.narg('is_read')::boolean IS NULL OR m.is_read = sqlc.narg('is_read')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (m.content::text ILIKE '%' || sqlc.narg('search')::text || '%'))
ORDER BY
  CASE WHEN sqlc.narg('sort_dir')::text = 'asc'  THEN m.created_at END ASC,
  CASE WHEN sqlc.narg('sort_dir')::text = 'desc' THEN m.created_at END DESC,
  m.created_at asc, m.id ASC
LIMIT sqlc.arg('lim')::integer OFFSET sqlc.arg('off')::integer;

-- name: ChatCountMessages :one
SELECT count(*) FROM messages m
WHERE m.conversation_id = sqlc.arg('conversation_id')::text AND m.deleted_at IS NULL
  AND (sqlc.narg('sender_type')::text IS NULL OR m.sender_type = sqlc.narg('sender_type')::text)
  AND (sqlc.narg('is_read')::boolean IS NULL OR m.is_read = sqlc.narg('is_read')::boolean)
  AND (sqlc.narg('search')::text IS NULL OR (m.content::text ILIKE '%' || sqlc.narg('search')::text || '%'));

-- name: ChatCreateMessage :one
INSERT INTO messages (id,conversation_id,sender_id,sender_type,content,is_read)
VALUES (sqlc.arg('id'),sqlc.arg('conversation_id'),sqlc.arg('sender_id'),sqlc.arg('sender_type'),sqlc.arg('content'),sqlc.arg('is_read'))
RETURNING *;

-- The reader sees the other side's messages: a user reading marks every staff (non-user) message read,
-- staff reading marks only user messages.
-- name: ChatMarkMessagesRead :exec
UPDATE messages SET is_read = true, updated_at = now()
WHERE conversation_id = sqlc.arg('conversation_id')::text AND is_read = false AND deleted_at IS NULL
  AND ((sqlc.arg('reader_is_user')::boolean AND sender_type <> 'user')
    OR (NOT sqlc.arg('reader_is_user')::boolean AND sender_type = 'user'));

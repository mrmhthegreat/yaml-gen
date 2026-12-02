-- name: AuditInsertLog :exec
INSERT INTO audit_logs (
  event, actor_id, actor_ip, request_id,
  entity_type, entity_id, old_value, new_value, metadata
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9
);

-- name: AuditListByActor :many
SELECT * FROM audit_logs
WHERE actor_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: AuditListByEntity :many
SELECT * FROM audit_logs
WHERE entity_type = $1 AND entity_id = $2
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: AuditPurgeOlder :execrows
DELETE FROM audit_logs WHERE created_at < $1;

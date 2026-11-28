-- Audit trail table — populated by internal/audit package.
-- One row per recorded event (entity.created / .updated / .deleted OR any
-- manual event from observability.audit.events).
CREATE TABLE IF NOT EXISTS audit_logs (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  event        VARCHAR(100) NOT NULL,
  actor_id     VARCHAR(64) NOT NULL DEFAULT '',
  actor_ip     VARCHAR(64) NOT NULL DEFAULT '',
  request_id   VARCHAR(64) NOT NULL DEFAULT '',
  entity_type  VARCHAR(100) NOT NULL DEFAULT '',
  entity_id   VARCHAR(64) NOT NULL DEFAULT '',
  old_value    TEXT NOT NULL DEFAULT '',
  new_value    TEXT NOT NULL DEFAULT '',
  metadata     TEXT NOT NULL DEFAULT ''
);

-- Hot lookup indexes.
CREATE INDEX IF NOT EXISTS idx_audit_logs_event        ON audit_logs (event);
CREATE INDEX IF NOT EXISTS idx_audit_logs_actor        ON audit_logs (actor_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_request      ON audit_logs (request_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at   ON audit_logs (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_logs_entity        ON audit_logs (entity_type, entity_id);

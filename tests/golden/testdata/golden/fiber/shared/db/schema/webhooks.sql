-- Subscribed webhooks. Each row is one consumer (Slack / Zapier / your own
-- downstream service) interested in one or more events. The `events` column
-- is a space- or comma-separated list (your application decides).
CREATE TABLE IF NOT EXISTS webhooks (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id     uuid NOT NULL,
  url         TEXT NOT NULL,
  events      TEXT NOT NULL DEFAULT '',
  secret      TEXT NOT NULL DEFAULT '',
  is_active   BOOLEAN NOT NULL DEFAULT true,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_webhooks_user    ON webhooks (user_id);
CREATE INDEX IF NOT EXISTS idx_webhooks_active  ON webhooks (is_active) WHERE is_active = true;

-- Delivery attempts. One row per Dispatch call. The retry worker (your
-- application) reads status_code >= 400 rows and re-dispatches.
CREATE TABLE IF NOT EXISTS webhook_deliveries (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  webhook_id    BIGINT NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
  event         TEXT NOT NULL,
  payload       TEXT NOT NULL DEFAULT '',
  status_code   INTEGER NOT NULL DEFAULT 0,
  response      TEXT NOT NULL DEFAULT '',
  attempt       INTEGER NOT NULL DEFAULT 0,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_webhook  ON webhook_deliveries (webhook_id);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_event   ON webhook_deliveries (event);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_failed  ON webhook_deliveries (status_code) WHERE status_code >= 400;

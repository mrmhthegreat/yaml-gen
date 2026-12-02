-- Payments table — one row per payment intent / charge / refund.
-- The user_id type comes from project.user_model_name's PK (int64 for
-- the demo m.yaml; text or uuid if the user model uses string / UUID PKs).
CREATE TABLE IF NOT EXISTS payments (
  id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id              uuid NOT NULL,
  provider             VARCHAR(20) NOT NULL,           -- "stripe" | "paypal"
  provider_intent_id   VARCHAR(100) NOT NULL,          -- Stripe: pi_xxx  |  PayPal: order_id
  provider_charge_id   VARCHAR(100) NOT NULL DEFAULT '',  -- Stripe: ch_xxx  |  PayPal: capture_id
  amount               BIGINT NOT NULL,                -- minor units (cents)
  currency             VARCHAR(3) NOT NULL DEFAULT 'USD',
  status               VARCHAR(20) NOT NULL DEFAULT 'pending',  -- pending | succeeded | failed | refunded | cancelled
  description          TEXT NOT NULL DEFAULT '',
  metadata             TEXT NOT NULL DEFAULT '',        -- JSON-encoded map
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_payments_user        ON payments (user_id);
CREATE INDEX IF NOT EXISTS idx_payments_intent      ON payments (provider_intent_id);
CREATE INDEX IF NOT EXISTS idx_payments_charge      ON payments (provider_charge_id);
CREATE INDEX IF NOT EXISTS idx_payments_status      ON payments (status);
CREATE INDEX IF NOT EXISTS idx_payments_provider   ON payments (provider, status);

-- Scheduled jobs. In fixed mode (cron.dynamic = false) this table is
-- empty at runtime — the manager loads jobs from YAML. In dynamic mode
-- (cron.dynamic = true) the table is the source of truth: Add/Remove/
-- Pause/Resume/Update persist here so frontend changes survive restarts.
CREATE TABLE IF NOT EXISTS cron_jobs (
  name         VARCHAR(100) NOT NULL PRIMARY KEY,
  schedule     VARCHAR(100) NOT NULL,
  function     VARCHAR(200) NOT NULL,
  timezone     VARCHAR(50)  NOT NULL DEFAULT 'UTC',
  description  TEXT NOT NULL DEFAULT '',
  tags         TEXT NOT NULL DEFAULT '',         -- comma-separated list
  paused       BOOLEAN NOT NULL DEFAULT false,
  stopped      BOOLEAN NOT NULL DEFAULT false,
  last_run     TIMESTAMPTZ,
  last_error   TEXT NOT NULL DEFAULT '',
  next_run     TIMESTAMPTZ,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_cron_jobs_active ON cron_jobs (name) WHERE stopped = false;
CREATE INDEX IF NOT EXISTS idx_cron_jobs_tags   ON cron_jobs (tags);

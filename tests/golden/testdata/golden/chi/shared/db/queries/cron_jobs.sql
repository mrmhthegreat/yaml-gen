-- name: CronJobListAll :many
SELECT * FROM cron_jobs ORDER BY name;

-- name: CronJobGetByName :one
SELECT * FROM cron_jobs WHERE name = $1;

-- name: CronJobUpsert :exec
INSERT INTO cron_jobs (name, schedule, function, timezone, description, tags, paused, stopped)
VALUES ($1, $2, $3, $4, $5, $6, $7, false)
ON CONFLICT (name) DO UPDATE SET
  schedule    = EXCLUDED.schedule,
  function    = EXCLUDED.function,
  timezone    = EXCLUDED.timezone,
  description = EXCLUDED.description,
  tags        = EXCLUDED.tags,
  paused      = EXCLUDED.paused,
  stopped     = EXCLUDED.stopped,
  updated_at  = now();

-- name: CronJobSetPaused :exec
UPDATE cron_jobs SET paused = $2, updated_at = now() WHERE name = $1;

-- name: CronJobSetStopped :exec
UPDATE cron_jobs SET stopped = $2, paused = $2, updated_at = now() WHERE name = $1;

-- name: CronJobUpdateSchedule :exec
UPDATE cron_jobs
SET schedule = $2, function = $3, updated_at = now()
WHERE name = $1;

-- name: CronJobUpdateRun :exec
UPDATE cron_jobs
SET last_run = $2, last_error = $3, next_run = $4, updated_at = now()
WHERE name = $1;

-- name: CronJobDelete :execrows
DELETE FROM cron_jobs WHERE name = $1;

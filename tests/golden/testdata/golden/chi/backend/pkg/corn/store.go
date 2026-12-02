package cron

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	repopkg "sandbox/shared/repository"
)

// JobRow is one cron_jobs row. Mirrors the DB schema.
type JobRow struct {
	Name        string
	Schedule    string
	Function    string
	Timezone    string
	Description string
	Tags        string
	Paused      bool
	Stopped     bool
	LastRun     *time.Time
	LastError   string
	NextRun     *time.Time
}

// Store wraps the shared *repopkg.Store's pgx pool for cron_jobs
// persistence. The manager owns one instance in dynamic mode.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a repopkg.Store so the cron manager can persist
// mutations to cron_jobs without re-opening a pool.
func NewStore(s *repopkg.Store) *Store {
	return &Store{pool: s.Pool}
}

// ListAll loads every row from cron_jobs. Used at boot to seed the manager.
func (s *Store) ListAll(ctx context.Context) ([]JobRow, error) {
	rows, err := s.pool.Query(ctx, `
                SELECT name, schedule, function, timezone, description, tags,
                       paused, stopped, last_run, last_error, next_run
                FROM cron_jobs
                ORDER BY name
        `)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobRow
	for rows.Next() {
		var r JobRow
		var lastRun, nextRun *time.Time
		if err := rows.Scan(&r.Name, &r.Schedule, &r.Function, &r.Timezone,
			&r.Description, &r.Tags, &r.Paused, &r.Stopped, &lastRun,
			&r.LastError, &nextRun); err != nil {
			return nil, err
		}
		r.LastRun = lastRun
		r.NextRun = nextRun
		out = append(out, r)
	}
	return out, rows.Err()
}

// Upsert inserts or updates a cron_jobs row. Used by the manager's Add +
// the first-boot seed.
func (s *Store) Upsert(ctx context.Context, name, schedule, function, tz, description string, paused bool, tags string) error {
	_, err := s.pool.Exec(ctx, `
                INSERT INTO cron_jobs (name, schedule, function, timezone, description, tags, paused, stopped)
                VALUES ($1, $2, $3, $4, $5, $6, $7, false)
                ON CONFLICT (name) DO UPDATE SET
                        schedule    = EXCLUDED.schedule,
                        function    = EXCLUDED.function,
                        timezone    = EXCLUDED.timezone,
                        description = EXCLUDED.description,
                        tags        = EXCLUDED.tags,
                        paused      = EXCLUDED.paused,
                        stopped     = EXCLUDED.stopped
        `, name, schedule, function, tz, description, tags, paused)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	return nil
}

// SetPaused persists the paused flag for a job.
func (s *Store) SetPaused(ctx context.Context, name string, paused bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE cron_jobs SET paused = $2 WHERE name = $1`, name, paused)
	return err
}

// SetStopped persists the stopped flag for a job.
func (s *Store) SetStopped(ctx context.Context, name string, stopped bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE cron_jobs SET stopped = $2, paused = $2 WHERE name = $1`, name, stopped)
	return err
}

// UpdateSchedule persists a new schedule + function for an existing job.
func (s *Store) UpdateSchedule(ctx context.Context, name, schedule, function string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE cron_jobs SET schedule = $2, function = $3 WHERE name = $1`,
		name, schedule, function)
	return err
}

// UpdateRun persists the last_run / last_error / next_run columns after
// each job execution.
func (s *Store) UpdateRun(ctx context.Context, name string, lastRun *time.Time, lastError string, nextRun *time.Time) error {
	_, err := s.pool.Exec(ctx, `
                UPDATE cron_jobs SET last_run = $2, last_error = $3, next_run = $4
                WHERE name = $1
        `, name, lastRun, lastError, nextRun)
	return err
}

// Delete removes a cron_jobs row (cascades to history if you add a child table).
func (s *Store) Delete(ctx context.Context, name string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM cron_jobs WHERE name = $1`, name)
	return err
}

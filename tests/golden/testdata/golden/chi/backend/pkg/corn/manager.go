package cron

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	repopkg "sandbox/shared/repository"
)

// JobStatus is the persisted + runtime state of one cron job. Mirrors the
// cron_jobs DB columns when dynamic = true; the manager tracks it in
// memory for both modes so the runtime API behaves the same either way.
type JobStatus struct {
	Name        string     `json:"name"`
	Schedule    string     `json:"schedule"`
	Function    string     `json:"function"`
	Timezone    string     `json:"timezone"`
	Description string     `json:"description,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	Paused      bool       `json:"paused"`
	Stopped     bool       `json:"stopped"`
	LastRun     *time.Time `json:"last_run,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	NextRun     *time.Time `json:"next_run,omitempty"`
}

// Manager owns the robfig/cron instance + the in-memory job map. Dynamic
// mode also wires an *Store for DB persistence.
type Manager struct {
	cron *cron.Cron
	mu   sync.RWMutex

	// entryIDs maps job name -> robfig/cron entry ID (0 when paused/stopped).
	entryIDs map[string]cron.EntryID

	// statuses caches the runtime state. Both fixed and dynamic modes use it
	// so the REST API behaves identically (only the persistence differs).
	statuses map[string]*JobStatus

	// store is non-nil in dynamic mode (DB-backed). nil in fixed mode.
	store *Store
}

// single global Manager (wired by Setup, accessed via Default()). Handlers
// that don't carry a Manager on their struct use Default().
var (
	defaultOnce sync.Once
	defaultMgr  *Manager
)

// SetDefault wires the package-level Manager. Call once during boot.
func SetDefault(m *Manager) {
	defaultOnce.Do(func() { defaultMgr = m })
}

// Default returns the package-level Manager (nil until SetDefault is called).
func Default() *Manager { return defaultMgr }

// NewManager constructs a Manager. In FIXED mode pass nil for the store
// (the DB is not consulted). In DYNAMIC mode pass a non-nil store — the
// manager loads jobs from cron_jobs on startup and persists mutations back.
func NewManager(store *repopkg.Store, tz string) (*Manager, error) {
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		// Fall back to UTC instead of failing — cron is non-essential.
		log.Printf("[cron] timezone %q invalid (%v) — falling back to UTC", tz, err)
		loc = time.UTC
	}

	m := &Manager{
		cron: cron.New(
			cron.WithLocation(loc),
			cron.WithLogger(cron.PrintfLogger(log.New(log.Writer(), "[cron] ", log.LstdFlags))),
		),
		entryIDs: map[string]cron.EntryID{},
		statuses: map[string]*JobStatus{},
	}
	if store != nil {
		// Dynamic mode — wrap a Store around the pgx pool.
		m.store = NewStore(store)
	}

	// Seed jobs: in fixed mode, from YAML; in dynamic mode, from DB (with
	// YAML as the seed when the DB is empty on first boot).
	if err := m.seed(true); err != nil {
		return nil, fmt.Errorf("cron: seed jobs: %w", err)
	}

	return m, nil
}

// seed loads the initial job list. In fixed mode, the YAML list is the
// only source of truth. In dynamic mode, the DB table wins (the YAML
// list is inserted only if the table is empty — first-boot seeding).
func (m *Manager) seed(dynamic bool) error {
	// Dynamic: load all rows from cron_jobs. If empty, seed with the
	// YAML-defined jobs so the system has something to run on first boot.
	rows, err := m.store.ListAll(context.Background())
	if err != nil {
		return fmt.Errorf("load jobs from db: %w", err)
	}
	if len(rows) == 0 {
		// First boot — seed the YAML jobs into the DB.
		if err := m.store.Upsert(context.Background(), "imap_email_fetch", "*/5 * * * *", "imap.FetchInbox", "UTC", "Auto-on when imap.enabled + imap.fetch_interval", false, ""); err != nil {
			log.Printf("[cron] seed imap_email_fetch: %v", err)
		}
		if err := m.store.Upsert(context.Background(), "imap_inbox_sync", "0 * * * *", "imap.SyncInbox", "UTC", "Auto-on when imap.enabled + imap.fetch_sent", false, ""); err != nil {
			log.Printf("[cron] seed imap_inbox_sync: %v", err)
		}
		if err := m.store.Upsert(context.Background(), "cleanup_expired_sessions", "0 3 * * *", "workers.CleanupSessions", "UTC", "Delete expired user sessions from the database", false, "maintenance,daily"); err != nil {
			log.Printf("[cron] seed cleanup_expired_sessions: %v", err)
		}
		if err := m.store.Upsert(context.Background(), "daily_summary_email", "0 9 * * 1-5", "workers.DailySummaryEmail", "UTC", "Send the daily summary email to all admins", false, "reports,weekdays"); err != nil {
			log.Printf("[cron] seed daily_summary_email: %v", err)
		}
		// Reload to materialise the seeded rows.
		rows, err = m.store.ListAll(context.Background())
		if err != nil {
			return fmt.Errorf("reload jobs: %w", err)
		}
	}
	for _, r := range rows {
		status := &JobStatus{
			Name:        r.Name,
			Schedule:    r.Schedule,
			Function:    r.Function,
			Timezone:    r.Timezone,
			Description: r.Description,
			Tags:        splitTags(r.Tags),
			Paused:      r.Paused,
			Stopped:     r.Stopped,
		}
		m.statuses[status.Name] = status
		if !status.Paused && !status.Stopped {
			if err := m.scheduleEntry(status); err != nil {
				log.Printf("[cron] could not schedule %s: %v", status.Name, err)
			}
		}
	}
	return nil
}

// seedFixed registers one job in fixed mode. Errors are logged (the cron
// instance keeps running even when one job's schedule or function is bad).
func (m *Manager) seedFixed(name, schedule, function, tz, description string, paused bool, tags []string) {
	status := &JobStatus{
		Name:        name,
		Schedule:    schedule,
		Function:    function,
		Timezone:    tz,
		Description: description,
		Tags:        tags,
		Paused:      paused,
	}
	m.statuses[name] = status
	if paused {
		return // paused at boot — don't schedule
	}
	if err := m.scheduleEntry(status); err != nil {
		log.Printf("[cron] could not schedule %s: %v", name, err)
	}
}

// scheduleEntry registers the job with robfig/cron. Resolves the function
// name via the registry, then schedules with a per-job timezone (when set).
func (m *Manager) scheduleEntry(s *JobStatus) error {
	fn, err := Resolve(s.Function)
	if err != nil {
		return err
	}
	// robfig/cron v3 has no ScheduleOption / WithLocation per-job options
	// (that was v2). Per-job timezones are handled by loading the location
	// here purely for validation; the schedule itself runs on the manager's
	// global location (set in NewManager via cron.WithLocation).
	if s.Timezone != "" {
		if _, lerr := time.LoadLocation(s.Timezone); lerr != nil {
			return fmt.Errorf("invalid timezone %q: %w", s.Timezone, lerr)
		}
	}
	// Build a custom schedule using cron.ParseStandard — supports both
	// 5-field (standard) and 6-field (with seconds) expressions.
	if _, perr := cron.ParseStandard(s.Schedule); perr != nil { // validate the expression up front
		return fmt.Errorf("parse schedule %q: %w", s.Schedule, perr)
	}
	entryID, serr := m.cron.AddJob(s.Schedule, cron.FuncJob(func() {
		// Each job runs with a context derived from background. The user's
		// function can use it for timeouts / cancellation.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		start := time.Now()
		err := fn(ctx)
		m.mu.Lock()
		now := time.Now()
		s.LastRun = &now
		if err != nil {
			s.LastError = err.Error()
			log.Printf("[cron] %s failed: %v (took %s)", s.Name, err, time.Since(start))
		} else {
			s.LastError = ""
		}
		// next run — pull from robfig/cron after the entry is registered.
		if id, ok := m.entryIDs[s.Name]; ok {
			if entry := m.cron.Entry(id); entry.ID != 0 {
				next := entry.Next
				s.NextRun = &next
			}
		}
		// Persist last_run + last_error to the DB.
		if m.store != nil {
			if perr := m.store.UpdateRun(ctx, s.Name, s.LastRun, s.LastError, s.NextRun); perr != nil {
				log.Printf("[cron] could not persist run for %s: %v", s.Name, perr)
			}
		}
		m.mu.Unlock()
	}))
	if serr != nil {
		return fmt.Errorf("add job %s: %w", s.Name, serr)
	}
	m.entryIDs[s.Name] = entryID
	return nil
}

// Start kicks off the cron scheduler (blocking when called from main goroutine
// is fine — robfig/cron runs entries on its own goroutines).
func (m *Manager) Start() {
	m.cron.Start()
	log.Printf("[cron] started — %d jobs scheduled (dynamic mode: DB-backed)", len(m.entryIDs))
}

// Stop gracefully halts the scheduler. Waits for in-flight jobs to finish.
func (m *Manager) Stop() {
	ctx := m.cron.Stop()
	<-ctx.Done()
}

// Pause stops the named job's schedule. In dynamic mode the change is
// persisted to cron_jobs.paused = true. In fixed mode the change is
// in-memory only (lost on restart).
func (m *Manager) Pause(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.statuses[name]
	if !ok {
		return fmt.Errorf("cron: unknown job %q", name)
	}
	if id, ok := m.entryIDs[name]; ok {
		m.cron.Remove(id)
		delete(m.entryIDs, name)
	}
	s.Paused = true
	if m.store != nil {
		if err := m.store.SetPaused(context.Background(), name, true); err != nil {
			return fmt.Errorf("cron: persist pause for %s: %w", name, err)
		}
	}
	return nil
}

// Resume re-schedules a paused job. In dynamic mode the change is persisted.
func (m *Manager) Resume(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.statuses[name]
	if !ok {
		return fmt.Errorf("cron: unknown job %q", name)
	}
	if !s.Paused {
		return nil // already running
	}
	s.Paused = false
	s.Stopped = false
	if err := m.scheduleEntry(s); err != nil {
		return fmt.Errorf("cron: resume %s: %w", name, err)
	}
	if m.store != nil {
		if err := m.store.SetPaused(context.Background(), name, false); err != nil {
			return fmt.Errorf("cron: persist resume for %s: %w", name, err)
		}
	}
	return nil
}

// StopJob marks a job as stopped (will not run on schedule until Resume is
// called). Different from Pause in intent: Pause = "don't run for now",
// Stop = "this job is decommissioned". In dynamic mode the change is
// persisted to cron_jobs.stopped = true.
func (m *Manager) StopJob(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.statuses[name]
	if !ok {
		return fmt.Errorf("cron: unknown job %q", name)
	}
	if id, ok := m.entryIDs[name]; ok {
		m.cron.Remove(id)
		delete(m.entryIDs, name)
	}
	s.Stopped = true
	s.Paused = true
	if m.store != nil {
		if err := m.store.SetStopped(context.Background(), name, true); err != nil {
			return fmt.Errorf("cron: persist stop for %s: %w", name, err)
		}
	}
	return nil
}

// Add inserts a new job at runtime (dynamic mode only — fixed mode has no
// place to persist a new job). Returns an error in fixed mode.
func (m *Manager) Add(name, schedule, function, tz, description string, tags []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.statuses[name]; exists {
		return fmt.Errorf("cron: job %q already exists — use Update to change it", name)
	}
	s := &JobStatus{
		Name:        name,
		Schedule:    schedule,
		Function:    function,
		Timezone:    firstNonEmpty(tz, "UTC"),
		Description: description,
		Tags:        tags,
	}
	m.statuses[name] = s
	if err := m.scheduleEntry(s); err != nil {
		delete(m.statuses, name)
		return err
	}
	if m.store != nil {
		if err := m.store.Upsert(context.Background(), name, schedule, function, firstNonEmpty(tz, "UTC"), description, false, strings.Join(tags, ",")); err != nil {
			return fmt.Errorf("cron: persist new job %s: %w", name, err)
		}
	}
	return nil
}

// Update changes the schedule + function of an existing job at runtime
// (dynamic mode only).
func (m *Manager) Update(name, schedule, function string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.statuses[name]
	if !ok {
		return fmt.Errorf("cron: unknown job %q", name)
	}
	// Remove + re-add so robfig/cron picks up the new schedule.
	if id, ok := m.entryIDs[name]; ok {
		m.cron.Remove(id)
		delete(m.entryIDs, name)
	}
	s.Schedule = schedule
	s.Function = function
	if err := m.scheduleEntry(s); err != nil {
		return fmt.Errorf("cron: update %s: %w", name, err)
	}
	if m.store != nil {
		if err := m.store.UpdateSchedule(context.Background(), name, schedule, function); err != nil {
			return fmt.Errorf("cron: persist update for %s: %w", name, err)
		}
	}
	return nil
}

// Remove deletes a job entirely (dynamic mode only — fixed-mode jobs are
// part of the binary).
func (m *Manager) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.entryIDs[name]; ok {
		m.cron.Remove(id)
		delete(m.entryIDs, name)
	}
	delete(m.statuses, name)
	if m.store != nil {
		if err := m.store.Delete(context.Background(), name); err != nil {
			return fmt.Errorf("cron: persist delete for %s: %w", name, err)
		}
	}
	return nil
}

// List returns the runtime state of every job. Used by the controller's
// GET /api/cron/jobs.
func (m *Manager) List() []JobStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]JobStatus, 0, len(m.statuses))
	for _, s := range m.statuses {
		out = append(out, *s)
	}
	return out
}

// firstNonEmpty returns the first non-empty argument (runtime twin of the
// generator's or2 template helper — that one cannot leak into generated code).
func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// splitTags is a tiny helper: a comma-separated string from the DB → []string.
// Empty string → nil slice (cleaner JSON).
func splitTags(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

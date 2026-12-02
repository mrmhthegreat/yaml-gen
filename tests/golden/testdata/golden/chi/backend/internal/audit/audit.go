// Package audit records who changed what and when (SOC2 / GDPR / HIPAA style audit trail).
//
//   - Manual events (any name like role.changed) are recorded via audit.Record.
//   - Auto CRUD events (entity.created / .updated / .deleted) require explicit handler
//     calls — sqlc has no plugin system, so the audit calls live in the handler layer
//     where the change actually happens (use RecordCreate / RecordUpdate / RecordDelete).
//   - Sensitive fields are redacted before anything is written.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	repopkg "sandbox/shared/repository"
)

// Events configured in observability.audit.events.
const (
	EventUserCreated = "user.created"
	EventUserUpdated = "user.updated"
	EventUserDeleted = "user.deleted"
	EventRoleChanged = "role.changed"
)

const (
	tableName    = "audit_logs"
	logChanges   = true
	retentionDay = 365 // 0 = keep forever
)

// enabledEvents gates Record / Record* helpers.
var enabledEvents = map[string]bool{
	"user.created": true,
	"user.updated": true,
	"user.deleted": true,
	"role.changed": true,
}

// redacted holds normalised field names (lower case, no "_" or "-") that are never stored.
var redacted = map[string]bool{
	"accesstoken":  true,
	"apikey":       true,
	"otp":          true,
	"password":     true,
	"passwordhash": true,
	"pin":          true,
	"refreshtoken": true,
	"secret":       true,
	"token":        true,
}

// ============================================
// MODEL
// ============================================

// Log is one audit record. Table: audit_logs.
//
// Note: the table is created by internal/db/schema/audit.sql (sqlc-native —
// run `sqlc generate` to materialise the typed queries the Store exposes).
type Log struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	Event      string    `json:"event"`
	ActorID    string    `json:"actor_id"`
	ActorIP    string    `json:"actor_ip"`
	RequestID  string    `json:"request_id"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	OldValue   string    `json:"old_value,omitempty"`
	NewValue   string    `json:"new_value,omitempty"`
	Metadata   string    `json:"metadata,omitempty"`
}

// ============================================
// ACTOR (who is acting) carried in context.Context
// ============================================

// Actor identifies the caller. The middleware package fills it per request.
type Actor struct {
	ID        string
	IP        string
	RequestID string
}

type ctxKey struct{}

// WithActor returns ctx carrying the actor. Use repository Store calls with
// ctx so writes are attributed.
func WithActor(ctx context.Context, a *Actor) context.Context {
	if a == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, a)
}

// ActorFrom returns the actor in ctx, or nil.
func ActorFrom(ctx context.Context) *Actor {
	if ctx == nil {
		return nil
	}
	a, _ := ctx.Value(ctxKey{}).(*Actor)
	return a
}

// ============================================
// SETUP
// ============================================

// Manager owns the database pool and (when retention is set) the cleanup loop.
// Construct one with NewManager and call Start to kick off the purge goroutine;
// defer Stop to release it.
type Manager struct {
	pool *pgxpool.Pool
	mu   sync.Mutex
	stop chan struct{}
}

// NewManager wires the audit manager to a Store's underlying pgxpool.
// Schema creation is the user's responsibility — `psql -f internal/db/schema/audit.sql`
// (the file is generated alongside this package).
func NewManager(store *repopkg.Store) *Manager {
	m := &Manager{pool: store.Pool, stop: make(chan struct{})}
	if retentionDay > 0 {
		go m.retentionLoop(context.Background())
	}
	return m
}

// Start is a no-op when retention is 0; otherwise the loop is already running.
// Kept for parity with the Python `Setup(ctx, db)` signature.
func (m *Manager) Start(ctx context.Context) error {
	_ = ctx
	return nil
}

// Stop signals the retention loop to exit. Safe to call multiple times.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stop != nil {
		select {
		case <-m.stop:
		default:
			close(m.stop)
		}
	}
}

func (m *Manager) retentionLoop(ctx context.Context) {
	// Stagger the first purge by a minute so pods don't all run it at once.
	select {
	case <-time.After(time.Minute):
	case <-m.stop:
		return
	case <-ctx.Done():
		return
	}
	m.purge(ctx)
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			m.purge(ctx)
		case <-m.stop:
			return
		case <-ctx.Done():
			return
		}
	}
}

// purge deletes records older than the retention window. Every pod runs it; the delete
// is idempotent, so that is harmless.
func (m *Manager) purge(ctx context.Context) {
	if m.pool == nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDay)
	tag, err := m.pool.Exec(ctx, `DELETE FROM `+tableName+` WHERE created_at < $1`, cutoff)
	if err != nil {
		log.Printf("[audit] retention purge failed: %v", err)
		return
	}
	if tag.RowsAffected() > 0 {
		log.Printf("[audit] retention purge removed %d records older than %d days", tag.RowsAffected(), retentionDay)
	}
}

// ============================================
// MANUAL API
// ============================================

// Record writes a custom event (e.g. audit.EventRoleChanged). oldV / newV may be
// structs, maps or nil. Events not listed in observability.audit.events are
// ignored. Pass a tx-aware ctx to make the audit record commit or roll back
// together with the change (use Store.InTx).
func (m *Manager) Record(ctx context.Context, event, entityType, entityID string, oldV, newV, meta any) error {
	if !enabledEvents[event] {
		return nil
	}
	return m.write(ctx, event, entityType, entityID, snapshot(oldV), snapshot(newV), metaToMap(meta))
}

// RecordCreate is the helper to call from a model's Create handler:
//
//	if err := h.Store.CreateUser(ctx, params); err != nil { return err }
//	middleware.GetAuditManager(c.Context()).RecordCreate(c.Context(), "user", id, params)
func (m *Manager) RecordCreate(ctx context.Context, entity, entityID string, newV any) error {
	return m.Record(ctx, entity+".created", entity, entityID, nil, newV, nil)
}

// RecordUpdate records an update with the snapshot taken BEFORE the change.
// Call it from the Update handler:
//
//	old, _ := h.Store.GetUserByID(ctx, id)
//	if err := h.Store.UpdateUser(ctx, params); err != nil { return err }
//	middleware.GetAuditManager(c.Context()).RecordUpdate(c.Context(), "user", id, old, params)
func (m *Manager) RecordUpdate(ctx context.Context, entity, entityID string, oldV, newV any) error {
	return m.Record(ctx, entity+".updated", entity, entityID, oldV, newV, nil)
}

// RecordDelete records a delete with the snapshot taken BEFORE the change.
// Call it from the Delete handler:
//
//	old, _ := h.Store.GetUserByID(ctx, id)
//	if err := h.Store.DeleteUser(ctx, id); err != nil { return err }
//	middleware.GetAuditManager(c.Context()).RecordDelete(c.Context(), "user", id, old)
func (m *Manager) RecordDelete(ctx context.Context, entity, entityID string, oldV any) error {
	return m.Record(ctx, entity+".deleted", entity, entityID, oldV, nil, nil)
}

// write persists one Log entry to the audit_logs table. Old/new/metadata maps are
// redacted (sensitive fields blanked) and JSON-encoded.
func (m *Manager) write(ctx context.Context, event, entityType, entityID string, oldM, newM, meta map[string]any) error {
	if m == nil || m.pool == nil {
		return nil
	}
	entry := Log{
		Event:      event,
		EntityType: entityType,
		EntityID:   entityID,
	}
	if a := ActorFrom(ctx); a != nil {
		entry.ActorID, entry.ActorIP, entry.RequestID = a.ID, a.IP, a.RequestID
	}
	if logChanges {
		entry.OldValue = encode(oldM)
		entry.NewValue = encode(newM)
	}
	entry.Metadata = encode(redact(meta))
	_, err := m.pool.Exec(ctx, `
		INSERT INTO `+tableName+` (event, actor_id, actor_ip, request_id, entity_type, entity_id, old_value, new_value, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		entry.Event, entry.ActorID, entry.ActorIP, entry.RequestID,
		entry.EntityType, entry.EntityID, entry.OldValue, entry.NewValue, entry.Metadata,
	)
	if err != nil && err != pgx.ErrNoRows {
		return fmt.Errorf("audit: insert: %w", err)
	}
	return nil
}

// metaToMap coerces a `meta any` parameter into a map[string]any (the JSON shape
// the redact() helper walks). nil / unsupported values return nil.
func metaToMap(meta any) map[string]any {
	if meta == nil {
		return nil
	}
	if m, ok := meta.(map[string]any); ok {
		return m
	}
	// Marshal/unmarshal to coerce structs into the canonical map shape.
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// ============================================
// SNAPSHOT / DIFF / REDACTION
// ============================================

func normKey(k string) string {
	k = strings.ToLower(k)
	k = strings.ReplaceAll(k, "_", "")
	return strings.ReplaceAll(k, "-", "")
}

// redact removes sensitive keys (recursively) and returns a copy.
func redact(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		switch {
		case redacted[normKey(k)]:
			out[k] = "[REDACTED]"
		default:
			if sub, ok := v.(map[string]any); ok {
				out[k] = redact(sub)
			} else {
				out[k] = v
			}
		}
	}
	return out
}

// snapshot converts any value to a redacted map through its JSON form (so `json:"-"` fields,
// such as password hashes, are excluded by the model itself as well).
func snapshot(v any) map[string]any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"_error": "unserialisable value"}
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		var scalar any
		if json.Unmarshal(raw, &scalar) != nil {
			return nil
		}
		return map[string]any{"value": scalar}
	}
	return redact(m)
}

func encode(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(raw)
}

// diff returns only the fields that changed (updated_at is ignored).
func diff(oldM, newM map[string]any) (map[string]any, map[string]any) {
	o, n := map[string]any{}, map[string]any{}
	seen := map[string]bool{}
	check := func(k string) {
		if seen[k] || normKey(k) == "updatedat" {
			return
		}
		seen[k] = true
		if !reflect.DeepEqual(oldM[k], newM[k]) {
			o[k], n[k] = oldM[k], newM[k]
		}
	}
	for k := range oldM {
		check(k)
	}
	for k := range newM {
		check(k)
	}
	return o, n
}

// ============================================
// GLOBAL MANAGER HANDLE (optional)
// ============================================

// Default is the package-level Manager wired by Setup. Handlers that don't carry
// a Manager on their struct can call audit.Default().Record(...) instead.
// Wire it once during boot: audit.SetDefault(audit.NewManager(store)).
var (
	defaultOnce sync.Once
	defaultMgr  *Manager
)

// SetDefault wires the global manager. Call once during boot; safe to call again.
func SetDefault(m *Manager) {
	defaultOnce.Do(func() { defaultMgr = m })
}

// Default returns the global manager (nil until SetDefault is called).
func Default() *Manager { return defaultMgr }

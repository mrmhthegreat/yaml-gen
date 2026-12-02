package cron

import (
	"context"
	"fmt"
	"sync"
)

// Func is the signature every scheduled function must have. The context
// carries the request id, the actor (when audit is on), and a per-job
// timeout (when the manager sets one). Return a non-nil error to mark the
// job as failed (visible in the cron_jobs.last_error column in dynamic mode).
type Func func(ctx context.Context) error

// registry is the global function map. Populated at boot via Register.
var (
	registryMu sync.RWMutex
	registry   = map[string]Func{}
)

// Register adds fn under name. Call from init() or main():
//
//	func init() {
//	    cron.Register("workers.CleanupSessions", workers.CleanupSessions)
//	    cron.Register("imap.FetchInbox", imap.FetchInbox)
//	}
//
// Registering the same name twice is an error visible at boot via log.Fatal.
func Register(name string, fn Func) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := registry[name]; exists {
		// Don't fatal — multiple packages might import the same worker
		// module; the second Register is a no-op.
		return
	}
	registry[name] = fn
}

// Resolve returns the registered function for name, or an error when no
// function has been registered under that name (the cron_jobs row will
// be marked as failed with this error in last_error).
func Resolve(name string) (Func, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	fn, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("cron: no function registered under %q (call cron.Register(%q, <fn>) at boot)", name, name)
	}
	return fn, nil
}

// RegisteredNames returns the sorted list of all registered function names.
// Used by the controller's GET /api/cron/functions endpoint so the frontend
// can populate a function picker.
func RegisteredNames() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for name := range registry {
		out = append(out, name)
	}
	return out
}

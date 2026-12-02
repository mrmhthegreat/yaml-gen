package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// SSEManager owns the connected-client set + the broadcast fan-out. One
// per process (use DefaultSSEManager() to fetch the package-level handle).
// Pure Go (no framework dependency) so the same code works under
// Fiber / Gin / Chi.
type SSEManager struct {
	mu      sync.RWMutex
	clients map[chan string]bool
}

var (
	defaultSSEOnce sync.Once
	defaultSSEMgr  *SSEManager
)

// SetDefaultSSEManager wires the package-level SSEManager. Call once during boot.
func SetDefaultSSEManager(m *SSEManager) {
	defaultSSEOnce.Do(func() { defaultSSEMgr = m })
}

// DefaultSSEManager returns the package-level handle (nil until
// SetDefaultSSEManager is called).
func DefaultSSEManager() *SSEManager { return defaultSSEMgr }

// NewSSEManager constructs an empty SSEManager.
func NewSSEManager() *SSEManager {
	return &SSEManager{clients: make(map[chan string]bool)}
}

// SSEStreamHandler is the GET endpoint a browser connects to with
// `new EventSource("/api/events/stream")`. It registers the connection with
// the manager, then loops on the per-client channel, writing each message
// as `data: <payload>\n\n` (the SSE wire format) + flushing via the
// http.Flusher interface.
//
//	GET /api/events/stream
func SSEStreamHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Transfer-Encoding", "chunked")

	// http.Flusher lets us flush each SSE message immediately. If the
	// ResponseWriter doesn't support flushing, fall back to default
	// buffering (which won't stream — the client won't see events until
	// the buffer fills or the handler returns).
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":"streaming_not_supported"}`, http.StatusInternalServerError)
		return
	}

	mgr := DefaultSSEManager()
	if mgr == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "sse_manager_not_initialized"})
		return
	}

	msgChan := make(chan string, 16)
	mgr.register(msgChan)
	defer mgr.unregister(msgChan)

	// Loop: read from msgChan + write SSE event. Exit when the client
	// disconnects (r.Context().Done()) or the channel closes.
	for {
		select {
		case msg, ok := <-msgChan:
			if !ok {
				return // channel closed
			}
			// SSE wire format: "data: <payload>\n\n"
			_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		case <-r.Context().Done():
			// client disconnected — stop streaming.
			return
		}
	}
}

// BroadcastSSE fans out an event+data pair to every connected client.
// Non-blocking: any client whose channel is full is skipped.
func (m *SSEManager) BroadcastSSE(event string, data string) {
	msg := fmt.Sprintf(`{"event":"%s","data":%s,"time":%d}`, event, data, time.Now().Unix())
	m.mu.RLock()
	defer m.mu.RUnlock()
	for client := range m.clients {
		select {
		case client <- msg:
		default:
			// channel full — drop the message for this client
		}
	}
}

// BroadcastSSE is the package-level shortcut. Returns false when no
// manager is wired.
func BroadcastSSE(event string, data string) bool {
	mgr := DefaultSSEManager()
	if mgr == nil {
		return false
	}
	mgr.BroadcastSSE(event, data)
	return true
}

// register / unregister — internal client lifecycle helpers.
func (m *SSEManager) register(ch chan string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clients[ch] = true
}

func (m *SSEManager) unregister(ch chan string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.clients[ch]; ok {
		delete(m.clients, ch)
		close(ch)
	}
}

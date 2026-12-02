package handlers

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// SSEManager owns the connected-client set + the broadcast fan-out. One
// per process (use DefaultSSEManager() to fetch the package-level handle).
// The struct is pure Go (no gin dependency) so the same code works under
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
// SetDefaultSSEManager is called). The cron / queue / webhook handlers all
// use this to broadcast events when their work is done.
func DefaultSSEManager() *SSEManager { return defaultSSEMgr }

// NewSSEManager constructs an empty SSEManager. Wire it once during boot:
//
//	handlers.SetDefaultSSEManager(handlers.NewSSEManager())
func NewSSEManager() *SSEManager {
	return &SSEManager{clients: make(map[chan string]bool)}
}

// SSEStreamHandler is the GET endpoint a browser connects to with
// `new EventSource("/api/events/stream")`. It registers the connection with
// the manager, then loops on the per-client channel using gin's c.Stream().
//
//	GET /api/events/stream
func SSEStreamHandler(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Transfer-Encoding", "chunked")

	mgr := DefaultSSEManager()
	if mgr == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "sse_manager_not_initialized"})
		return
	}

	msgChan := make(chan string, 16)
	mgr.register(msgChan)
	defer mgr.unregister(msgChan)

	// gin's c.Stream() takes a callback that returns bool (true = continue).
	// Each call writes one SSE event. The callback blocks on the channel
	// until either a message arrives OR the client disconnects (gin
	// detects disconnect via the request context being cancelled).
	c.Stream(func(w io.Writer) bool {
		select {
		case msg, ok := <-msgChan:
			if !ok {
				return false // channel closed — stop streaming
			}
			// SSE wire format: "data: <payload>\n\n"
			c.SSEvent("message", msg)
			// Write the explicit "data: ..." line so the payload matches
			// the Fiber variant's wire format (gin's c.SSEvent wraps the
			// message in "event:message\ndata:<json>\n\n"; for parity
			// with the Fiber template's raw "data: <payload>\n\n", we
			// also write the raw line via c.Writer).
			_, _ = fmt.Fprintf(c.Writer, "data: %s\n\n", msg)
			c.Writer.Flush()
			return true
		case <-c.Request.Context().Done():
			// client disconnected — stop the stream.
			return false
		}
	})
}

// BroadcastSSE fans out an event+data pair to every connected client.
// Non-blocking: any client whose channel is full is skipped (a slow
// consumer shouldn't block the producer). The payload is JSON-encoded as
// `{"event":"<event>","data":<data>,"time":<unix>}`.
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

// BroadcastSSE is the package-level shortcut. Resolves the default
// manager (the one wired by SetDefaultSSEManager during boot) and fans out.
// Returns false when no manager is wired (so the caller can skip work).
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

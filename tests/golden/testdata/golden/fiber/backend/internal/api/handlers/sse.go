package handlers

import (
	"bufio"
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

// SSEManager owns the connected-client set + the broadcast fan-out. One
// per process (use DefaultSSEManager() to fetch the package-level handle).
// The struct exists so multiple test runs don't share state the way the
// original Python's global map did.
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
// the manager, then loops on the per-client channel. Each message is
// written as `data: <payload>\n\n` (the SSE wire format).
//
//	GET /api/events/stream
func SSEStreamHandler(c fiber.Ctx) error {
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("Transfer-Encoding", "chunked")

	mgr := DefaultSSEManager()
	if mgr == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "sse_manager_not_initialized"})
	}

	msgChan := make(chan string, 16)
	mgr.register(msgChan)
	defer mgr.unregister(msgChan)

	c.SendStreamWriter(func(w *bufio.Writer) {
		for {
			msg, ok := <-msgChan
			if !ok {
				return
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			if err := w.Flush(); err != nil {
				return
			}
		}
	})

	return nil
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

// fasthttp alias — used by fiber's SetBodyStreamWriter signature; kept so
// the import doesn't get pruned if a downstream linter rewrites the
// callback type aliasing.
var _ = fasthttp.StatusRequestTimeout

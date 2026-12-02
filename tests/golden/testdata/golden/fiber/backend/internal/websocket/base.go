package websocket

import (
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/contrib/v3/websocket"
)

// WSWriter is the minimal interface required by our hubs.
type WSWriter interface {
	WriteJSON(v interface{}) error
	WriteMessage(messageType int, data []byte) error
	ReadJSON(v interface{}) error
	SetPingHandler(h func(appData string) error)
	SetPongHandler(h func(appData string) error)
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
	Locals(key string, value ...interface{}) interface{}
	Close() error
}

type SafeConn struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func NewSafeConn(c *websocket.Conn) *SafeConn {
	return &SafeConn{conn: c}
}

func (s *SafeConn) WriteJSON(v interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.WriteJSON(v)
}
func (s *SafeConn) WriteMessage(t int, d []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.WriteMessage(t, d)
}
func (s *SafeConn) SetPingHandler(h func(string) error)           { s.conn.SetPingHandler(h) }
func (s *SafeConn) SetPongHandler(h func(string) error)           { s.conn.SetPongHandler(h) }
func (s *SafeConn) SetReadDeadline(t time.Time) error             { return s.conn.SetReadDeadline(t) }
func (s *SafeConn) SetWriteDeadline(t time.Time) error            { return s.conn.SetWriteDeadline(t) }
func (s *SafeConn) Locals(k string, v ...interface{}) interface{} { return s.conn.Locals(k, v...) }
func (s *SafeConn) ReadJSON(v interface{}) error                  { return s.conn.ReadJSON(v) }
func (s *SafeConn) Close() error                                  { return s.conn.Close() }

type StatusUpdate struct {
	UserID   string `json:"user_id"`
	IsOnline bool   `json:"is_online"`
}

type UserConn struct {
	UserID string
	Conn   WSWriter
}

func AuthenticateDedicatedWS(c *websocket.Conn) (string, error) {
	// *websocket.Conn is not a fiber.Ctx — it exposes its own Locals(key)
	// (copied from the upgrade request), so read the auth value directly.
	if v, _ := c.Locals("user_id").(string); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("no authenticated user_id found on connection")
}

func GetUserRole(c *websocket.Conn) string {
	if r, _ := c.Locals("role").(string); r != "" {
		return r
	}
	return "user"
}

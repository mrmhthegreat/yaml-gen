package websocket

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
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
func (s *SafeConn) SetPingHandler(h func(string) error) { s.conn.SetPingHandler(h) }
func (s *SafeConn) SetPongHandler(h func(string) error) { s.conn.SetPongHandler(h) }
func (s *SafeConn) SetReadDeadline(t time.Time) error   { return s.conn.SetReadDeadline(t) }
func (s *SafeConn) SetWriteDeadline(t time.Time) error  { return s.conn.SetWriteDeadline(t) }
func (s *SafeConn) ReadJSON(v interface{}) error        { return s.conn.ReadJSON(v) }
func (s *SafeConn) Close() error                        { return s.conn.Close() }

type StatusUpdate struct {
	UserID   string `json:"user_id"`
	IsOnline bool   `json:"is_online"`
}

type UserConn struct {
	UserID string
	Conn   WSWriter
}

// AuthenticateDedicatedWS reads the authenticated user_id from the REQUEST
// context — chi/net-http has no fiber-style conn.Locals; the auth middleware
// stores the value in r.Context() BEFORE the websocket upgrade happens.
func AuthenticateDedicatedWS(r *http.Request) (string, error) {
	if v, ok := r.Context().Value("user_id").(string); ok && v != "" {
		return v, nil
	}
	return "", fmt.Errorf("no authenticated user_id found on connection")
}

// GetUserRole reads the role from the request context (set by the auth
// middleware before the upgrade).
func GetUserRole(r *http.Request) string {
	if role, ok := r.Context().Value("role").(string); ok && role != "" {
		return role
	}
	return "user"
}

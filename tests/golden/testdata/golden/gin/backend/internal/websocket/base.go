package websocket

import (
	"fmt"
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

// AuthenticateDedicatedWS validates the user_id the gin route closure
// extracted from the gin context (gorilla's *websocket.Conn has no
// Locals/MustGet — auth lives in the gin context BEFORE the upgrade).
func AuthenticateDedicatedWS(userID string) (string, error) {
	if userID != "" {
		return userID, nil
	}
	return "", fmt.Errorf("no authenticated user_id found on connection")
}

// GetUserRole normalises the role the route closure extracted from the gin
// context ("" → default role).
func GetUserRole(role string) string {
	if role != "" {
		return role
	}
	return "user"
}

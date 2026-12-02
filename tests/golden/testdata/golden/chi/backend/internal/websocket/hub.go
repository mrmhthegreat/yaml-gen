package websocket

import (
	"fmt"
	"log"
	"sync"
	"time"

	notifpkg "sandbox/shared/notification"
)

// WebSocketHub manages all WebSocket connections and broadcasting.
type WebSocketHub struct {
	admins               map[string]WSWriter
	users                map[string]WSWriter
	moderators           map[string]WSWriter
	registerAdmins       chan *UserConn
	unregisterAdmins     chan *UserConn
	registerUsers        chan *UserConn
	unregisterUsers      chan *UserConn
	registerModerators   chan *UserConn
	unregisterModerators chan *UserConn
	broadcastAdmin       chan interface{}
	broadcastModerator   chan interface{}
	broadcastUser        chan interface{}
	broadcastStatus      chan StatusUpdate
	broadcastNotify      chan map[string]interface{}
	mu                   sync.RWMutex
}

// Hub is the singleton unified hub instance.
var Hub = WebSocketHub{
	admins:               make(map[string]WSWriter),
	users:                make(map[string]WSWriter),
	moderators:           make(map[string]WSWriter),
	registerAdmins:       make(chan *UserConn),
	unregisterAdmins:     make(chan *UserConn),
	registerUsers:        make(chan *UserConn),
	unregisterUsers:      make(chan *UserConn),
	registerModerators:   make(chan *UserConn),
	unregisterModerators: make(chan *UserConn),
	broadcastAdmin:       make(chan interface{}, 100),
	broadcastModerator:   make(chan interface{}, 100),
	broadcastUser:        make(chan interface{}, 100),
	broadcastStatus:      make(chan StatusUpdate, 50),
	broadcastNotify:      make(chan map[string]interface{}, 200),
}

func (h *WebSocketHub) Run() {
	for {
		select {
		case userConn := <-h.registerAdmins:
			h.mu.Lock()
			h.admins[userConn.UserID] = userConn.Conn
			h.mu.Unlock()
			go h.BroadcastStatus(userConn.UserID, true)
		case userConn := <-h.unregisterAdmins:
			h.mu.Lock()
			if conn, ok := h.admins[userConn.UserID]; ok && conn == userConn.Conn {
				delete(h.admins, userConn.UserID)
				conn.Close()
				go h.BroadcastStatus(userConn.UserID, false)
			}
			h.mu.Unlock()
		case userConn := <-h.registerUsers:
			h.mu.Lock()
			h.users[userConn.UserID] = userConn.Conn
			h.mu.Unlock()
			go h.BroadcastStatus(userConn.UserID, true)
		case userConn := <-h.unregisterUsers:
			h.mu.Lock()
			if conn, ok := h.users[userConn.UserID]; ok && conn == userConn.Conn {
				delete(h.users, userConn.UserID)
				conn.Close()
				go h.BroadcastStatus(userConn.UserID, false)
			}
			h.mu.Unlock()
		case userConn := <-h.registerModerators:
			h.mu.Lock()
			h.moderators[userConn.UserID] = userConn.Conn
			h.mu.Unlock()
			go h.BroadcastStatus(userConn.UserID, true)
		case userConn := <-h.unregisterModerators:
			h.mu.Lock()
			if conn, ok := h.moderators[userConn.UserID]; ok && conn == userConn.Conn {
				delete(h.moderators, userConn.UserID)
				conn.Close()
				go h.BroadcastStatus(userConn.UserID, false)
			}
			h.mu.Unlock()
		case msg := <-h.broadcastAdmin:
			h.mu.RLock()
			for _, conn := range h.users {
				_ = conn.WriteJSON(msg)
			}
			h.mu.RUnlock()
		case msg := <-h.broadcastModerator:
			h.mu.RLock()
			for _, conn := range h.users {
				_ = conn.WriteJSON(msg)
			}
			h.mu.RUnlock()
		case msg := <-h.broadcastUser:
			h.mu.RLock()
			for _, conn := range h.users {
				_ = conn.WriteJSON(msg)
			}
			h.mu.RUnlock()
		case status := <-h.broadcastStatus:
			h.mu.RLock()
			for _, conn := range h.admins {
				_ = conn.WriteJSON(map[string]interface{}{
					"type":      "status_update",
					"user_id":   status.UserID,
					"is_online": status.IsOnline,
				})
			}
			h.mu.RUnlock()
		case notif := <-h.broadcastNotify:
			h.mu.RLock()
			userID, _ := notif["user_id"].(string)
			if userID != "" {
				if conn, online := h.users[userID]; online {
					_ = conn.WriteJSON(map[string]interface{}{"type": "notification", "data": notif})
				}
			} else {
				for _, conn := range h.admins {
					_ = conn.WriteJSON(map[string]interface{}{"type": "notification", "data": notif})
				}
			}
			h.mu.RUnlock()
		}
	}
}
func (h *WebSocketHub) BroadcastStatus(userID string, isOnline bool) {
	select {
	case h.broadcastStatus <- StatusUpdate{UserID: userID, IsOnline: isOnline}:
	case <-time.After(100 * time.Millisecond):
		log.Printf("Dropped status update for user %v (channel full)", userID)
	}
}

func IsUserOnline(userID string) bool {
	Hub.mu.RLock()
	defer Hub.mu.RUnlock()
	if _, ok := Hub.admins[userID]; ok {
		return true
	}
	if _, ok := Hub.users[userID]; ok {
		return true
	}
	if _, ok := Hub.moderators[userID]; ok {
		return true
	}
	return false
}

// BroadcastToStaff sends to all non-default (staff) role pools.
func (h *WebSocketHub) BroadcastToStaff(msg interface{}) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, conn := range h.admins {
		_ = conn.WriteJSON(msg)
	}
	for _, conn := range h.moderators {
		_ = conn.WriteJSON(msg)
	}
}

// BroadcastAll sends to every connected client across all pools.
func (h *WebSocketHub) BroadcastAll(msg interface{}) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, conn := range h.admins {
		_ = conn.WriteJSON(msg)
	}
	for _, conn := range h.users {
		_ = conn.WriteJSON(msg)
	}
	for _, conn := range h.moderators {
		_ = conn.WriteJSON(msg)
	}
}

// BroadcastToUser sends to a specific user ID (searches all user_id pools).
func (h *WebSocketHub) BroadcastToUser(userID string, msg interface{}) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if conn, online := h.admins[userID]; online {
		_ = conn.WriteJSON(msg)
		return
	}
	if conn, online := h.users[userID]; online {
		_ = conn.WriteJSON(msg)
		return
	}
	if conn, online := h.moderators[userID]; online {
		_ = conn.WriteJSON(msg)
		return
	}
}

// StartHub starts the unified hub's event loop.
func StartHub() {
	notifpkg.WsBroadcastHook = func(userID string, msg map[string]interface{}) {
		Hub.BroadcastToUser(userID, msg)
	}
	notifpkg.IsUserOnlineHook = IsUserOnline
	go Hub.Run()
	_ = fmt.Sprintf // keep import
}

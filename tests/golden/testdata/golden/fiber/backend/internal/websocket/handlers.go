package websocket

import (
	"context"
	"log"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"

	"sandbox/shared/db"
	notifpkg "sandbox/shared/notification"
	repopkg "sandbox/shared/repository"
)

// WSHandler holds the sqlc Store and provides WebSocket handler methods.
// The Store is passed from the route registration — NO GORM, NO context helper.
type WSHandler struct {
	Store *repopkg.Store
}

// NewWSHandler creates a new WSHandler with the given Store.
func NewWSHandler(store *repopkg.Store) *WSHandler {
	return &WSHandler{Store: store}
}

// UnifiedWebSocketHandler handles all real-time connections via a single multiplexed endpoint.
func (h *WSHandler) UnifiedWebSocketHandler(c *websocket.Conn) {
	userID, err := AuthenticateDedicatedWS(c)
	if err != nil {
		_ = c.WriteJSON(fiber.Map{"error": err.Error()})
		c.Close()
		return
	}
	role := GetUserRole(c)
	safeConn := NewSafeConn(c)
	_ = role

	// Register to default pool (user_id keyed).
	userConn := &UserConn{UserID: userID, Conn: safeConn}
	Hub.registerUsers <- userConn
	defer func() { Hub.unregisterUsers <- userConn }()
	if role == "admin" {
		nc := &UserConn{UserID: userID, Conn: safeConn}
		Hub.registerAdmins <- nc
		defer func() { Hub.unregisterAdmins <- nc }()
	}
	if role == "moderator" {
		nc := &UserConn{UserID: userID, Conn: safeConn}
		Hub.registerModerators <- nc
		defer func() { Hub.unregisterModerators <- nc }()
	}
	Hub.BroadcastStatus(userID, true)
	ctx := context.Background()

	for {
		var msg map[string]interface{}
		if err := safeConn.ReadJSON(&msg); err != nil {
			break
		}
		eventType, ok := msg["type"].(string)
		if !ok {
			continue
		}

		switch eventType {
		case "message_sent":
			h.handleChatMessage(ctx, msg, userID, safeConn)
		case "game_move":
			// TODO: call handleGameMove(msg, userID, safeConn)
		case "metric_update":
			// TODO: call handleMetricUpdate(msg, userID, safeConn)
		case "location_update":
			// TODO: call handleLocationUpdate(msg, userID, safeConn)
		case "system_alert":
			h.handleGenericEvent(ctx, "system_alert", msg, userID, safeConn)
		default:
			log.Printf("Unknown WebSocket event type: %s", eventType)
			_ = safeConn.WriteJSON(fiber.Map{"error": "unknown_event_type", "type": eventType})
		}
	}
	Hub.BroadcastStatus(userID, false)
}

// handleChatMessage handles a chat message event via the sqlc Store (no GORM).
func (h *WSHandler) handleChatMessage(ctx context.Context, msg map[string]interface{}, userID string, conn WSWriter) {
	// Extract conversation ID — DYNAMIC type derived from the chat table's PK column.
	conversationID, _ := msg["conversation_id"].(string)
	if conversationID == "" {
		_ = conn.WriteJSON(fiber.Map{"error": "conversation_id is required"})
		return
	}
	content, _ := msg["content"].(string)
	if content == "" {
		_ = conn.WriteJSON(fiber.Map{"error": "content is required"})
		return
	}

	// Fetch the conversation via sqlc Store (not GORM).
	conversation, err := h.Store.ChatGetConversation(ctx, conversationID)
	if err != nil {
		log.Printf("Conversation %s not found", conversationID)
		_ = conn.WriteJSON(fiber.Map{"error": "conversation not found"})
		return
	}

	// Ownership check.
	isParticipant := conversation.UserID == userID
	if conversation.ReceiverID != nil && *conversation.ReceiverID == userID {
		isParticipant = true
	}
	if !isParticipant {
		_ = conn.WriteJSON(fiber.Map{"error": "unauthorized"})
		return
	}

	// Determine sender type.
	senderType := "user"
	if role, ok := msg["role"].(string); ok && role != "" && role != "user" {
		senderType = "admin"
	}

	// Create the message via sqlc Store.
	createParams := db.ChatCreateMessageParams{
		ConversationID: conversationID,
		SenderID:       userID,
		SenderType:     senderType,
		Content:        content,
	}
	createdMsg, err := h.Store.ChatCreateMessage(ctx, createParams)
	if err != nil {
		log.Println("Error creating chat message:", err)
		_ = conn.WriteJSON(fiber.Map{"error": "failed to create message"})
		return
	}

	// Touch the conversation (update last_message + updated_at).
	_ = h.Store.ChatTouchConversation(ctx, db.ChatTouchConversationParams{
		ID:          conversationID,
		LastMessage: content,
	})

	// Broadcast to the other participant.
	Hub.BroadcastToUser(conversation.UserID, map[string]interface{}{
		"type":    "message_sent",
		"message": createdMsg,
	})
	if conversation.ReceiverID != nil {
		Hub.BroadcastToUser(*conversation.ReceiverID, map[string]interface{}{
			"type":    "message_sent",
			"message": createdMsg,
		})
	}
	// Trigger notification.
	triggerData := map[string]interface{}{
		"conversation_id": conversationID,
		"user_id":         userID,
		"content":         content,
	}
	if conversation.ReceiverID != nil {
		triggerData["receiver_id"] = *conversation.ReceiverID
	}
	notifpkg.TriggerNotification(h.Store, "message_sent", triggerData)

	_ = conn.WriteJSON(fiber.Map{
		"success": true,
		"message": createdMsg,
	})
}

// handleGenericEvent handles generic (non-chat) events.
func (h *WSHandler) handleGenericEvent(ctx context.Context, eventType string, msg map[string]interface{}, userID string, conn WSWriter) {
	log.Printf("Generic event '%s' from user %v", eventType, userID)
	msg["type"] = eventType
	msg["sender_id"] = userID
	_ = ctx
	if eventType == "system_alert" {
		Hub.BroadcastToStaff(msg)
		_ = conn.WriteJSON(fiber.Map{"success": true, "event": "system_alert"})
		return
	}

	_ = conn.WriteJSON(fiber.Map{
		"success": true,
		"event":   eventType,
		"note":    "Event received but no specific handler configured",
	})
}

// keep sonic import alive (used by hub.go for JSON marshaling)
var _ = sonic.Marshal
var _ = time.Now

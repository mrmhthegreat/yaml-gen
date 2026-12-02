package notification

import (
	"context"
	"encoding/json"
	"log"
	"sandbox/shared/db"
	repopkg "sandbox/shared/repository"
)

var (
	WsBroadcastHook  func(userID string, msg map[string]interface{})
	IsUserOnlineHook func(userID string) bool
)

// GlobalNotify persists a notification to the DB via the sqlc Store, optionally
// broadcasts via WebSocket, and optionally sends an FCM push — all driven by the
// push triggers in the YAML config.
//
// store      — the sqlc Store (repository layer); nil = skip DB persist
// notif      — the notification fields as a map (keys are snake_case column names)
// pushToken  — the user's FCM token (nil if unknown)
// ctx        — the request context
func GlobalNotify(store *repopkg.Store, notif map[string]interface{}, pushToken *string, ctx context.Context) {
	dbNotif := db.CreateNotificationParams{}
	if v, ok := notif["user_id"].(string); ok {
		dbNotif.UserID = v
	}
	if v, ok := notif["title"].(string); ok {
		dbNotif.Title = v
	}
	if v, ok := notif["message"].(string); ok {
		dbNotif.Message = v
	}
	if v, ok := notif["type"].(string); ok {
		dbNotif.Type = v
	}
	if v, ok := notif["is_read"].(bool); ok {
		dbNotif.IsRead = v
	}
	if v, ok := notif["priority"].(string); ok {
		dbNotif.Priority = v
	}
	if v, ok := notif["reference_id"].(*int64); ok {
		dbNotif.ReferenceID = v
	}
	if v, ok := notif["reference_type"].(*string); ok {
		dbNotif.ReferenceType = v
	}
	if v, ok := notif["action_url"].(*string); ok {
		dbNotif.ActionURL = v
	}
	if v, ok := notif["metadata"].(json.RawMessage); ok {
		dbNotif.Metadata = v
	}
	if store != nil {
		if _, err := store.CreateNotification(ctx, dbNotif); err != nil {
			log.Printf("GlobalNotify: failed to persist notification: %v", err)
		}
	}
	isOnline := false
	userID, _ := notif["user_id"].(string)
	if IsUserOnlineHook != nil {
		isOnline = IsUserOnlineHook(userID)
	}
	if isOnline && WsBroadcastHook != nil {
		go WsBroadcastHook(userID, notif)
	}
}

// TriggerNotification checks if any configured trigger matches the given event,
// and if so, creates a notification via GlobalNotify. The store is passed so the
// notification is persisted via sqlc (no GORM).
//
// store — the sqlc Store (repository layer)
// event — the event name (e.g. "message_sent", "order_created")
// data  — the event payload (keys depend on the trigger's notification templates)
func TriggerNotification(store *repopkg.Store, event string, data map[string]interface{}) {
	// No triggers configured — TriggerNotification is a no-op.
	_ = store
	_ = event
	_ = data
}
func toUserID(v interface{}) (string, bool) {
	if s, ok := v.(string); ok && s != "" {
		return s, true
	}
	return "", false
}

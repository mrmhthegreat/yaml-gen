package response

import (
	"encoding/json"

	"sandbox/shared/db"
)

const notifTimeLayout = "2006-01-02 15:04:05"

type NotificationResponse struct {
	ID            int64           `json:"id"`
	UserID        string          `json:"user_id"`
	Title         string          `json:"title"`
	Message       string          `json:"message"`
	Type          string          `json:"type"`
	IsRead        bool            `json:"is_read"`
	Priority      string          `json:"priority"`
	ReferenceID   *int64          `json:"reference_id,omitempty"`
	ReferenceType *string         `json:"reference_type,omitempty"`
	ActionURL     *string         `json:"action_url,omitempty"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
}

type NotificationListResponse struct {
	Notifications []NotificationResponse `json:"notifications"`
	HasMore       bool                   `json:"has_more"`
}

func ToNotificationResponse(m db.Notification) NotificationResponse {
	return NotificationResponse{
		ID:            m.ID,
		UserID:        m.UserID,
		Title:         m.Title,
		Message:       m.Message,
		Type:          m.Type,
		IsRead:        m.IsRead,
		Priority:      m.Priority,
		ReferenceID:   m.ReferenceID,
		ReferenceType: m.ReferenceType,
		ActionURL:     m.ActionURL,
		Metadata:      m.Metadata,
		CreatedAt:     m.CreatedAt.Format(notifTimeLayout),
		UpdatedAt:     m.UpdatedAt.Format(notifTimeLayout),
	}
}

func ConvertToNotificationResponse(m *db.Notification) NotificationResponse {
	if m == nil {
		return NotificationResponse{}
	}
	return ToNotificationResponse(*m)
}

func ConvertToNotificationResponses(ms []db.Notification) []NotificationResponse {
	resps := make([]NotificationResponse, len(ms))
	for i := range ms {
		resps[i] = ConvertToNotificationResponse(&ms[i])
	}
	return resps
}

var _ = json.Marshal // kept for future jsonb passthrough

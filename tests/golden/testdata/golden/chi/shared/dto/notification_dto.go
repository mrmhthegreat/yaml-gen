package dto

import (
	"encoding/json"
	"sandbox/shared/db"
)

type CreateNotificationRequest struct {
	Title         string          `json:"title"`
	Message       string          `json:"message"`
	Type          string          `json:"type"`
	IsRead        bool            `json:"is_read"`
	Priority      string          `json:"priority"`
	ReferenceID   *int64          `json:"reference_id,omitempty"`
	ReferenceType *string         `json:"reference_type,omitempty"`
	ActionURL     *string         `json:"action_url,omitempty"`
	Metadata      json.RawMessage `json:"metadata"`
}

func (r *CreateNotificationRequest) Params(userID string) db.CreateNotificationParams {
	return db.CreateNotificationParams{
		UserID:        userID,
		Title:         r.Title,
		Message:       r.Message,
		Type:          r.Type,
		IsRead:        r.IsRead,
		Priority:      r.Priority,
		ReferenceID:   r.ReferenceID,
		ReferenceType: r.ReferenceType,
		ActionURL:     r.ActionURL,
		Metadata:      r.Metadata,
	}
}

type MarkNotificationReadRequest struct {
	ID int64 `json:"id"`
}

type BulkMarkReadRequest struct {
	IDs []int64 `json:"ids"`
}

type DeleteNotificationsRequest struct {
	IDs []int64 `json:"ids"`
}

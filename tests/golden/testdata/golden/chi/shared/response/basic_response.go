package response

import "time"

// SuccessResponse is a generic success response
type SuccessResponse struct {
	Status  string      `json:"status"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// ErrorResponse is a generic error response
type ErrorResponse struct {
	Error   string       `json:"error"`
	Message *string      `json:"message,omitempty"`
	Details *interface{} `json:"details,omitempty"`
}

// formatTime returns an ISO 8601 formatted string
func formatTime(t time.Time) string {
	return t.Format(time.RFC3339)
}

// formatTimePtr returns an ISO 8601 formatted string for a pointer, nil-safe
func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}

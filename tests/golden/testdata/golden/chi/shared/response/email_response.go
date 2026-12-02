package response

import (
	"sandbox/shared/db"
)

const emailTimeLayout = "2006-01-02 15:04:05"

// EmailResponse represents an email message in API responses.
//
// Same convention as the model response template: time fields become formatted strings,
// jsonb fields (if any) pass through as json.RawMessage, nullable fields get ,omitempty.
type EmailResponse struct {
	ID          int64   `json:"id"`
	MessageID   string  `json:"message_id"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Subject     string  `json:"subject"`
	Body        string  `json:"body"`
	Direction   string  `json:"direction"`
	Status      string  `json:"status"`
	IsHTML      bool    `json:"is_html"`
	IsStarred   bool    `json:"is_starred"`
	IsImportant bool    `json:"is_important"`
	UserID      *string `json:"user_id,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// EmailListData is a paginated page of emails.
type EmailListData struct {
	Emails     []EmailResponse `json:"emails"`
	TotalCount int64           `json:"total_count"`
	Offset     int             `json:"offset"`
	Limit      int             `json:"limit"`
}

// ToEmailResponse converts a sqlc email row into a typed EmailResponse.
//
// Time fields are formatted with emailTimeLayout (nil *time.Time → nil *string).
// JSONB fields are passed through as json.RawMessage — already valid JSON.
func ToEmailResponse(m db.EmailMessage) EmailResponse {
	out := EmailResponse{
		ID:          m.ID,
		MessageID:   m.MessageID,
		From:        m.From,
		To:          m.To,
		Subject:     m.Subject,
		Body:        m.Body,
		Direction:   m.Direction,
		Status:      m.Status,
		IsHTML:      m.IsHTML,
		IsStarred:   m.IsStarred,
		IsImportant: m.IsImportant,
		UserID:      m.UserID,
		CreatedAt:   m.CreatedAt.Format(emailTimeLayout),
		UpdatedAt:   m.UpdatedAt.Format(emailTimeLayout),
	}
	return out
}

// ConvertToEmailResponse is the pointer form of ToEmailResponse (nil gives the zero value).
func ConvertToEmailResponse(m *db.EmailMessage) EmailResponse {
	if m == nil {
		return EmailResponse{}
	}
	return ToEmailResponse(*m)
}

// ConvertToEmailListResponses converts email rows.
func ConvertToEmailListResponses(ms []db.EmailMessage) []EmailResponse {
	resps := make([]EmailResponse, len(ms))
	for i := range ms {
		resps[i] = ConvertToEmailResponse(&ms[i])
	}
	return resps
}

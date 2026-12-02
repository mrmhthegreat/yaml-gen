package dto

import (
	"net/mail"
	"strings"

	"sandbox/shared/db"
)

// ComposeEmailRequest is the client payload for sending a new outbound email.
type ComposeEmailRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

func (r *ComposeEmailRequest) Validate() error {
	errs := FieldErrors{}
	if strings.TrimSpace(r.To) == "" {
		errs.Add("to", "is required")
	} else if _, err := mail.ParseAddress(r.To); err != nil {
		errs.Add("to", "must be a valid email address")
	}
	if strings.TrimSpace(r.Subject) == "" {
		errs.Add("subject", "is required")
	}
	if strings.TrimSpace(r.Message) == "" {
		errs.Add("message", "is required")
	}
	return errs.OrNil()
}

// Params builds the sqlc insert params for db.EmailCreate. userID comes from the auth claim.
func (r *ComposeEmailRequest) Params(from string, userID *string) db.EmailCreateParams {
	return db.EmailCreateParams{
		From:      from,
		To:        r.To,
		Subject:   r.Subject,
		Body:      r.Message,
		Direction: "outbound",
		Status:    "sent",
		IsHTML:    false,
		UserID:    userID,
	}
}

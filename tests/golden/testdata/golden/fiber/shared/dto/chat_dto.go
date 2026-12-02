package dto

import (
	"strings"

	"sandbox/shared/db"
)

// SendMessageRequest is the client payload for sending a chat message.
type SendMessageRequest struct {
	Content        string `json:"content"`
	ConversationID string `json:"conversation_id"`
	ReceiverID     string `json:"receiver_id"`
}

// Validate checks the body.
func (r *SendMessageRequest) Validate() error {
	errs := FieldErrors{}
	if strings.TrimSpace(r.Content) == "" {
		errs.Add("content", "is required")
	}
	return errs.OrNil()
}

// Params builds the insert for db.ChatCreateMessage.
func (r SendMessageRequest) Params(conversationID string, senderID string, senderType string) db.ChatCreateMessageParams {
	return db.ChatCreateMessageParams{
		ConversationID: conversationID,
		SenderID:       senderID,
		SenderType:     senderType,
		Content:        strings.TrimSpace(r.Content),
	}
}

// NewConversationParams builds the insert for db.ChatCreateConversation, used
// when ConversationID is the zero value. receiverID is nil for support chat.
func (r SendMessageRequest) NewConversationParams(userID string, receiverID *string) db.ChatCreateConversationParams {
	return db.ChatCreateConversationParams{
		UserID:      userID,
		ReceiverID:  receiverID,
		LastMessage: strings.TrimSpace(r.Content),
	}
}

// MarkReadRequest is the payload for marking messages as read.
type MarkReadRequest struct {
	ConversationID string `json:"conversation_id"`
	Source         string `json:"source"`
}

func (r *MarkReadRequest) Validate() error {
	errs := FieldErrors{}
	if r.ConversationID == "" {
		errs.Add("conversation_id", "is required")
	}
	if r.Source != "user" && r.Source != "admin" {
		errs.Add("source", "must be one of: user, admin")
	}
	return errs.OrNil()
}

// Params builds the update for db.ChatMarkMessagesRead.
func (r MarkReadRequest) Params() db.ChatMarkMessagesReadParams {
	return db.ChatMarkMessagesReadParams{
		ConversationID: r.ConversationID,
		ReaderIsUser:   r.Source == "user",
	}
}

package response

import (
	"encoding/json"

	"sandbox/shared/db"
)

const chatTimeLayout = "2006-01-02 15:04:05"

// ConversationResponse represents a chat conversation in API responses.
type ConversationResponse struct {
	ID          string  `json:"id"`
	UserID      string  `json:"user_id"`
	ReceiverID  *string `json:"receiver_id,omitempty"`
	Status      string  `json:"status"`
	ConvType    string  `json:"conv_type"`
	IsReadOnly  bool    `json:"is_read_only"`
	LastMessage string  `json:"last_message"`
	Priority    string  `json:"priority"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`

	// Relations (embedded by the list query as JSON, no extra round trip)
	User     *UserResponse `json:"user,omitempty"`
	Receiver *UserResponse `json:"receiver,omitempty"`
}

// MessageResponse represents a single chat message in API responses.
type MessageResponse struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	SenderID       string `json:"sender_id"`
	SenderType     string `json:"sender_type"`
	Content        string `json:"content"`
	IsRead         bool   `json:"is_read"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

// UserResponse is the minimal user preview embedded in a conversation.
type UserResponse struct {
	ID       string `json:"id"`
	Fullname string `json:"fullname,omitempty"`
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
	IsOnline bool   `json:"is_online"`
}

// parseChatUser decodes the JSON user preview of a list row; null / invalid JSON gives nil.
func parseChatUser(raw []byte) *UserResponse {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var u UserResponse
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil
	}
	return &u
}

// ToConversationResponse converts a conversation table row (no user / receiver preview).
func ToConversationResponse(m db.Conversation) ConversationResponse {
	return ConversationResponse{
		ID:          m.ID,
		UserID:      m.UserID,
		ReceiverID:  m.ReceiverID,
		Status:      m.Status,
		ConvType:    m.ConvType,
		IsReadOnly:  m.IsReadOnly,
		LastMessage: m.LastMessage,
		Priority:    m.Priority,
		CreatedAt:   m.CreatedAt.Format(chatTimeLayout),
		UpdatedAt:   m.UpdatedAt.Format(chatTimeLayout),
	}
}

// ConvertToChatResponse is the pointer form of ToConversationResponse.
func ConvertToChatResponse(m *db.Conversation) ConversationResponse {
	if m == nil {
		return ConversationResponse{}
	}
	return ToConversationResponse(*m)
}

// ConvertToChatResponses converts conversation table rows.
func ConvertToChatResponses(ms []db.Conversation) []ConversationResponse {
	resps := make([]ConversationResponse, len(ms))
	for i := range ms {
		resps[i] = ConvertToChatResponse(&ms[i])
	}
	return resps
}

// ToConversationFromList converts a ChatListConversationsRow: the conversation plus its user / receiver preview.
func ToConversationFromList(r db.ChatListConversationsRow) ConversationResponse {
	return ConversationResponse{
		ID:          r.ID,
		UserID:      r.UserID,
		ReceiverID:  r.ReceiverID,
		Status:      r.Status,
		ConvType:    r.ConvType,
		IsReadOnly:  r.IsReadOnly,
		LastMessage: r.LastMessage,
		Priority:    r.Priority,
		CreatedAt:   r.CreatedAt.Format(chatTimeLayout),
		UpdatedAt:   r.UpdatedAt.Format(chatTimeLayout),
		User:        parseChatUser(r.User),
		Receiver:    parseChatUser(r.Receiver),
	}
}

// ConvertToChatListResponse is the pointer form of ToConversationFromList.
func ConvertToChatListResponse(r *db.ChatListConversationsRow) ConversationResponse {
	if r == nil {
		return ConversationResponse{}
	}
	return ToConversationFromList(*r)
}

// ConvertToChatListResponses converts ChatListConversations rows.
func ConvertToChatListResponses(rs []db.ChatListConversationsRow) []ConversationResponse {
	resps := make([]ConversationResponse, len(rs))
	for i := range rs {
		resps[i] = ConvertToChatListResponse(&rs[i])
	}
	return resps
}

// ToMessageResponse converts a message row.
func ToMessageResponse(m db.Message) MessageResponse {
	return MessageResponse{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		SenderID:       m.SenderID,
		SenderType:     m.SenderType,
		Content:        m.Content,
		IsRead:         m.IsRead,
		CreatedAt:      m.CreatedAt.Format(chatTimeLayout),
		UpdatedAt:      m.UpdatedAt.Format(chatTimeLayout),
	}
}

// ConvertToMessageResponse is the pointer form of ToMessageResponse.
func ConvertToMessageResponse(m *db.Message) MessageResponse {
	if m == nil {
		return MessageResponse{}
	}
	return ToMessageResponse(*m)
}

// ConvertToMessageResponses converts message rows.
func ConvertToMessageResponses(ms []db.Message) []MessageResponse {
	resps := make([]MessageResponse, len(ms))
	for i := range ms {
		resps[i] = ConvertToMessageResponse(&ms[i])
	}
	return resps
}

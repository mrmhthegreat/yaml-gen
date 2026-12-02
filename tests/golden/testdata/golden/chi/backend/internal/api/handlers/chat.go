package handlers

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	"sandbox/shared/db"
	dtopkg "sandbox/shared/dto"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
)

type ChatController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

// NewChatController creates a new ChatController
func NewChatController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *ChatController {
	return &ChatController{
		Store:       store,
		RBACService: rbacService,
	}
}

// chatRBACCheck checks if the current user has permission for the given endpoint.
// Returns true if access is granted, false otherwise.
func (h *ChatController) chatRBACCheck(r *http.Request, ctx context.Context, epName string, userID string) (bool, *string) {
	role := utilspkg.Locals[string](r, "role")
	hasRole := role != ""
	_ = hasRole

	// Look up the endpoint's resolved RBAC config.
	// The permission switch is precomputed by the generator:
	//   - bypass_role: skip the switch entirely
	//   - full_permissions: grant access without ownership scoping
	//   - own_permissions: grant access with ownership scoping (ownerIDPtr is set)
	//   - default: deny
	// This method is a stub — the actual per-endpoint RBAC is inlined by the template.
	return true, nil
}

// GetConversations returns paginated conversations for the authenticated user.
// @Summary  Get conversations for the authenticated user
// @Tags     Chat
// @Produce  json
// @Param    search    query  string  false  "Search term"
// @Param    status    query  string  false  "Filter by status"
// @Param    type      query  string  false  "Filter by conversation type"
// @Param    has_unread query bool   false  "Filter conversations with unread messages"
// @Param    offset    query  int     false  "Pagination offset"  default(0)
// @Param    limit     query  int     false  "Pagination limit"   default(20)
// @Success  200  {object}  map[string]interface{}
// @Router   /api/v1/chat/conversations [get]
func (h *ChatController) GetConversations(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	mode := strings.TrimSpace(utilspkg.Query[string](r, "type"))

	limit := utilspkg.Query[int](r, "limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := utilspkg.Query[int](r, "offset", 0)

	userIDParam := &userID
	// RBAC dynamic: if full access, leave user_id unset (admin view)
	userIDParam = nil // NULL = unscoped (admin) view

	statusParam := chatOptString(strings.TrimSpace(utilspkg.Query[string](r, "status")))
	convTypeParam := chatOptString(mode)
	searchParam := chatOptString(strings.TrimSpace(utilspkg.Query[string](r, "search")))

	var hasUnreadParam *bool
	if utilspkg.Query[string](r, "has_unread") != "" {
		hasUnread := utilspkg.Query[string](r, "has_unread") == "true"
		hasUnreadParam = &hasUnread
	}

	rows, err := h.Store.ChatListConversations(ctx, db.ChatListConversationsParams{
		UserID:    userIDParam,
		Status:    statusParam,
		ConvType:  convTypeParam,
		HasUnread: hasUnreadParam,
		Search:    searchParam,
		Lim:       int32(limit + 1),
		Off:       int32(offset),
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	chatResponses := resppkg.ConvertToChatListResponses(rows)
	utilspkg.JSON(w, http.StatusOK, map[string]any{
		"conversations": chatResponses,
		"has_more":      hasMore,
		"mode":          mode,
	})
	return
}

// GetConversation returns a single conversation by ID.
// @Summary  Get a single conversation by ID
// @Tags     Chat
// @Produce  json
// @Param    id  path  string  true  "Conversation ID"
// @Success  200  {object}  resppkg.ConversationResponse
// @Router   /api/v1/chat/conversations/{id} [get]
func (h *ChatController) GetConversation(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	convID := utilspkg.Param[string](r, "id")
	if convID == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_conversation_id")
		return
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		errorspkg.SendError(w, http.StatusNotFound, "conversation_not_found")
		return
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		errorspkg.SendError(w, http.StatusForbidden, "access_denied")
		return
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.ToConversationResponse(conversation))
	return
}

// GetUserChatHistory returns message history for a conversation.
// @Summary  Get message history for a conversation
// @Tags     Chat
// @Produce  json
// @Param    id      path   string  true   "Conversation ID"
// @Param    offset  query  int  false  "Pagination offset"  default(0)
// @Param    limit   query  int  false  "Pagination limit"   default(50)
// @Success  200  {object}  map[string]interface{}
// @Router   /api/v1/chat/conversations/{id}/messages [get]
func (h *ChatController) GetUserChatHistory(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	convID := utilspkg.Param[string](r, "id")
	if convID == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_conversation_id")
		return
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		errorspkg.SendError(w, http.StatusNotFound, "conversation_not_found")
		return
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		errorspkg.SendError(w, http.StatusForbidden, "access_denied")
		return
	}

	limit := utilspkg.Query[int](r, "limit", 50)
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := utilspkg.Query[int](r, "offset", 0)

	rows, err := h.Store.ChatListMessages(ctx, db.ChatListMessagesParams{
		ConversationID: convID,
		Lim:            int32(limit + 1),
		Off:            int32(offset),
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	utilspkg.JSON(w, http.StatusOK, map[string]any{
		"messages": resppkg.ConvertToMessageResponses(rows),
		"has_more": hasMore,
	})
	return
}

// SendUserMessage sends a message in a conversation.
// @Summary  Send a message in a conversation
// @Tags     Chat
// @Accept   json
// @Produce  json
// @Param    input  body   dtopkg.SendMessageRequest  true  "Message payload"
// @Success  201  {object}  resppkg.MessageResponse
// @Router   /api/v1/chat/conversations/{id}/messages [post]
func (h *ChatController) SendUserMessage(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	var req dtopkg.SendMessageRequest
	if err := utilspkg.BindBody(r, &req); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "content_cannot_be_empty")
		return
	}

	var conversation *db.Conversation
	var convID string
	var err error

	mode := strings.TrimSpace(utilspkg.Query[string](r, "type"))
	if mode == "" {
		if req.ReceiverID != "" {
			mode = "user_to_user"
		} else {
			mode = "support"
		}
	}

	if req.ConversationID != "" {
		var found db.Conversation
		found, err = h.Store.ChatGetConversation(ctx, req.ConversationID)
		conversation = &found
		if err != nil {
			errorspkg.SendError(w, http.StatusNotFound, "conversation_not_found")
			return
		}
		convID = req.ConversationID
		if mode != "" && conversation.ConvType != mode {
			errorspkg.SendError(w, http.StatusForbidden, "invalid_conversation_type_for_this_endpoint")
			return
		}
		hasAccess := conversation.UserID == userID ||
			(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
		if !hasAccess {
			errorspkg.SendError(w, http.StatusForbidden, "access_denied")
			return
		}
		if conversation.IsReadOnly {
			errorspkg.SendError(w, http.StatusForbidden, "this_conversation_is_read_only")
			return
		}
	} else {
		switch mode {
		case "support":
			conversation, convID, err = h.findOrCreateSupportConversation(ctx, userID)
		case "user_to_user":
			conversation, convID, err = h.findOrCreateUserConversation(ctx, userID, req.ReceiverID)
		default:
			errorspkg.SendError(w, http.StatusBadRequest, "unknown_chat_mode")
			return
		}
		if err != nil || conversation == nil {
			errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
			return
		}
	}

	// Auto-set conv_type if empty
	if conversation.ConvType == "" {
		_ = h.Store.ChatSetConvType(ctx, db.ChatSetConvTypeParams{
			ID:       convID,
			ConvType: mode,
		})
		conversation.ConvType = mode
	}

	senderType := "user"
	if mode == "support" {
		if role := utilspkg.Locals[string](r, "role"); role != "user" {
			senderType = "admin"
		}
	}

	msgParams := req.Params(convID, userID, senderType)
	createdMsg, err := h.Store.ChatCreateMessage(ctx, msgParams)
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}

	_ = h.Store.ChatTouchConversation(ctx, db.ChatTouchConversationParams{
		ID:          convID,
		LastMessage: strings.TrimSpace(req.Content),
	})

	utilspkg.JSON(w, http.StatusCreated, resppkg.ToMessageResponse(createdMsg))
	return
}

// MarkConversationAsRead marks all messages in a conversation as read.
// @Summary  Mark all messages in a conversation as read
// @Tags     Chat
// @Param    id  path  string  true  "Conversation ID"
// @Success  200  {object}  map[string]bool
// @Router   /api/v1/chat/conversations/{id}/read [post]
func (h *ChatController) MarkConversationAsRead(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	convID := utilspkg.Param[string](r, "id")
	if convID == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_conversation_id")
		return
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		errorspkg.SendError(w, http.StatusNotFound, "conversation_not_found")
		return
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		errorspkg.SendError(w, http.StatusForbidden, "access_denied")
		return
	}

	readerIsUser := true
	if role := utilspkg.Locals[string](r, "role"); role != "user" {
		readerIsUser = false
	}

	if err := h.Store.ChatMarkMessagesRead(ctx, db.ChatMarkMessagesReadParams{
		ConversationID: convID,
		ReaderIsUser:   readerIsUser,
	}); err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}

	utilspkg.JSON(w, http.StatusOK, map[string]any{"success": true})
	return
}

// CloseConversation closes a conversation.
// @Summary  Close a conversation
// @Tags     Chat
// @Param    id  path  string  true  "Conversation ID"
// @Success  200  {object}  map[string]bool
// @Router   /api/v1/chat/conversations/{id}/close [post]
func (h *ChatController) CloseConversation(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	convID := utilspkg.Param[string](r, "id")
	if convID == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_conversation_id")
		return
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		errorspkg.SendError(w, http.StatusNotFound, "conversation_not_found")
		return
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		errorspkg.SendError(w, http.StatusForbidden, "access_denied")
		return
	}

	_, err = h.Store.ChatUpdateConversationStatus(ctx, db.ChatUpdateConversationStatusParams{
		ID:     convID,
		Status: "closed",
	})
	if err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
		return
	}

	utilspkg.JSON(w, http.StatusOK, map[string]any{"success": true})
	return
}

// ── Private helpers ──────────────────────────────────────────────────────────

func (h *ChatController) findOrCreateSupportConversation(ctx context.Context, userID string) (*db.Conversation, string, error) {
	rows, err := h.Store.ChatListConversations(ctx, db.ChatListConversationsParams{
		UserID:   &userID,
		ConvType: chatOptString("support"),
		Status:   chatOptString("open"),
		Lim:      1,
		Off:      0,
	})
	if err == nil && len(rows) > 0 {
		conv := conversationFromListRow(rows[0])
		return conv, conv.ID, nil
	}
	conv, err := h.Store.ChatCreateConversation(ctx, db.ChatCreateConversationParams{
		UserID:   userID,
		Status:   "open",
		ConvType: "support",
	})
	if err != nil {
		return nil, "", err
	}
	return &conv, conv.ID, nil
}

func (h *ChatController) findOrCreateUserConversation(ctx context.Context, userID1 string, userID2 string) (*db.Conversation, string, error) {
	conv, err := h.Store.ChatGetConversationBetween(ctx, db.ChatGetConversationBetweenParams{
		UserA: userID1,
		UserB: userID2,
	})
	if err == nil {
		return &conv, conv.ID, nil
	}
	receiverID := userID2
	conv, err = h.Store.ChatCreateConversation(ctx, db.ChatCreateConversationParams{
		UserID:     userID1,
		ReceiverID: &receiverID,
		Status:     "open",
		ConvType:   "user_to_user",
	})
	if err != nil {
		return nil, "", err
	}
	return &conv, conv.ID, nil
}

// chatOptString maps "" to NULL for optional sqlc filters (*string params).
func chatOptString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// conversationFromListRow drops the preloaded user/receiver JSON from a
// list row, giving the plain conversation.
func conversationFromListRow(r db.ChatListConversationsRow) *db.Conversation {
	return &db.Conversation{
		ID: r.ID, UserID: r.UserID, ReceiverID: r.ReceiverID, Status: r.Status,
		ConvType: r.ConvType, IsReadOnly: r.IsReadOnly, LastMessage: r.LastMessage,
		Priority: r.Priority, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		DeletedAt: r.DeletedAt,
	}
}

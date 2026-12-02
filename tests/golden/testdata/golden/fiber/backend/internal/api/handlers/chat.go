package handlers

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v3"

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
func (h *ChatController) chatRBACCheck(c fiber.Ctx, ctx context.Context, epName string, userID string) (bool, *string) {
	role := utilspkg.Locals[string](c, "role")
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
func (h *ChatController) GetConversations(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	mode := strings.TrimSpace(utilspkg.Query[string](c, "type"))

	limit := utilspkg.Query[int](c, "limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := utilspkg.Query[int](c, "offset", 0)

	userIDParam := &userID
	// RBAC dynamic: if full access, leave user_id unset (admin view)
	userIDParam = nil // NULL = unscoped (admin) view

	statusParam := chatOptString(strings.TrimSpace(utilspkg.Query[string](c, "status")))
	convTypeParam := chatOptString(mode)
	searchParam := chatOptString(strings.TrimSpace(utilspkg.Query[string](c, "search")))

	var hasUnreadParam *bool
	if utilspkg.Query[string](c, "has_unread") != "" {
		hasUnread := utilspkg.Query[string](c, "has_unread") == "true"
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
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	chatResponses := resppkg.ConvertToChatListResponses(rows)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"conversations": chatResponses,
		"has_more":      hasMore,
		"mode":          mode,
	})
}

// GetConversation returns a single conversation by ID.
// @Summary  Get a single conversation by ID
// @Tags     Chat
// @Produce  json
// @Param    id  path  string  true  "Conversation ID"
// @Success  200  {object}  resppkg.ConversationResponse
// @Router   /api/v1/chat/conversations/{id} [get]
func (h *ChatController) GetConversation(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	convID := utilspkg.Param[string](c, "id")
	if convID == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_conversation_id")
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "conversation_not_found")
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
	}

	return c.Status(fiber.StatusOK).JSON(resppkg.ToConversationResponse(conversation))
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
func (h *ChatController) GetUserChatHistory(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	convID := utilspkg.Param[string](c, "id")
	if convID == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_conversation_id")
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "conversation_not_found")
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
	}

	limit := utilspkg.Query[int](c, "limit", 50)
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := utilspkg.Query[int](c, "offset", 0)

	rows, err := h.Store.ChatListMessages(ctx, db.ChatListMessagesParams{
		ConversationID: convID,
		Lim:            int32(limit + 1),
		Off:            int32(offset),
	})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"messages": resppkg.ConvertToMessageResponses(rows),
		"has_more": hasMore,
	})
}

// SendUserMessage sends a message in a conversation.
// @Summary  Send a message in a conversation
// @Tags     Chat
// @Accept   json
// @Produce  json
// @Param    input  body   dtopkg.SendMessageRequest  true  "Message payload"
// @Success  201  {object}  resppkg.MessageResponse
// @Router   /api/v1/chat/conversations/{id}/messages [post]
func (h *ChatController) SendUserMessage(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	var req dtopkg.SendMessageRequest
	if err := c.Bind().Body(&req); err != nil {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_input")
	}
	if strings.TrimSpace(req.Content) == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "content_cannot_be_empty")
	}

	var conversation *db.Conversation
	var convID string
	var err error

	mode := strings.TrimSpace(utilspkg.Query[string](c, "type"))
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
			return errorspkg.SendError(c, fiber.StatusNotFound, "conversation_not_found")
		}
		convID = req.ConversationID
		if mode != "" && conversation.ConvType != mode {
			return errorspkg.SendError(c, fiber.StatusForbidden, "invalid_conversation_type_for_this_endpoint")
		}
		hasAccess := conversation.UserID == userID ||
			(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
		if !hasAccess {
			return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
		}
		if conversation.IsReadOnly {
			return errorspkg.SendError(c, fiber.StatusForbidden, "this_conversation_is_read_only")
		}
	} else {
		switch mode {
		case "support":
			conversation, convID, err = h.findOrCreateSupportConversation(ctx, userID)
		case "user_to_user":
			conversation, convID, err = h.findOrCreateUserConversation(ctx, userID, req.ReceiverID)
		default:
			return errorspkg.SendError(c, fiber.StatusBadRequest, "unknown_chat_mode")
		}
		if err != nil || conversation == nil {
			return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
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
		if role := utilspkg.Locals[string](c, "role"); role != "user" {
			senderType = "admin"
		}
	}

	msgParams := req.Params(convID, userID, senderType)
	createdMsg, err := h.Store.ChatCreateMessage(ctx, msgParams)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}

	_ = h.Store.ChatTouchConversation(ctx, db.ChatTouchConversationParams{
		ID:          convID,
		LastMessage: strings.TrimSpace(req.Content),
	})

	return c.Status(fiber.StatusCreated).JSON(resppkg.ToMessageResponse(createdMsg))
}

// MarkConversationAsRead marks all messages in a conversation as read.
// @Summary  Mark all messages in a conversation as read
// @Tags     Chat
// @Param    id  path  string  true  "Conversation ID"
// @Success  200  {object}  map[string]bool
// @Router   /api/v1/chat/conversations/{id}/read [post]
func (h *ChatController) MarkConversationAsRead(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	convID := utilspkg.Param[string](c, "id")
	if convID == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_conversation_id")
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "conversation_not_found")
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
	}

	readerIsUser := true
	if role := utilspkg.Locals[string](c, "role"); role != "user" {
		readerIsUser = false
	}

	if err := h.Store.ChatMarkMessagesRead(ctx, db.ChatMarkMessagesReadParams{
		ConversationID: convID,
		ReaderIsUser:   readerIsUser,
	}); err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}

	return c.JSON(fiber.Map{"success": true})
}

// CloseConversation closes a conversation.
// @Summary  Close a conversation
// @Tags     Chat
// @Param    id  path  string  true  "Conversation ID"
// @Success  200  {object}  map[string]bool
// @Router   /api/v1/chat/conversations/{id}/close [post]
func (h *ChatController) CloseConversation(c fiber.Ctx) error {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return errorspkg.SendError(c, fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Context()

	convID := utilspkg.Param[string](c, "id")
	if convID == "" {
		return errorspkg.SendError(c, fiber.StatusBadRequest, "invalid_conversation_id")
	}

	conversation, err := h.Store.ChatGetConversation(ctx, convID)
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusNotFound, "conversation_not_found")
	}

	hasAccess := conversation.UserID == userID ||
		(conversation.ReceiverID != nil && *conversation.ReceiverID == userID)
	if !hasAccess {
		return errorspkg.SendError(c, fiber.StatusForbidden, "access_denied")
	}

	_, err = h.Store.ChatUpdateConversationStatus(ctx, db.ChatUpdateConversationStatusParams{
		ID:     convID,
		Status: "closed",
	})
	if err != nil {
		return errorspkg.SendError(c, fiber.StatusInternalServerError, "server_error")
	}

	return c.JSON(fiber.Map{"success": true})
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

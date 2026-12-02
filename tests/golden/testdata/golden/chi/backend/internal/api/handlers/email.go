package handlers

import (
	"database/sql"
	"github.com/go-chi/chi/v5"
	"log"
	"net/http"
	"strings"

	errorspkg "sandbox/backend/pkg/errors"
	utilspkg "sandbox/backend/pkg/utils"
	"sandbox/shared/db"
	dtopkg "sandbox/shared/dto"
	emailpkg "sandbox/shared/email"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
	"strconv"
)

// Direction / Status constants
const (
	DirectionInbound  = "inbound"
	DirectionOutbound = "outbound"
	StatusUnread      = "unread"
	StatusRead        = "read"
)

// EmailController holds all IMAP/email-related route handlers.
// Uses the sqlc Store (not a GORM repository) for all DB operations.
type EmailController struct {
	Store       *repopkg.Store
	RBACService *rbacpkg.RBACService
}

func NewEmailController(
	store *repopkg.Store,
	rbacService *rbacpkg.RBACService,
) *EmailController {
	return &EmailController{
		Store:       store,
		RBACService: rbacService,
	}
}

// GetEmailsList returns a paginated list of emails as JSON.
// @Summary List emails
// @Description Returns paginated inbound or outbound emails for the current user
// @Tags Email
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param direction query string false "inbound or outbound" default(inbound)
// @Param offset query int false "Offset" default(0)
// @Param limit query int false "Limit" default(20)
// @Success 200 {object} resppkg.EmailListData
// @Router /api/emails/get-emails-list [get]
func (h *EmailController) GetEmailsList(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	offset := utilspkg.Query[int](r, "offset", 0)
	limit := utilspkg.Query[int](r, "limit", 20)
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	direction := utilspkg.Query[string](r, "direction", DirectionInbound)
	sortDirVal := strings.TrimSpace(utilspkg.Query[string](r, "sort_dir", "desc"))
	sortDir := &sortDirVal

	var emails []db.EmailMessage
	var total int64
	var err error

	if direction == DirectionInbound {
		// Inbound mail is shared (not filtered by user).
		emails, err = h.Store.EmailListInbox(ctx, db.EmailListInboxParams{
			SortDir: sortDir,
			Lim:     int32(limit),
			Off:     int32(offset),
		})
		if err != nil {
			errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
			return
		}
		t, e := h.Store.EmailCountInbox(ctx)
		if e != nil {
			errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
			return
		}
		total = t
	} else {
		emails, err = h.Store.EmailListSent(ctx, db.EmailListSentParams{
			UserID:  userID,
			SortDir: sortDir,
			Lim:     int32(limit),
			Off:     int32(offset),
		})
		if err != nil {
			errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
			return
		}
		t, e := h.Store.EmailCountSent(ctx, userID)
		if e != nil {
			errorspkg.SendError(w, http.StatusInternalServerError, "server_error")
			return
		}
		total = t
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.EmailListData{
		Emails:     resppkg.ConvertToEmailListResponses(emails),
		TotalCount: total,
		Offset:     offset,
		Limit:      limit,
	})
	return
}

// GetEmailDetail returns full details of a specific email.
// @Summary Get email by ID
// @Description Returns full email details and marks inbound emails as read
// @Tags Email
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param id path int64 true "Email ID"
// @Success 200 {object} resppkg.EmailResponse
// @Router /api/emails/get-email-detail/{id} [get]
func (h *EmailController) GetEmailDetail(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	emailID := utilspkg.Param[int64](r, "id")
	if emailID <= 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_email_id")
		return
	}

	email, err := h.Store.EmailGet(ctx, emailID)
	if err != nil {
		errorspkg.SendError(w, http.StatusNotFound, "not_found")
		return
	}

	// Mark as read if inbound and unread.
	if email.Direction == DirectionInbound && email.Status == StatusUnread {
		_ = h.Store.EmailMarkRead(ctx, emailID)
		email.Status = StatusRead
	}

	utilspkg.JSON(w, http.StatusOK, resppkg.ToEmailResponse(email))
	return
}

// ComposeEmail sends a new outbound email.
// @Summary Send email
// @Description Composes and sends a new outbound email, saves it to DB via sqlc Store
// @Tags Email
// @Accept json
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param input body dtopkg.ComposeEmailRequest true "Email payload"
// @Success 200 {object} map[string]bool
// @Router /api/emails/send-email [post]
func (h *EmailController) ComposeEmail(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()

	var req dtopkg.ComposeEmailRequest
	if err := utilspkg.BindBody(r, &req); err != nil {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_input")
		return
	}

	if req.To == "" || req.Subject == "" || req.Message == "" {
		errorspkg.SendError(w, http.StatusBadRequest, "missing_required_fields")
		return
	}

	// Send via SMTP.
	userEmail := utilspkg.Locals[string](r, "email")
	if err := emailpkg.SendRawEmail(req.To, req.Subject, req.Message); err != nil {
		log.Printf("Email send error: %v", err)
		errorspkg.SendError(w, http.StatusInternalServerError, "send_failed")
		return
	}

	// Persist the sent email via sqlc Store.
	createParams := req.Params(userEmail, &userID)
	if _, err := h.Store.EmailCreate(ctx, createParams); err != nil {
		log.Println("Error saving sent email:", err)
	}

	utilspkg.JSON(w, http.StatusOK, map[string]any{"success": true})
	return
}

// MarkEmailRead marks an email as read.
// @Summary Mark email as read
// @Tags Email
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Param id path int64 true "Email ID"
// @Success 200 {object} map[string]bool
// @Router /api/emails/mark-email-read/{id} [patch]
func (h *EmailController) MarkEmailRead(w http.ResponseWriter, r *http.Request) {
	userID := utilspkg.Locals[string](r, "user_id")
	if userID == "" {
		errorspkg.SendError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	emailID := utilspkg.Param[int64](r, "id")
	if emailID <= 0 {
		errorspkg.SendError(w, http.StatusBadRequest, "invalid_email_id")
		return
	}

	if err := h.Store.EmailMarkRead(ctx, emailID); err != nil {
		errorspkg.SendError(w, http.StatusInternalServerError, "update_failed")
		return
	}

	utilspkg.JSON(w, http.StatusOK, map[string]any{"success": true})
	return
}

// RefreshEmails triggers an IMAP sync using the sqlc Store.
// @Summary Refresh emails from IMAP
// @Description Triggers a background sync of inbound and sent emails from the configured IMAP server
// @Tags Email
// @Produce json
// @Param Authorization header string true "Bearer token"
// @Success 200 {object} map[string]bool
// @Router /api/emails/refresh-emails [post]
func (h *EmailController) RefreshEmails(w http.ResponseWriter, r *http.Request) {
	// Pass the sqlc Store to the IMAP fetcher (not a *gorm.DB).
	if err := emailpkg.FetchInboundEmails(h.Store); err != nil {
		log.Printf("IMAP inbound fetch error: %v", err)
	}
	if err := emailpkg.FetchSentEmails(h.Store); err != nil {
		log.Printf("IMAP sent fetch error: %v", err)
	}
	utilspkg.JSON(w, http.StatusOK, map[string]any{"success": true})
	return
}

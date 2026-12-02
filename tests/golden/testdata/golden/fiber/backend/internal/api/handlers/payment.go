package handlers

import (
	"context"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	utilspkg "sandbox/backend/pkg/utils"

	repopkg "sandbox/shared/repository"

	paypkg "sandbox/shared/payment"
)

// PaymentHandler exposes the payment manager over REST.
type PaymentHandler struct {
	Store   *repopkg.Store
	Manager *paypkg.PaymentManager
}

// NewPaymentHandler wires the handler to the shared Store. The Manager is
// looked up via paypkg.Default() at request time so handlers don't need to
// wait for boot-time SetDefault to complete.
func NewPaymentHandler(store *repopkg.Store) *PaymentHandler {
	return &PaymentHandler{Store: store, Manager: paypkg.Default()}
}

// CreatePaymentIntentRequest mirrors paypkg.PaymentIntentRequest + the
// authenticated user_id (extracted from c.Locals by the auth middleware).
type createPaymentIntentRequest struct {
	Provider    string            `json:"provider"`
	Amount      int64             `json:"amount"`
	Currency    string            `json:"currency"`
	Description string            `json:"description,omitempty"`
	ReturnURL   string            `json:"return_url,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// CreatePaymentIntent POST /api/payments/intent
//
//	Body: { provider, amount, currency, description?, return_url?, metadata? }
//	Auth: required (user_id extracted from Locals)
func (h *PaymentHandler) CreatePaymentIntent(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	var req createPaymentIntentRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
	}
	if req.Provider == "" || req.Amount <= 0 || req.Currency == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "missing required fields (provider, amount > 0, currency)",
		})
	}
	// Extract user_id from Locals (set by the auth middleware).
	// v3 generic helper: utilspkg.Locals[T](c, key)
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "unauthorized"})
	}
	intentReq := paypkg.PaymentIntentRequest{
		Provider:    req.Provider,
		Amount:      req.Amount,
		Currency:    req.Currency,
		Description: req.Description,
		ReturnURL:   req.ReturnURL,
		Metadata:    req.Metadata,
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	resp, rowID, err := h.Manager.CreatePaymentIntent(ctx, intentReq, userID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":  "create_intent_failed",
			"detail": err.Error(),
		})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"payment_id": rowID,
		"intent":     resp,
	})
}

// confirmRequest mirrors paypkg.ConfirmRequest.
type confirmRequest struct {
	Provider         string `json:"provider"`
	ProviderIntentID string `json:"provider_intent_id"`
	PaymentMethodID  string `json:"payment_method_id,omitempty"`
}

// ConfirmPayment POST /api/payments/confirm
func (h *PaymentHandler) ConfirmPayment(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	var req confirmRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
	}
	if req.Provider == "" || req.ProviderIntentID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "missing required fields (provider, provider_intent_id)",
		})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	resp, err := h.Manager.ConfirmPaymentIntent(ctx, paypkg.ConfirmRequest{
		Provider:         req.Provider,
		ProviderIntentID: req.ProviderIntentID,
		PaymentMethodID:  req.PaymentMethodID,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":  "confirm_failed",
			"detail": err.Error(),
		})
	}
	return c.JSON(fiber.Map{"result": resp})
}

// refundRequest mirrors paypkg.RefundRequest.
type refundRequest struct {
	Provider         string `json:"provider"`
	ProviderChargeID string `json:"provider_charge_id"`
	Amount           *int64 `json:"amount,omitempty"`
	Reason           string `json:"reason,omitempty"`
}

// RefundPayment POST /api/payments/refund
func (h *PaymentHandler) RefundPayment(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	var req refundRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "invalid_body",
			"detail": err.Error(),
		})
	}
	if req.Provider == "" || req.ProviderChargeID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "missing required fields (provider, provider_charge_id)",
		})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	resp, err := h.Manager.RefundCharge(ctx, paypkg.RefundRequest{
		Provider:         req.Provider,
		ProviderChargeID: req.ProviderChargeID,
		Amount:           req.Amount,
		Reason:           req.Reason,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error":  "refund_failed",
			"detail": err.Error(),
		})
	}
	return c.JSON(fiber.Map{"result": resp})
}

// StripeWebhook POST /api/payments/webhook/stripe
//
// NOT behind auth — Stripe sends callbacks that authenticate via the
// Stripe-Signature header (HMAC-SHA256 with the webhook secret).
//
// IMPORTANT: read the raw body BEFORE any binding. Stripe's signature is
// over the exact bytes — any JSON re-serialization invalidates it.
func (h *PaymentHandler) StripeWebhook(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	// Read raw body for signature verification.
	payload := c.Body()
	headers := make(map[string]string)
	c.Request().Header.VisitAll(func(k, v []byte) {
		headers[string(k)] = string(v)
	})
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	event, err := h.getStripeProvider().ConstructWebhookEvent(ctx, payload, headers)
	if err != nil {
		log.Printf("[payment/stripe] webhook verification failed: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "stripe_signature_verification_failed",
			"detail": err.Error(),
		})
	}
	if err := h.Manager.HandleWebhook(ctx, event); err != nil {
		log.Printf("[payment/stripe] webhook handler %s failed: %v", event.EventType, err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "webhook_handler_failed",
		})
	}
	return c.JSON(fiber.Map{"received": true, "event": event.EventType})
}

// PayPalWebhook POST /api/payments/webhook/paypal
//
// NOT behind auth — PayPal's webhook is verified via the
// VerifyWebhookSignature API call (asymmetric signature with the cert chain
// at the X-Cert-URL header).
func (h *PaymentHandler) PayPalWebhook(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	payload := c.Body()
	headers := make(map[string]string)
	c.Request().Header.VisitAll(func(k, v []byte) {
		headers[string(k)] = string(v)
	})
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	event, err := h.getPaypalProvider().ConstructWebhookEvent(ctx, payload, headers)
	if err != nil {
		log.Printf("[payment/paypal] webhook verification failed: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "paypal_signature_verification_failed",
			"detail": err.Error(),
		})
	}
	if err := h.Manager.HandleWebhook(ctx, event); err != nil {
		log.Printf("[payment/paypal] webhook handler %s failed: %v", event.EventType, err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "webhook_handler_failed",
		})
	}
	return c.JSON(fiber.Map{"received": true, "event": event.EventType})
}

// VivaWebhook POST /api/payments/webhook/viva
//
// NOT behind auth — Viva Wallet webhooks are verified via the `Key` field
// in the payload, which must match the webhook verification key generated
// in the Viva dashboard (Settings > API Access > Webhooks).
func (h *PaymentHandler) VivaWebhook(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	payload := c.Body()
	headers := make(map[string]string)
	c.Request().Header.VisitAll(func(k, v []byte) {
		headers[string(k)] = string(v)
	})
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	event, err := h.getVivaProvider().ConstructWebhookEvent(ctx, payload, headers)
	if err != nil {
		log.Printf("[payment/viva] webhook verification failed: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":  "viva_verification_failed",
			"detail": err.Error(),
		})
	}
	if err := h.Manager.HandleWebhook(ctx, event); err != nil {
		log.Printf("[payment/viva] webhook handler %s failed: %v", event.EventType, err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "webhook_handler_failed",
		})
	}
	return c.JSON(fiber.Map{"received": true, "event": event.EventType})
}

// VivaWebhookVerify GET /api/payments/webhook/viva
//
// Viva's URL-verify handshake: when you register (or re-verify) the webhook
// URL in the Viva dashboard, Viva probes it with GET and expects the
// verification key back as {"Key": "<key>"}. Answers 503 when the key
// isn't configured.
func (h *PaymentHandler) VivaWebhookVerify(c fiber.Ctx) error {
	if h.Manager == nil {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "payment_manager_not_initialized"})
	}
	verifier, ok := h.getVivaProvider().(paypkg.WebhookKeyVerifier)
	if !ok || verifier.WebhookVerificationKey() == "" {
		return c.Status(fiber.StatusServiceUnavailable).
			JSON(fiber.Map{"error": "viva_webhook_key_not_configured"})
	}
	return c.JSON(fiber.Map{"Key": verifier.WebhookVerificationKey()})
}

// getStripeProvider / getPaypalProvider / getVivaProvider — internal lookups on the manager.
// The handlers need the actual provider to call ConstructWebhookEvent (the
// manager's HandleWebhook only takes the parsed event).
func (h *PaymentHandler) getStripeProvider() paypkg.PaymentProvider {
	if h.Manager == nil {
		return nil
	}
	return h.Manager.GetProvider(paypkg.ProviderStripe)
}
func (h *PaymentHandler) getPaypalProvider() paypkg.PaymentProvider {
	if h.Manager == nil {
		return nil
	}
	return h.Manager.GetProvider(paypkg.ProviderPaypal)
}
func (h *PaymentHandler) getVivaProvider() paypkg.PaymentProvider {
	if h.Manager == nil {
		return nil
	}
	return h.Manager.GetProvider(paypkg.ProviderViva)
}

// RegisterRoutes wires the payment REST endpoints onto the given Fiber
// router group. The router group is created in routes.go with the user's
// configured middleware applied (auth, etc.). The webhook routes are
// registered WITHOUT the middleware group's auth — the user should mount
// them on a SEPARATE router group that bypasses auth.
//
// Example (in routes.go):
//
//	paymentHandler := handlers.NewPaymentHandler(config.Store)
//	paymentGroup := app.Group("/api/payments", authmw.New())
//	paymentHandler.RegisterRoutes(paymentGroup)
//	// Webhooks on a separate group WITHOUT auth:
//	webhookGroup := app.Group("/api/payments/webhook")
//	paymentHandler.RegisterWebhookRoutes(webhookGroup)
func (h *PaymentHandler) RegisterRoutes(g fiber.Router) {
	g.Post("/intent", h.CreatePaymentIntent)
	g.Post("/confirm", h.ConfirmPayment)
	g.Post("/refund", h.RefundPayment)
}

// RegisterWebhookRoutes wires the webhook routes (no auth) onto a router group.
// The user mounts these on a separate group that bypasses the controller's
// middleware list (the gateway callbacks authenticate via signature verification).
func (h *PaymentHandler) RegisterWebhookRoutes(g fiber.Router) {
	g.Post("/stripe", h.StripeWebhook)
	g.Post("/paypal", h.PayPalWebhook)
	g.Post("/viva", h.VivaWebhook)
	g.Get("/viva", h.VivaWebhookVerify)
}

// touch imports so they stay when the YAML has just one provider enabled.
var (
	_ = io.EOF
	_ = strings.ToUpper
	_ = fmt.Sprintf
	_ = time.Second
)

package payment

import (
	"context"
	"time"
)

// Provider names — what gets stored in the payments table's `provider` column.
const (
	ProviderStripe = "stripe"
	ProviderPaypal = "paypal"
	ProviderViva   = "viva"
)

// PaymentStatus — the lifecycle of one payment. Stored in `payments.status`.
type PaymentStatus string

const (
	StatusPending   PaymentStatus = "pending"
	StatusSucceeded PaymentStatus = "succeeded"
	StatusFailed    PaymentStatus = "failed"
	StatusRefunded  PaymentStatus = "refunded"
	StatusCancelled PaymentStatus = "cancelled"
)

// PaymentIntentRequest is what the frontend POSTs to /api/payments/intent.
// `Amount` is in the gateway's minor units (cents for Stripe / PayPal USD,
// but for PayPal you can also use major units — see the PayPal provider).
type PaymentIntentRequest struct {
	Provider    string            `json:"provider"` // "stripe" | "paypal" | "viva"
	Amount      int64             `json:"amount"`   // cents (Stripe) or minor units (PayPal)
	Currency    string            `json:"currency"` // ISO 4217 (USD, EUR, ...)
	Description string            `json:"description,omitempty"`
	ReturnURL   string            `json:"return_url,omitempty"` // PayPal redirect after approval
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// PaymentIntentResponse is what /api/payments/intent returns. The frontend
// hands `ClientSecret` (Stripe) or `ApprovalURL` (PayPal) to the SDK.
type PaymentIntentResponse struct {
	Provider         string `json:"provider"`
	ProviderIntentID string `json:"provider_intent_id"`      // Stripe: pi_xxx  |  PayPal: order_id
	ClientSecret     string `json:"client_secret,omitempty"` // Stripe-only
	ApprovalURL      string `json:"approval_url,omitempty"`  // PayPal-only
	Amount           int64  `json:"amount"`
	Currency         string `json:"currency"`
}

// ConfirmRequest is what the frontend POSTs to /api/payments/confirm once
// the user has completed the gateway-side flow (3DS / PayPal approval).
type ConfirmRequest struct {
	Provider         string `json:"provider"`
	ProviderIntentID string `json:"provider_intent_id"`          // pi_xxx | order_id
	PaymentMethodID  string `json:"payment_method_id,omitempty"` // Stripe: pm_xxx
}

// ConfirmResponse is the post-confirmation state.
type ConfirmResponse struct {
	Provider         string        `json:"provider"`
	Status           PaymentStatus `json:"status"`
	ProviderChargeID string        `json:"provider_charge_id,omitempty"` // ch_xxx (Stripe) | capture_id (PayPal)
	Amount           int64         `json:"amount"`
	Currency         string        `json:"currency"`
}

// RefundRequest — POST /api/payments/refund.
type RefundRequest struct {
	Provider         string `json:"provider"`
	ProviderChargeID string `json:"provider_charge_id"` // ch_xxx | capture_id
	Amount           *int64 `json:"amount,omitempty"`   // nil = full refund; partial = some amount
	Reason           string `json:"reason,omitempty"`
}

// RefundResponse — the refund result.
type RefundResponse struct {
	Provider         string        `json:"provider"`
	ProviderRefundID string        `json:"provider_refund_id"` // re_xxx | refund_id
	Status           PaymentStatus `json:"status"`
	Amount           int64         `json:"amount"`
	Currency         string        `json:"currency"`
}

// PaymentRecord is one row in the `payments` table. Mirrors the SQL schema.
type PaymentRecord struct {
	ID               int64         `json:"id"`
	UserID           string        `json:"user_id"`
	Provider         string        `json:"provider"`
	ProviderIntentID string        `json:"provider_intent_id"`
	ProviderChargeID string        `json:"provider_charge_id,omitempty"`
	Amount           int64         `json:"amount"` // cents / minor units
	Currency         string        `json:"currency"`
	Status           PaymentStatus `json:"status"`
	Description      string        `json:"description,omitempty"`
	Metadata         string        `json:"metadata,omitempty"` // JSON-encoded map
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// PaymentProvider is the interface StripeProvider + PayPalProvider +
// VivaWalletProvider implement.
// The PaymentManager routes to the right one based on the request's `Provider` field.
//
// All methods take a context.Context so the manager can pass through request
// deadlines / cancellation. Errors are returned to the manager's caller.
type PaymentProvider interface {
	// Name returns the provider's identifier ("stripe" | "paypal" | "viva").
	Name() string

	// CreatePaymentIntent starts a payment. For Stripe: creates a PaymentIntent
	// (returns ClientSecret). For PayPal: creates an Order (returns ApprovalURL).
	CreatePaymentIntent(ctx context.Context, req PaymentIntentRequest, userID string) (*PaymentIntentResponse, error)

	// ConfirmPaymentIntent completes the payment. For Stripe: confirms the
	// PaymentIntent (handles 3DS / payment method). For PayPal: captures the order.
	ConfirmPaymentIntent(ctx context.Context, req ConfirmRequest) (*ConfirmResponse, error)

	// RefundCharge refunds a captured charge. Amount=nil for full refund.
	RefundCharge(ctx context.Context, req RefundRequest) (*RefundResponse, error)

	// ConstructWebhookEvent parses + verifies a webhook payload from the gateway.
	// For Stripe: uses webhook.ConstructEvent with the signature header.
	// For PayPal: uses VerifyWebhookSignature API call.
	// Returns the event type + a parsed event object the manager dispatches.
	ConstructWebhookEvent(ctx context.Context, payload []byte, headers map[string]string) (*WebhookEvent, error)
}

// WebhookEvent — normalised webhook payload. Every provider parses its
// gateway-specific JSON into this shape so the manager's event dispatcher
// doesn't need to know which gateway fired the event.
type WebhookEvent struct {
	Provider        string                 `json:"provider"`   // "stripe" | "paypal" | "viva"
	EventType       string                 `json:"event_type"` // stripe: "payment_intent.succeeded" | paypal: "PAYMENT.CAPTURE.COMPLETED" | viva: "transaction.payment.created"
	ProviderEventID string                 `json:"provider_event_id"`
	Data            map[string]interface{} `json:"data,omitempty"` // raw event payload (the user's webhook handler reads what they need)
}

// WebhookHandlerFunc is what the user registers to handle a specific event
// type. For example: register a handler for "payment_intent.succeeded" that
// marks the corresponding payment row as `succeeded` in the DB.
type WebhookHandlerFunc func(ctx context.Context, event *WebhookEvent) error

// WebhookKeyVerifier — optional extra interface for providers that verify
// incoming webhooks with a shared verification key instead of a signature
// (Viva Wallet works this way). The webhook HTTP handlers use it for the
// GET URL-verify handshake: Viva probes the webhook URL with
// GET ?key=... and expects {"Key": "<verification key>"} back when you
// register / re-verify the URL in the dashboard. Implemented by
// VivaWalletProvider; harmless when other providers don't implement it.
type WebhookKeyVerifier interface {
	// WebhookVerificationKey returns the configured verification key
	// ("" when not configured — the GET handshake then answers 503).
	WebhookVerificationKey() string
}

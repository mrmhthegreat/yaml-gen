package payment

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/stripe/stripe-go/v76"
	stripeclient "github.com/stripe/stripe-go/v76/client"
	"github.com/stripe/stripe-go/v76/webhook"
)

// StripeProvider implements PaymentProvider using stripe-go v76.
//
// Init reads the secret key + (optional) webhook secret from the env vars
// named in payment.gateways.stripe.{secret_key_env, webhook_secret_env}.
// Fails to init (Init() returns error) when the secret env var is missing
// or empty — the manager prints a warning and the provider stays unregistered.
type StripeProvider struct {
	client         *stripeclient.API
	webhookSecret  string // the actual secret (loaded from env at init time)
	mode           string // "live" | "test"
	secretKeyEnv   string // env var name (for diagnostics)
	webhookEnvName string // env var name (for diagnostics)
}

// NewStripeProvider constructs the Stripe client from env vars.
// Returns nil + an error when STRIPE_SECRET_KEY is unset — the caller
// (manager init) logs and skips the provider.
func NewStripeProvider(mode, secretKeyEnv, webhookEnv string) (*StripeProvider, error) {
	key := os.Getenv(secretKeyEnv)
	if key == "" {
		return nil, fmt.Errorf("stripe: env var %s not set — set it to your Stripe %s secret key (sk_%s_xxx)",
			secretKeyEnv, mode, mode)
	}
	// stripe-go v76: the global stripe.Key + client.Init(key, nil) pair is
	// the supported lightweight setup (APIConfig is not part of v76).
	stripe.Key = key
	client := &stripeclient.API{}
	client.Init(key, nil)

	p := &StripeProvider{
		client:         client,
		webhookSecret:  os.Getenv(webhookEnv),
		mode:           mode,
		secretKeyEnv:   secretKeyEnv,
		webhookEnvName: webhookEnv,
	}
	if p.webhookSecret == "" && webhookEnv != "" {
		log.Printf("[payment/stripe] env var %s not set — webhook signature verification will FAIL", webhookEnv)
	}
	return p, nil
}

// Name implements PaymentProvider.
func (p *StripeProvider) Name() string { return ProviderStripe }

// CreatePaymentIntent creates a Stripe PaymentIntent with confirmation_method=manual.
// Returns the intent ID (pi_xxx) + client_secret for the frontend Stripe.js.
func (p *StripeProvider) CreatePaymentIntent(ctx context.Context, req PaymentIntentRequest, userID string) (*PaymentIntentResponse, error) {
	params := &stripe.PaymentIntentParams{
		Amount:   stripe.Int64(req.Amount),
		Currency: stripe.String(strings.ToLower(req.Currency)),
		AutomaticPaymentMethods: &stripe.PaymentIntentAutomaticPaymentMethodsParams{
			Enabled: stripe.Bool(true),
		},
		Description: stripe.String(req.Description),
	}
	if req.Description == "" {
		params.Description = stripe.String(fmt.Sprintf("Payment for user %v", userID))
	}
	// Metadata — drop in user_id + the user's metadata map.
	params.AddMetadata("user_id", fmt.Sprintf("%v", userID))
	for k, v := range req.Metadata {
		params.AddMetadata(k, v)
	}

	intent, err := p.client.PaymentIntents.New(params)
	if err != nil {
		return nil, fmt.Errorf("stripe: create payment intent: %w", err)
	}
	return &PaymentIntentResponse{
		Provider:         ProviderStripe,
		ProviderIntentID: intent.ID,
		ClientSecret:     intent.ClientSecret,
		Amount:           intent.Amount,
		Currency:         strings.ToUpper(string(intent.Currency)),
	}, nil
}

// ConfirmPaymentIntent confirms a PaymentIntent using the user's PM (payment_method).
// For 3DS-authenticated methods, Stripe returns status=in_review until the
// user completes the challenge; the frontend polls / re-confirms.
func (p *StripeProvider) ConfirmPaymentIntent(ctx context.Context, req ConfirmRequest) (*ConfirmResponse, error) {
	if req.PaymentMethodID == "" {
		// Just retrieve — the intent was already confirmed client-side via Stripe.js.
		intent, err := p.client.PaymentIntents.Get(req.ProviderIntentID, nil)
		if err != nil {
			return nil, fmt.Errorf("stripe: get payment intent: %w", err)
		}
		return p.intentToConfirmResponse(intent), nil
	}
	params := &stripe.PaymentIntentConfirmParams{
		PaymentMethod: stripe.String(req.PaymentMethodID),
	}
	intent, err := p.client.PaymentIntents.Confirm(req.ProviderIntentID, params)
	if err != nil {
		return nil, fmt.Errorf("stripe: confirm payment intent: %w", err)
	}
	return p.intentToConfirmResponse(intent), nil
}

// intentToConfirmResponse converts a stripe.PaymentIntent to ConfirmResponse.
// Picks up the latest_charge id (Stripe v76 returns it on the PI directly).
func (p *StripeProvider) intentToConfirmResponse(intent *stripe.PaymentIntent) *ConfirmResponse {
	resp := &ConfirmResponse{
		Provider: ProviderStripe,
		Status:   stripeStatusToPaymentStatus(intent.Status),
		Amount:   intent.Amount,
		Currency: strings.ToUpper(string(intent.Currency)),
	}
	// stripe-go v76: LatestCharge is a concrete *stripe.Charge (it replaced
	// the old interface{} LatestChargeID/ LatestCharge pair around v74).
	if intent.LatestCharge != nil {
		resp.ProviderChargeID = intent.LatestCharge.ID
	}
	return resp
}

// stripeStatusToPaymentStatus maps stripe.PaymentIntentStatus → PaymentStatus.
func stripeStatusToPaymentStatus(s stripe.PaymentIntentStatus) PaymentStatus {
	switch s {
	case stripe.PaymentIntentStatusSucceeded:
		return StatusSucceeded
	case stripe.PaymentIntentStatusCanceled:
		return StatusCancelled
	case stripe.PaymentIntentStatusRequiresPaymentMethod,
		stripe.PaymentIntentStatusRequiresConfirmation,
		stripe.PaymentIntentStatusRequiresAction:
		return StatusPending
	default:
		// requires_capture / processing / etc. — treat as pending until the
		// webhook confirms.
		return StatusPending
	}
}

// RefundCharge issues a refund on the captured charge.
// Amount=nil → full refund; non-nil → partial refund.
func (p *StripeProvider) RefundCharge(ctx context.Context, req RefundRequest) (*RefundResponse, error) {
	params := &stripe.RefundParams{
		Charge: stripe.String(req.ProviderChargeID),
		Reason: stripe.String(mapReason(req.Reason)),
	}
	if req.Amount != nil {
		params.Amount = stripe.Int64(*req.Amount)
	}
	// Look up the charge's currency for the response.
	charge, err := p.client.Charges.Get(req.ProviderChargeID, nil)
	if err != nil {
		return nil, fmt.Errorf("stripe: get charge for refund: %w", err)
	}
	refund, err := p.client.Refunds.New(params)
	if err != nil {
		return nil, fmt.Errorf("stripe: create refund: %w", err)
	}
	amount := refund.Amount
	if req.Amount != nil {
		amount = *req.Amount
	}
	return &RefundResponse{
		Provider:         ProviderStripe,
		ProviderRefundID: refund.ID,
		Status:           refundStatusToPaymentStatus(refund.Status),
		Amount:           amount,
		Currency:         strings.ToUpper(string(charge.Currency)),
	}, nil
}

// refundStatusToPaymentStatus maps stripe.RefundStatus → PaymentStatus.
func refundStatusToPaymentStatus(s stripe.RefundStatus) PaymentStatus {
	switch s {
	case stripe.RefundStatusSucceeded:
		return StatusRefunded
	case stripe.RefundStatusFailed, stripe.RefundStatusCanceled:
		return StatusFailed
	default:
		// pending → still original status (succeeded charge + pending refund).
		return StatusSucceeded
	}
}

// mapReason converts a free-form reason string to Stripe's enum.
// Stripe accepts: "duplicate", "fraudulent", "requested_by_customer".
// Anything else defaults to "requested_by_customer".
func mapReason(r string) string {
	switch strings.ToLower(r) {
	case "duplicate":
		return "duplicate"
	case "fraudulent":
		return "fraudulent"
	case "requested_by_customer", "requested":
		return "requested_by_customer"
	default:
		return "requested_by_customer"
	}
}

// ConstructWebhookEvent parses + verifies the Stripe webhook payload.
// Stripe signs webhook requests with the Stripe-Signature header (t=...,v1=...).
// Refs: https://stripe.com/docs/webhooks/signatures
func (p *StripeProvider) ConstructWebhookEvent(ctx context.Context, payload []byte, headers map[string]string) (*WebhookEvent, error) {
	if p.webhookSecret == "" {
		return nil, fmt.Errorf("stripe: webhook secret not configured (env %s empty)", p.webhookEnvName)
	}
	sig := getHeader(headers, "Stripe-Signature")
	if sig == "" {
		return nil, fmt.Errorf("stripe: missing Stripe-Signature header")
	}
	// webhook.ConstructEvent verifies the signature + parses the JSON.
	event, err := webhook.ConstructEvent(payload, sig, p.webhookSecret)
	if err != nil {
		return nil, fmt.Errorf("stripe: verify webhook signature: %w", err)
	}
	// Extract the inner data as a generic map for the user's handler to read.
	var data map[string]interface{}
	_ = json.Unmarshal(event.Data.Raw, &data)
	// Also stash the intent/charge IDs in `data` so the manager's webhook
	// dispatcher can update the DB row.
	if obj, ok := data["id"].(string); ok {
		data["provider_intent_id"] = obj
	}
	return &WebhookEvent{
		Provider:        ProviderStripe,
		EventType:       string(event.Type), // v76: Event.Type is stripe.EventType — cast to string
		ProviderEventID: event.ID,
		Data:            data,
	}, nil
}

// getHeader is a case-insensitive header lookup (HTTP headers are
// case-insensitive per RFC 9110; some gateway callbacks send them in
// non-canonical case).
func getHeader(headers map[string]string, key string) string {
	for k, v := range headers {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

// init registers the StripeProvider IF payment.gateways.stripe is configured
// AND the env var is set. The init runs at process start; the manager wires
// itself in main() via Default().
func init() {
	// Auto-register only when the env var is set (the manager warns + skips
	// otherwise — a missing STRIPE_SECRET_KEY shouldn't crash the server).
	key := os.Getenv("STRIPE_SECRET_KEY")
	if key == "" {
		log.Printf("[payment/stripe] env var STRIPE_SECRET_KEY not set — stripe provider will not be wired. Set it to your Stripe test secret key.")
		return
	}
	p, err := NewStripeProvider("test", "STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET")
	if err != nil {
		log.Printf("[payment/stripe] init failed: %v", err)
		return
	}
	// Defer the registration until the manager is constructed (in main()).
	// We use a package-level queue so PaymentManagerFromStore can pick up
	// the registered providers.
	stripeProviderQueue = append(stripeProviderQueue, p)
	// touch the http import so it stays when mode/secret env vars are unset.
	_ = http.StatusOK
	_ = strconv.Atoi
}

// stripeProviderQueue is the package-level queue init() populates + the
// manager drains on construction. The pattern matches cron's registry.
var stripeProviderQueue []PaymentProvider

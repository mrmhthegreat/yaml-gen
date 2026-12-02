package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/plutov/paypal/v4"
	"log"
	"net/http"
	"os"
	"strings"
)

// PayPalProvider implements PaymentProvider using paypal-sdk-go v2.
//
// Init reads the client id + secret from the env vars named in
// payment.gateways.paypal.{client_id_env, client_secret_env} + (optional)
// webhook_id_env. Mode "test" → sandbox.api.paypal.com; "live" →
// api.paypal.com.
type PayPalProvider struct {
	client          *paypal.Client
	webhookID       string // the actual webhook ID (loaded from env at init)
	mode            string
	clientIDEnv     string // env var name (for diagnostics)
	clientSecretEnv string
	webhookIDEnv    string
}

// NewPayPalProvider constructs the PayPal client from env vars.
// Returns an error when either env var is missing.
func NewPayPalProvider(mode, clientIDEnv, clientSecretEnv, webhookIDEnv string) (*PayPalProvider, error) {
	id := os.Getenv(clientIDEnv)
	secret := os.Getenv(clientSecretEnv)
	if id == "" || secret == "" {
		return nil, fmt.Errorf("paypal: env vars %s and %s must both be set (mode=%s)",
			clientIDEnv, clientSecretEnv, mode)
	}
	// plutov/paypal v4: the API base is fixed at client construction —
	// there is no SetAPIBase mutator (that was the old v1 SDK).
	base := paypal.APIBaseSandBox
	if mode == "live" {
		base = paypal.APIBaseLive
	}
	client, err := paypal.NewClient(id, secret, base)
	if err != nil {
		return nil, fmt.Errorf("paypal: new client: %w", err)
	}
	return &PayPalProvider{
		client:          client,
		webhookID:       os.Getenv(webhookIDEnv),
		mode:            mode,
		clientIDEnv:     clientIDEnv,
		clientSecretEnv: clientSecretEnv,
		webhookIDEnv:    webhookIDEnv,
	}, nil
}

// Name implements PaymentProvider.
func (p *PayPalProvider) Name() string { return ProviderPaypal }

// CreatePaymentIntent creates a PayPal Order with intent=CAPTURE.
// Returns the order ID + the approval URL the frontend redirects to.
//
// Refs: https://developer.paypal.com/docs/api/orders/v2/#orders-create
func (p *PayPalProvider) CreatePaymentIntent(ctx context.Context, req PaymentIntentRequest, userID string) (*PaymentIntentResponse, error) {
	currency := strings.ToUpper(req.Currency)
	// PayPal uses the unit amount's `value` field as a STRING (e.g. "10.00").
	// Convert cents → major units with 2 decimal places.
	unitAmount := fmt.Sprintf("%.2f", float64(req.Amount)/100.0)

	// Build the PayPal order. plutov/paypal v4 signature:
	//   CreateOrder(ctx, intent, purchaseUnits, paymentSource, appContext)
	// (there is no OrderRequest wrapper — that was never part of v4).
	//
	// NOTE: the slice+struct literal opener below uses a SPACE between
	// the two opening braces (Go allows this) so the Go template engine
	// doesn't see the doubled brace as a template action marker.
	purchaseUnits := []paypal.PurchaseUnitRequest{{
		Amount: &paypal.PurchaseUnitAmount{
			Currency: currency, // v4 field name: Currency (not CurrencyCode)
			Value:    unitAmount,
		},
		Description: req.Description,
		CustomID:    fmt.Sprintf("user_%v", userID),
	}}

	order, err := p.client.CreateOrder(ctx, "CAPTURE", purchaseUnits, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("paypal: create order: %w", err)
	}
	// Find the approve URL in the links.
	approvalURL := ""
	for _, link := range order.Links {
		if link.Rel == "approve" {
			approvalURL = link.Href
			break
		}
	}
	return &PaymentIntentResponse{
		Provider:         ProviderPaypal,
		ProviderIntentID: order.ID,
		ApprovalURL:      approvalURL,
		Amount:           req.Amount,
		Currency:         currency,
	}, nil
}

// ConfirmPaymentIntent captures the approved PayPal order.
// The user must have already approved via the redirect; this call captures
// the funds + returns the capture_id (used as provider_charge_id).
//
// Refs: https://developer.paypal.com/docs/api/orders/v2/#orders_capture
func (p *PayPalProvider) ConfirmPaymentIntent(ctx context.Context, req ConfirmRequest) (*ConfirmResponse, error) {
	order, err := p.client.CaptureOrder(ctx, req.ProviderIntentID, paypal.CaptureOrderRequest{})
	if err != nil {
		return nil, fmt.Errorf("paypal: capture order: %w", err)
	}
	resp := &ConfirmResponse{
		Provider: ProviderPaypal,
		Status:   paypalOrderStatusToPaymentStatus(order.Status),
	}
	// CaptureOrder returns *CaptureOrderResponse: PurchaseUnits is a
	// []CapturedPurchaseUnit and Payments is a *CapturedPayments — nil
	// checks are required on both hops.
	if len(order.PurchaseUnits) > 0 {
		pu := order.PurchaseUnits[0]
		if pu.Payments != nil && len(pu.Payments.Captures) > 0 {
			capture := pu.Payments.Captures[0]
			resp.ProviderChargeID = capture.ID
			if capture.Amount != nil {
				resp.Currency = strings.ToUpper(capture.Amount.Currency)
				// PayPal returns amount as string ("10.00"); convert back to minor units.
				resp.Amount = parseAmountToInt64(capture.Amount.Value)
			}
		}
	}
	return resp, nil
}

// RefundCharge issues a refund against a captured PayPal payment.
//
// Refs: https://developer.paypal.com/docs/api/payments/v2/#captures_refund
func (p *PayPalProvider) RefundCharge(ctx context.Context, req RefundRequest) (*RefundResponse, error) {
	// plutov/paypal v4: RefundCapture(ctx, captureID, RefundCaptureRequest)
	// (RefundRequest never existed; the request type is RefundCaptureRequest
	// and Money uses the Currency field, not CurrencyCode).
	refundReq := paypal.RefundCaptureRequest{}
	if req.Amount != nil {
		// PayPal partial refund needs the amount + currency.
		refundReq.Amount = &paypal.Money{
			Value:    fmt.Sprintf("%.2f", float64(*req.Amount)/100.0),
			Currency: "USD", // best-effort; user can override after gen
		}
	}
	if req.Reason != "" {
		refundReq.NoteToPayer = req.Reason
	}
	refund, err := p.client.RefundCapture(ctx, req.ProviderChargeID, refundReq)
	if err != nil {
		return nil, fmt.Errorf("paypal: refund capture: %w", err)
	}
	resp := &RefundResponse{
		Provider:         ProviderPaypal,
		ProviderRefundID: refund.ID,
		Status:           paypalRefundStatusToPaymentStatus(refund.Status),
	}
	if refund.Amount != nil {
		resp.Currency = strings.ToUpper(refund.Amount.Currency)
		resp.Amount = parseAmountToInt64(refund.Amount.Value)
	}
	if req.Amount != nil {
		resp.Amount = *req.Amount
	}
	return resp, nil
}

// ConstructWebhookEvent verifies a PayPal webhook signature + parses the
// payload. PayPal's webhook verification is an API call (NOT a symmetric
// signature like Stripe — PayPal uses the X-Cert-URL to fetch the cert
// chain, then verifies the signature with the public key).
//
// Refs: https://developer.paypal.com/docs/api/webhooks/v1/#verify-webhook-signature
func (p *PayPalProvider) ConstructWebhookEvent(ctx context.Context, payload []byte, headers map[string]string) (*WebhookEvent, error) {
	if p.webhookID == "" {
		return nil, fmt.Errorf("paypal: webhook ID not configured (env %s empty)", p.webhookIDEnv)
	}
	// Parse the raw payload first to extract the event type + ID + resource.
	var event map[string]interface{}
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("paypal: parse webhook payload: %w", err)
	}
	eventType, _ := event["event_type"].(string)
	eventID, _ := event["id"].(string)
	resource, _ := event["resource"].(map[string]interface{})

	// Build the verification request PayPal's API expects.
	transmissionID := getHeader(headers, "Paypal-Transmission-Id")
	transmissionTime := getHeader(headers, "Paypal-Transmission-Time")
	transmissionSig := getHeader(headers, "Paypal-Transmission-Sig")
	certURL := getHeader(headers, "Paypal-Cert-Url")
	authAlgo := getHeader(headers, "Paypal-Auth-Algo")

	if transmissionID == "" || certURL == "" {
		// Fallback: accept the payload as-is (DEVELOPMENT ONLY — the user
		// MUST wire verification before going live). The webhook route should
		// be IP-allowlisted or behind a VPN when this fallback is enabled.
		log.Printf("[payment/paypal] WARNING: webhook signature verification skipped (no transmission headers) — DO NOT USE IN PRODUCTION")
	} else {
		// Verify via PayPal API. plutov/paypal v4 takes the ORIGINAL
		// *http.Request (it re-reads the body + headers itself):
		//   VerifyWebhookSignature(ctx, httpReq, webhookID) (*VerifyWebhookResponse, error)
		// There is no VerificationRequest struct — rebuild the request
		// from the raw payload + captured headers instead.
		httpReq, herr := http.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
		if herr != nil {
			return nil, fmt.Errorf("paypal: build verify request: %w", herr)
		}
		httpReq.Header.Set("Paypal-Transmission-Id", transmissionID)
		httpReq.Header.Set("Paypal-Transmission-Time", transmissionTime)
		httpReq.Header.Set("Paypal-Transmission-Sig", transmissionSig)
		httpReq.Header.Set("Paypal-Cert-Url", certURL)
		httpReq.Header.Set("Paypal-Auth-Algo", authAlgo)

		status, err := p.client.VerifyWebhookSignature(ctx, httpReq, p.webhookID)
		if err != nil {
			return nil, fmt.Errorf("paypal: verify webhook signature: %w", err)
		}
		if strings.ToUpper(status.VerificationStatus) != "SUCCESS" {
			return nil, fmt.Errorf("paypal: webhook signature verification failed: %s", status.VerificationStatus)
		}
	}

	// Stash the resource's relevant IDs in `data` so the manager's webhook
	// dispatcher can update the DB row.
	if resource != nil {
		if id, ok := resource["id"].(string); ok {
			// PayPal capture_id / order_id both appear here depending on event type.
			event["provider_intent_id"] = id
		}
		if supplementary, ok := resource["supplementary_data"].(map[string]interface{}); ok {
			if ids, ok := supplementary["related_ids"].(map[string]interface{}); ok {
				if orderID, ok := ids["order_id"].(string); ok {
					event["provider_intent_id"] = orderID
				}
			}
		}
	}
	return &WebhookEvent{
		Provider:        ProviderPaypal,
		EventType:       eventType,
		ProviderEventID: eventID,
		Data:            event,
	}, nil
}

// paypalOrderStatusToPaymentStatus maps PayPal's order status → PaymentStatus.
func paypalOrderStatusToPaymentStatus(s string) PaymentStatus {
	switch strings.ToUpper(s) {
	case "COMPLETED":
		return StatusSucceeded
	case "CANCELLED":
		return StatusCancelled
	case "APPROVED", "CREATED", "SAVED":
		return StatusPending
	default:
		return StatusPending
	}
}

// paypalRefundStatusToPaymentStatus maps PayPal's refund status → PaymentStatus.
func paypalRefundStatusToPaymentStatus(s string) PaymentStatus {
	switch strings.ToUpper(s) {
	case "COMPLETED":
		return StatusRefunded
	case "PENDING":
		return StatusPending
	case "FAILED":
		return StatusFailed
	default:
		return StatusPending
	}
}

// parseAmountToInt64 converts PayPal's string-formatted amount ("10.00")
// to minor units (int64 = 1000 for $10.00 USD).
func parseAmountToInt64(s string) int64 {
	if s == "" {
		return 0
	}
	// PayPal returns amounts with a decimal point. Split on it.
	parts := strings.Split(s, ".")
	whole := int64(0)
	for _, c := range parts[0] {
		if c < '0' || c > '9' {
			break
		}
		whole = whole*10 + int64(c-'0')
	}
	minor := int64(0)
	if len(parts) > 1 {
		frac := parts[1]
		// Pad/truncate to 2 digits.
		if len(frac) > 2 {
			frac = frac[:2]
		}
		for ; len(frac) < 2; frac += "0" {
		}
		for _, c := range frac {
			if c < '0' || c > '9' {
				break
			}
			minor = minor*10 + int64(c-'0')
		}
	}
	return whole*100 + minor
}

// init registers the PayPalProvider IF payment.gateways.paypal is configured
// AND the env vars are set.
func init() {
	id := os.Getenv("PAYPAL_CLIENT_ID")
	secret := os.Getenv("PAYPAL_CLIENT_SECRET")
	if id == "" || secret == "" {
		log.Printf("[payment/paypal] env vars PAYPAL_CLIENT_ID and PAYPAL_CLIENT_SECRET must both be set — paypal provider will not be wired")
		return
	}
	p, err := NewPayPalProvider("test", "PAYPAL_CLIENT_ID", "PAYPAL_CLIENT_SECRET", "PAYPAL_WEBHOOK_ID")
	if err != nil {
		log.Printf("[payment/paypal] init failed: %v", err)
		return
	}
	paypalProviderQueue = append(paypalProviderQueue, p)
}

// paypalProviderQueue — same pattern as stripeProviderQueue.
var paypalProviderQueue []PaymentProvider

package payment

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	repopkg "sandbox/shared/repository"
)

// PaymentManager routes payment requests to the right provider + persists
// every payment intent / charge / refund to the `payments` table.
//
// Construction: PaymentManagerFromStore(store) once during boot, then
// SetDefault(mgr) so handlers reach it via Default(). Each provider is
// lazily initialised on first use (the Stripe / PayPal SDK clients are
// created from env vars; missing credentials skip the provider).
type PaymentManager struct {
	store *repopkg.Store
	pool  *pgxpool.Pool

	mu        sync.RWMutex
	providers map[string]PaymentProvider

	// webhookHandlers — registered by the user via RegisterWebhookHandler
	// (typically in init()). The manager dispatches by event_type.
	webhookHandlers map[string]WebhookHandlerFunc
}

var (
	defaultOnce sync.Once
	defaultMgr  *PaymentManager
)

// SetDefault wires the package-level manager. Call once during boot.
func SetDefault(m *PaymentManager) {
	defaultOnce.Do(func() { defaultMgr = m })
}

// Default returns the package-level manager (nil until SetDefault is called).
func Default() *PaymentManager { return defaultMgr }

// PaymentManagerFromStore constructs the manager around the shared Store
// AND auto-registers every provider that init() (in stripe.go / paypal.go /
// viva.go)
// queued up. Call once during boot — the queues are drained on construction
// so subsequent calls return an empty manager (call Default() instead to
// fetch the package-level handle).
//
// After construction, call:
//
//	mgr := payment.PaymentManagerFromStore(config.Store)
//	payment.SetDefault(mgr)
//
// The providers are already registered; the handlers reach the manager via
// payment.Default() at request time.
func PaymentManagerFromStore(store *repopkg.Store) *PaymentManager {
	m := &PaymentManager{
		store:           store,
		pool:            store.Pool,
		providers:       map[string]PaymentProvider{},
		webhookHandlers: map[string]WebhookHandlerFunc{},
	}
	// Drain the package-level queues populated by stripe.go / paypal.go /
	// viva.go's
	// init() blocks. Each init() pushes a provider ONLY when the matching
	// env vars are set, so an unconfigured gateway stays out of the map.
	for _, p := range stripeProviderQueue {
		m.RegisterProvider(p)
	}
	for _, p := range paypalProviderQueue {
		m.RegisterProvider(p)
	}
	for _, p := range vivaProviderQueue {
		m.RegisterProvider(p)
	}
	// Clear the queues so a second PaymentManagerFromStore call (in tests,
	// for instance) doesn't double-register.
	stripeProviderQueue = nil
	paypalProviderQueue = nil
	vivaProviderQueue = nil
	return m
}

// RegisterProvider adds a provider (Stripe / PayPal / Viva Wallet) to the manager.
// Multiple providers may be registered; the manager picks one per-request
// based on the `Provider` field.
func (m *PaymentManager) RegisterProvider(p PaymentProvider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.providers[p.Name()] = p
}

// RegisterWebhookHandler wires a handler for a specific event type.
// Event types are gateway-specific:
//   - Stripe:    "payment_intent.succeeded", "payment_intent.payment_failed",
//     "charge.refunded", ...
//   - PayPal:    "PAYMENT.CAPTURE.COMPLETED", "PAYMENT.CAPTURE.DENIED",
//     "PAYMENT.CAPTURE.REFUNDED", ...
//   - Viva:      "transaction.payment.created", "transaction.payment.failed",
//     "transaction.reversal.created", "order.updated", ...
//
// Both shapes coexist in the same map.
func (m *PaymentManager) RegisterWebhookHandler(eventType string, fn WebhookHandlerFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.webhookHandlers[strings.ToLower(eventType)] = fn
}

// CreatePaymentIntent routes to the named provider + persists the intent row.
//
//	The handler returns:
//	  - the gateway-side response (ClientSecret for Stripe, ApprovalURL for PayPal)
//	  - the new payment row ID
//	  - any error from the provider or DB write
func (m *PaymentManager) CreatePaymentIntent(ctx context.Context, req PaymentIntentRequest, userID string) (*PaymentIntentResponse, int64, error) {
	provider, err := m.getProvider(req.Provider)
	if err != nil {
		return nil, 0, err
	}
	resp, err := provider.CreatePaymentIntent(ctx, req, userID)
	if err != nil {
		return nil, 0, fmt.Errorf("payment: %s create intent: %w", req.Provider, err)
	}
	// Persist the intent row.
	rowID, err := m.insertPaymentRecord(ctx, &PaymentRecord{
		UserID:           userID,
		Provider:         resp.Provider,
		ProviderIntentID: resp.ProviderIntentID,
		Amount:           resp.Amount,
		Currency:         resp.Currency,
		Status:           StatusPending,
		Description:      req.Description,
		Metadata:         encodeMetadata(req.Metadata),
	})
	if err != nil {
		log.Printf("[payment] could not persist intent for %s/%s: %v", req.Provider, resp.ProviderIntentID, err)
		// Don't fail the request — the gateway-side intent is already created.
		// The webhook will reconcile when the payment settles.
	}
	return resp, rowID, nil
}

// ConfirmPaymentIntent routes confirmation + updates the DB row to the
// final status (succeeded / failed).
func (m *PaymentManager) ConfirmPaymentIntent(ctx context.Context, req ConfirmRequest) (*ConfirmResponse, error) {
	provider, err := m.getProvider(req.Provider)
	if err != nil {
		return nil, err
	}
	resp, err := provider.ConfirmPaymentIntent(ctx, req)
	if err != nil {
		// Mark the row as failed on the way out — the user already attempted
		// the payment; we want a record even on failure.
		_ = m.updatePaymentStatus(ctx, req.ProviderIntentID, StatusFailed, "")
		return nil, fmt.Errorf("payment: %s confirm: %w", req.Provider, err)
	}
	// Update the DB row.
	_ = m.updatePaymentStatus(ctx, req.ProviderIntentID, resp.Status, resp.ProviderChargeID)
	return resp, nil
}

// RefundCharge routes a refund + updates the DB row.
func (m *PaymentManager) RefundCharge(ctx context.Context, req RefundRequest) (*RefundResponse, error) {
	provider, err := m.getProvider(req.Provider)
	if err != nil {
		return nil, err
	}
	resp, err := provider.RefundCharge(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("payment: %s refund: %w", req.Provider, err)
	}
	// Update the DB row's status.
	_ = m.updatePaymentStatus(ctx, req.ProviderChargeID, resp.Status, resp.ProviderRefundID)
	return resp, nil
}

// HandleWebhook dispatches a verified webhook event to the registered handler.
// Called by the webhook handlers (POST /api/payments/webhook/stripe, /paypal,
// /viva)
// AFTER ConstructWebhookEvent has verified the signature + parsed the payload.
func (m *PaymentManager) HandleWebhook(ctx context.Context, event *WebhookEvent) error {
	m.mu.RLock()
	handler, ok := m.webhookHandlers[strings.ToLower(event.EventType)]
	m.mu.RUnlock()
	if !ok {
		log.Printf("[payment] no handler registered for %s/%s — ignoring", event.Provider, event.EventType)
		return nil
	}
	if err := handler(ctx, event); err != nil {
		log.Printf("[payment] webhook handler %s/%s failed: %v", event.Provider, event.EventType, err)
		return err
	}
	// Best-effort: mark the payment row based on the event type.
	switch strings.ToLower(event.EventType) {
	case "payment_intent.succeeded", "payment.capture.completed", "transaction.payment.created":
		if intentID, _ := event.Data["provider_intent_id"].(string); intentID != "" {
			_ = m.updatePaymentStatus(ctx, intentID, StatusSucceeded, "")
		}
	case "payment_intent.payment_failed", "payment.capture.denied", "transaction.payment.failed":
		if intentID, _ := event.Data["provider_intent_id"].(string); intentID != "" {
			_ = m.updatePaymentStatus(ctx, intentID, StatusFailed, "")
		}
	case "charge.refunded", "payment.capture.refunded", "transaction.reversal.created":
		if intentID, _ := event.Data["provider_intent_id"].(string); intentID != "" {
			_ = m.updatePaymentStatus(ctx, intentID, StatusRefunded, "")
		}
	}
	return nil
}

// getProvider resolves the provider by name (thread-safe).
func (m *PaymentManager) getProvider(name string) (PaymentProvider, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.providers[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("payment: provider %q not registered (call RegisterProvider in init())", name)
	}
	return p, nil
}

// GetProvider is the public version of getProvider — used by the webhook
// handlers (StripeWebhook / PayPalWebhook / VivaWebhook) to access the provider so they
// can call ConstructWebhookEvent BEFORE delegating to HandleWebhook (which
// only takes the parsed event).
//
// Returns nil when the named provider isn't registered (e.g. PayPal webhook
// received but PayPal isn't configured).
func (m *PaymentManager) GetProvider(name string) PaymentProvider {
	p, _ := m.getProvider(name)
	return p
}

// ── DB persistence (sqlc native via the shared pgx pool) ──

// insertPaymentRecord writes one row to the payments table. Returns the new row ID.
func (m *PaymentManager) insertPaymentRecord(ctx context.Context, rec *PaymentRecord) (int64, error) {
	if m.pool == nil {
		return 0, fmt.Errorf("payment: store pool is nil")
	}
	var id int64
	err := m.pool.QueryRow(ctx, `
                INSERT INTO payments (
                        user_id, provider, provider_intent_id, provider_charge_id,
                        amount, currency, status, description, metadata
                ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
                RETURNING id
        `,
		rec.UserID, rec.Provider, rec.ProviderIntentID, rec.ProviderChargeID,
		rec.Amount, rec.Currency, string(rec.Status), rec.Description, rec.Metadata,
	).Scan(&id)
	if err != nil && err != pgx.ErrNoRows {
		return 0, fmt.Errorf("payment: insert: %w", err)
	}
	return id, nil
}

// updatePaymentStatus updates the status + provider_charge_id for a payment
// identified by its provider_intent_id. Called after confirmation / refund /
// webhook.
func (m *PaymentManager) updatePaymentStatus(ctx context.Context, providerIntentID string, status PaymentStatus, chargeID string) error {
	if m.pool == nil {
		return nil
	}
	_, err := m.pool.Exec(ctx, `
                UPDATE payments SET status = $2, provider_charge_id = COALESCE(NULLIF($3, ''), provider_charge_id), updated_at = now()
                WHERE provider_intent_id = $1
        `, providerIntentID, string(status), chargeID)
	if err != nil && err != pgx.ErrNoRows {
		return fmt.Errorf("payment: update status for %s: %w", providerIntentID, err)
	}
	return nil
}

// GetPaymentByIntentID loads one payment row by its provider_intent_id.
// Useful from webhook handlers + the user's dashboard.
func (m *PaymentManager) GetPaymentByIntentID(ctx context.Context, providerIntentID string) (*PaymentRecord, error) {
	if m.pool == nil {
		return nil, fmt.Errorf("payment: store pool is nil")
	}
	var rec PaymentRecord
	var status string
	err := m.pool.QueryRow(ctx, `
                SELECT id, user_id, provider, provider_intent_id, provider_charge_id,
                       amount, currency, status, description, metadata, created_at, updated_at
                FROM payments WHERE provider_intent_id = $1
        `, providerIntentID).Scan(
		&rec.ID, &rec.UserID, &rec.Provider, &rec.ProviderIntentID, &rec.ProviderChargeID,
		&rec.Amount, &rec.Currency, &status, &rec.Description, &rec.Metadata, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("payment: %s not found", providerIntentID)
	}
	if err != nil {
		return nil, fmt.Errorf("payment: get: %w", err)
	}
	rec.Status = PaymentStatus(status)
	return &rec, nil
}

// encodeMetadata marshals the metadata map to JSON for storage. nil → "".
func encodeMetadata(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	raw, _ := json.Marshal(m)
	return string(raw)
}

// touch time so the import stays when no row timestamps are read.
var _ = time.Second

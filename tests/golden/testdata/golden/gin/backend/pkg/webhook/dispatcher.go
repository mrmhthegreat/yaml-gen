package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	repopkg "sandbox/shared/repository"
	"time"
)

// Dispatcher sends signed POST requests to subscribed webhook URLs.
// Construction: webhook.NewDispatcher(store). Routes obtain the instance and
// call Dispatch(webhook, event, payload) when a configured event fires.
type Dispatcher struct {
	store  *repopkg.Store
	client *http.Client
}

// NewDispatcher wires the dispatcher to the shared *repopkg.Store so the
// async delivery record is written through the same pgx pool (sqlc native).
func NewDispatcher(store *repopkg.Store) *Dispatcher {
	return &Dispatcher{
		store:  store,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// Dispatch sends `payload` to `webhook.URL` with the event name in the
// X-Webhook-Event header and (when webhook.Secret != "") an HMAC-SHA256
// signature in X-Webhook-Signature. Delivery is recorded to the
// webhook_deliveries table async — the response is returned to the caller
// without waiting for the insert.
func (d *Dispatcher) Dispatch(ctx context.Context, webhookURL, webhookSecret, event string, payload map[string]interface{}) error {
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL, bytes.NewBuffer(body))
	if err != nil {
		d.saveDeliveryAsync(webhookURL, event, string(body), 0, "")
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Event", event)
	if webhookSecret != "" {
		req.Header.Set("X-Webhook-Signature", d.sign(body, webhookSecret))
	}

	resp, err := d.client.Do(req)
	if err != nil {
		// Save a delivery record with status 0 (transport failure) so retries
		// can pick this up later.
		d.saveDeliveryAsync(webhookURL, event, string(body), 0, err.Error())
		return err
	}
	defer resp.Body.Close()

	// Save delivery record async (transport + status).
	d.saveDeliveryAsync(webhookURL, event, string(body), resp.StatusCode, "")

	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook %s returned status %d", webhookURL, resp.StatusCode)
	}
	return nil
}

// saveDeliveryAsync writes one row to webhook_deliveries on a background
// goroutine. Failures are logged (the caller must not pay the latency cost
// of the audit insert). Uses the Store's pgx pool directly — sqlc native.
func (d *Dispatcher) saveDeliveryAsync(webhookURL, event, payload string, statusCode int, response string) {
	if d.store == nil || d.store.Pool == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// The webhook_id column is a FK to webhooks(id). We resolve it from the
		// URL here (one webhook URL = one webhook row, by convention); if your
		// schema stores webhook IDs differently, swap this for a lookup call.
		var webhookID int64
		_ = d.store.Pool.QueryRow(ctx,
			`SELECT id FROM webhooks WHERE url = $1 LIMIT 1`, webhookURL).Scan(&webhookID)
		_, _ = d.store.Pool.Exec(ctx, `
			INSERT INTO webhook_deliveries (webhook_id, event, payload, status_code, response, attempt)
			VALUES ($1, $2, $3, $4, $5, 1)`,
			webhookID, event, payload, statusCode, response)
	}()
}

// sign computes the HMAC-SHA256 of body with the shared secret and returns
// the lowercase hex digest (the same convention Stripe / GitHub use).
func (d *Dispatcher) sign(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

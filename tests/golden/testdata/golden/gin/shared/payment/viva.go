package payment

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// VivaWalletProvider implements PaymentProvider against Viva Wallet's Smart
// Checkout REST API using only the standard library (no SDK dependency).
//
// It carries TWO credential sets:
//   - Smart Checkout Client ID + Client Secret (OAuth2 client-credentials
//     grant) — order creation + transaction retrieval.
//   - Merchant ID + API Key (HTTP Basic auth) — the standard refund API
//     (DELETE /api/transactions/{id}) only accepts Basic auth.
//
// Mode "test" points at the demo hosts (demo-accounts / demo-api /
// demo.vivapayments.com); "live" at the production hosts.
type VivaWalletProvider struct {
	httpClient *http.Client

	mode     string // "live" | "test" (diagnostics)
	apiBase  string // OAuth2 API base — https://api.vivapayments.com | https://demo-api.vivapayments.com
	wwwBase  string // web base       — https://www.vivapayments.com | https://demo.vivapayments.com
	tokenURL string // OAuth2 token   — https://accounts.vivapayments.com/connect/token | demo-…

	clientID     string // Smart Checkout client id     (value, read from env at init)
	clientSecret string // Smart Checkout client secret (value, read from env at init)

	merchantID string // Basic-auth merchant id (refunds) — value, read from env at init
	apiKey     string // Basic-auth API key     (refunds) — value, read from env at init
	sourceCode string // payment source code (e.g. "Default")

	webhookKey    string // webhook verification key — value, read from env at init ("" = verify disabled)
	webhookKeyEnv string // env var name (diagnostics)

	// OAuth2 token cache — access tokens live ~1h; refresh 5 min early.
	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

// NewVivaWalletProvider constructs the provider from env vars. The Smart
// Checkout pair (clientIDEnv + clientSecretEnv) is REQUIRED — without it the
// provider is not wired at all. The Basic pair (merchantIDEnv + apiKeyEnv)
// is optional at construction: when the values are missing the provider
// still works for orders but RefundCharge returns a clear error.
func NewVivaWalletProvider(mode, clientIDEnv, clientSecretEnv, merchantIDEnv, apiKeyEnv, webhookKeyEnv, sourceCode string) (*VivaWalletProvider, error) {
	id := os.Getenv(clientIDEnv)
	secret := os.Getenv(clientSecretEnv)
	if id == "" || secret == "" {
		return nil, fmt.Errorf("viva: env vars %s and %s must both be set (mode=%s)",
			clientIDEnv, clientSecretEnv, mode)
	}
	p := &VivaWalletProvider{
		httpClient:    &http.Client{Timeout: 30 * time.Second},
		mode:          mode,
		clientID:      id,
		clientSecret:  secret,
		merchantID:    os.Getenv(merchantIDEnv),
		apiKey:        os.Getenv(apiKeyEnv),
		sourceCode:    sourceCode,
		webhookKey:    os.Getenv(webhookKeyEnv),
		webhookKeyEnv: webhookKeyEnv,
	}
	switch mode {
	case "live":
		p.tokenURL = "https://accounts.vivapayments.com/connect/token"
		p.apiBase = "https://api.vivapayments.com"
		p.wwwBase = "https://www.vivapayments.com"
	default: // "test" / demo
		p.tokenURL = "https://demo-accounts.vivapayments.com/connect/token"
		p.apiBase = "https://demo-api.vivapayments.com"
		p.wwwBase = "https://demo.vivapayments.com"
	}
	if p.merchantID == "" || p.apiKey == "" {
		log.Printf("[payment/viva] WARNING: env vars %s / %s not both set — order creation works but refunds will fail (the refund API uses Basic auth)",
			merchantIDEnv, apiKeyEnv)
	}
	return p, nil
}

// Name implements PaymentProvider.
func (p *VivaWalletProvider) Name() string { return ProviderViva }

// WebhookVerificationKey exposes the configured webhook verification key.
// The VivaWebhookVerify HTTP handler returns {"Key": <key>} on GET — the
// handshake Viva performs when you register / re-verify the webhook URL in
// the dashboard (Settings > API Access > Webhooks).
func (p *VivaWalletProvider) WebhookVerificationKey() string { return p.webhookKey }

// ── OAuth2 token handling ──

// vivaTokenResponse — POST /connect/token reply.
type vivaTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

// accessToken returns a cached OAuth2 access token, refreshing it ~5 minutes
// before expiry (tokens live 1h and there is no refresh_token grant —
// client_credentials just re-issues).
//
// Refs: https://developer.viva.com/integration-reference/oauth2-authentication
func (p *VivaWalletProvider) accessToken(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token != "" && time.Now().Before(p.tokenExp.Add(-5*time.Minute)) {
		return p.token, nil
	}
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("viva: token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// OAuth2 accepts the credentials either as HTTP Basic (client_id:client_secret)
	// or as form parameters — Basic is the documented shape.
	req.SetBasicAuth(p.clientID, p.clientSecret)
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("viva: token call: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("viva: token: HTTP %d: %s", resp.StatusCode, string(body))
	}
	var tok vivaTokenResponse
	if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
		return "", fmt.Errorf("viva: token: bad response: %s", string(body))
	}
	p.token = tok.AccessToken
	p.tokenExp = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	return p.token, nil
}

// basicAuthHeader returns the Basic auth header value for the legacy
// (www-host) API — base64("merchantID:apiKey").
func (p *VivaWalletProvider) basicAuthHeader() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(p.merchantID+":"+p.apiKey))
}

// doRequest performs one HTTP call and returns status + body bytes.
func (p *VivaWalletProvider) doRequest(ctx context.Context, method, rawURL string, body []byte, headers map[string]string) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return 0, nil, fmt.Errorf("viva: build %s %s: %w", method, rawURL, err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("viva: %s %s: %w", method, rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, raw, nil
}

// ── currency helpers ──

// vivaCurrencyCodes — Viva's checkout API wants ISO 4217 NUMERIC currency
// codes ("978" = EUR). Map the common alpha codes the rest of the payment
// package uses; unknown codes are omitted so the account's default
// currency applies.
var vivaCurrencyCodes = map[string]string{
	"EUR": "978", "USD": "840", "GBP": "826", "BGN": "975", "RON": "946",
	"PLN": "985", "CZK": "203", "HUF": "348", "DKK": "208", "SEK": "752",
	"NOK": "578", "CHF": "756", "ISK": "352", "ILS": "376", "AED": "784",
	"SAR": "682", "EGP": "818", "MAD": "504", "ZAR": "710",
}

// vivaCurrencyAlpha converts a numeric code back to its alpha form when
// known (used on transaction / refund responses so the rest of the app sees
// the same "EUR"-style codes the other providers return).
func vivaCurrencyAlpha(numeric string) string {
	for alpha, num := range vivaCurrencyCodes {
		if num == numeric {
			return alpha
		}
	}
	return numeric
}

// ── order / transaction wire types ──

// vivaOrderRequest — POST /checkout/v2/orders body. Only amount is required.
type vivaOrderRequest struct {
	Amount       int64  `json:"amount"`
	CurrencyCode string `json:"currencyCode,omitempty"` // ISO 4217 numeric ("978"); "" = account default
	SourceCode   string `json:"sourceCode,omitempty"`   // payment source (default "Default")
	CustomerTrns string `json:"customerTrns,omitempty"` // friendly text shown to the customer
	MerchantTrns string `json:"merchantTrns,omitempty"` // private merchant-side reference
}

// vivaOrderResponse — POST /checkout/v2/orders reply.
type vivaOrderResponse struct {
	OrderCode int64 `json:"orderCode"`
}

// vivaTxOAuth — GET /checkout/v2/transactions/{id} reply (camelCase JSON).
type vivaTxOAuth struct {
	TransactionID string `json:"transactionId"`
	StatusID      string `json:"statusId"` // F=captured, A=authorized, X=cancelled, E=error, I=incomplete
	Amount        int64  `json:"amount"`
	CurrencyCode  string `json:"currencyCode"`
	OrderCode     int64  `json:"orderCode"`
}

// vivaTxBasic — the legacy www-host API returns PascalCase JSON.
type vivaTxBasic struct {
	TransactionID string `json:"TransactionId"`
	StatusID      string `json:"StatusId"`
	Amount        int64  `json:"Amount"`
	CurrencyCode  string `json:"CurrencyCode"`
	OrderCode     int64  `json:"OrderCode"`
}

// CreatePaymentIntent creates a Viva payment order and returns the order
// code + the Smart Checkout redirect URL the frontend sends the customer to.
//
// The customer pays on Viva's hosted page; on return the frontend calls
// /api/payments/confirm with the transactionId from the redirect query
// string (the `t` parameter) or with the orderCode.
//
// Refs: https://developer.viva.com/tutorials/payments/create-a-payment-order
func (p *VivaWalletProvider) CreatePaymentIntent(ctx context.Context, req PaymentIntentRequest, userID string) (*PaymentIntentResponse, error) {
	token, err := p.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	orderReq := vivaOrderRequest{
		Amount:       req.Amount,
		CurrencyCode: vivaCurrencyCodes[currency], // "" when unknown → account default
		SourceCode:   p.sourceCode,
		CustomerTrns: req.Description,
		MerchantTrns: fmt.Sprintf("user_%v", userID),
	}
	body, err := json.Marshal(orderReq)
	if err != nil {
		return nil, fmt.Errorf("viva: marshal order: %w", err)
	}
	status, raw, err := p.doRequest(ctx, http.MethodPost, p.apiBase+"/checkout/v2/orders", body,
		map[string]string{
			"Authorization": "Bearer " + token,
			"Content-Type":  "application/json",
		})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("viva: create order: HTTP %d: %s", status, string(raw))
	}
	var order vivaOrderResponse
	if err := json.Unmarshal(raw, &order); err != nil || order.OrderCode == 0 {
		return nil, fmt.Errorf("viva: create order: bad response: %s", string(raw))
	}
	orderCode := strconv.FormatInt(order.OrderCode, 10)
	// Smart Checkout redirect — `?ref=` is the classic documented form
	// (`?id=` works too and can carry `&color=` branding params).
	checkoutURL := p.wwwBase + "/web/checkout?ref=" + orderCode
	return &PaymentIntentResponse{
		Provider:         ProviderViva,
		ProviderIntentID: orderCode,
		ApprovalURL:      checkoutURL,
		Amount:           req.Amount,
		Currency:         currency,
	}, nil
}

// ConfirmPaymentIntent verifies the outcome of a Smart Checkout payment.
//
// ProviderIntentID may be either:
//   - a transactionId (GUID, e.g. from the redirect URL's `t` query param)
//     → GET /checkout/v2/transactions/{id} (OAuth2, camelCase reply)
//   - an orderCode (16-digit number) → GET /api/transactions/?ordercode=
//     (Basic auth, PascalCase reply; the first captured transaction wins)
//
// Refs: https://developer.viva.com/tutorials/payments/verify-a-payment
func (p *VivaWalletProvider) ConfirmPaymentIntent(ctx context.Context, req ConfirmRequest) (*ConfirmResponse, error) {
	id := strings.TrimSpace(req.ProviderIntentID)
	if id == "" {
		return nil, fmt.Errorf("viva: confirm: empty provider_intent_id")
	}
	if looksLikeVivaTransactionID(id) {
		return p.confirmByTransactionID(ctx, id)
	}
	return p.confirmByOrderCode(ctx, id)
}

// looksLikeVivaTransactionID — Viva transaction ids are GUIDs
// (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx): 36 chars, 4 dashes.
func looksLikeVivaTransactionID(s string) bool {
	return len(s) == 36 && strings.Count(s, "-") == 4
}

// confirmByTransactionID — OAuth2 retrieve-transaction path.
func (p *VivaWalletProvider) confirmByTransactionID(ctx context.Context, txID string) (*ConfirmResponse, error) {
	token, err := p.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	status, raw, err := p.doRequest(ctx, http.MethodGet,
		p.apiBase+"/checkout/v2/transactions/"+txID, nil,
		map[string]string{"Authorization": "Bearer " + token})
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return &ConfirmResponse{Provider: ProviderViva, Status: StatusPending},
			fmt.Errorf("viva: transaction %s not found yet", txID)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("viva: get transaction: HTTP %d: %s", status, string(raw))
	}
	var tx vivaTxOAuth
	if err := json.Unmarshal(raw, &tx); err != nil {
		return nil, fmt.Errorf("viva: get transaction: bad response: %s", string(raw))
	}
	return &ConfirmResponse{
		Provider:         ProviderViva,
		Status:           vivaTxStatusToPaymentStatus(tx.StatusID),
		ProviderChargeID: tx.TransactionID,
		Amount:           tx.Amount,
		Currency:         vivaCurrencyAlpha(tx.CurrencyCode),
	}, nil
}

// confirmByOrderCode — legacy Basic-auth transactions-by-order path.
func (p *VivaWalletProvider) confirmByOrderCode(ctx context.Context, orderCode string) (*ConfirmResponse, error) {
	if p.merchantID == "" || p.apiKey == "" {
		return nil, fmt.Errorf("viva: confirm by order code needs the Basic-auth credentials (merchant id + API key)")
	}
	q := url.Values{}
	q.Set("ordercode", orderCode)
	status, raw, err := p.doRequest(ctx, http.MethodGet,
		p.wwwBase+"/api/transactions/?"+q.Encode(), nil,
		map[string]string{"Authorization": p.basicAuthHeader()})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("viva: transactions by order: HTTP %d: %s", status, string(raw))
	}
	// The endpoint answers with a bare JSON array; be tolerant of a
	// {"Transactions":[...]} wrapper too.
	var txs []vivaTxBasic
	if err := json.Unmarshal(raw, &txs); err != nil {
		var wrap struct {
			Transactions []vivaTxBasic `json:"Transactions"`
		}
		if err2 := json.Unmarshal(raw, &wrap); err2 != nil {
			return nil, fmt.Errorf("viva: transactions by order: bad response: %s", string(raw))
		}
		txs = wrap.Transactions
	}
	if len(txs) == 0 {
		// No transactions yet → the customer has not completed checkout.
		return &ConfirmResponse{Provider: ProviderViva, Status: StatusPending}, nil
	}
	// Prefer the first captured (StatusId F) transaction; else the first one.
	chosen := txs[0]
	for _, tx := range txs {
		if strings.EqualFold(tx.StatusID, "F") {
			chosen = tx
			break
		}
	}
	return &ConfirmResponse{
		Provider:         ProviderViva,
		Status:           vivaTxStatusToPaymentStatus(chosen.StatusID),
		ProviderChargeID: chosen.TransactionID,
		Amount:           chosen.Amount,
		Currency:         vivaCurrencyAlpha(chosen.CurrencyCode),
	}, nil
}

// RefundCharge issues a refund via Viva's "cancel transaction" API.
//
// DELETE /api/transactions/{transactionId} — the STANDARD refund path
// (universally available, Basic auth, T+2 settlement). Pass ?amount= (minor
// units) for a partial refund; omit it for a full refund.
//
// Refs: https://developer.viva.com/tutorials/payments/issue-a-refund
func (p *VivaWalletProvider) RefundCharge(ctx context.Context, req RefundRequest) (*RefundResponse, error) {
	if p.merchantID == "" || p.apiKey == "" {
		return nil, fmt.Errorf("viva: refund needs the Basic-auth credentials (merchant id + API key) — set the env vars and restart")
	}
	txID := strings.TrimSpace(req.ProviderChargeID)
	if txID == "" {
		return nil, fmt.Errorf("viva: refund: empty provider_charge_id")
	}
	q := url.Values{}
	if req.Amount != nil && *req.Amount > 0 {
		q.Set("amount", strconv.FormatInt(*req.Amount, 10))
	}
	if p.sourceCode != "" && p.sourceCode != "Default" {
		q.Set("sourceCode", p.sourceCode)
	}
	endpoint := p.wwwBase + "/api/transactions/" + txID
	if enc := q.Encode(); enc != "" {
		endpoint += "?" + enc
	}
	status, raw, err := p.doRequest(ctx, http.MethodDelete, endpoint, nil,
		map[string]string{"Authorization": p.basicAuthHeader()})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("viva: refund: HTTP %d: %s", status, string(raw))
	}
	var refund struct {
		TransactionID string `json:"TransactionId"`
		StatusID      string `json:"StatusId"`
		Amount        int64  `json:"Amount"`
	}
	if err := json.Unmarshal(raw, &refund); err != nil {
		return nil, fmt.Errorf("viva: refund: bad response: %s", string(raw))
	}
	resp := &RefundResponse{
		Provider:         ProviderViva,
		ProviderRefundID: refund.TransactionID,
		Status:           vivaRefundStatusToPaymentStatus(refund.StatusID),
		Amount:           refund.Amount,
	}
	if req.Amount != nil && *req.Amount > 0 {
		resp.Amount = *req.Amount
	}
	return resp, nil
}

// ── webhooks ──

// Viva webhook EventTypeId values (developer.viva.com/webhooks-for-payments).
const (
	vivaEventPaymentCreated  = 1796 // Transaction Payment Created — payment succeeded
	vivaEventReversalCreated = 1797 // Transaction Reversal Created — refund actioned
	vivaEventPaymentFailed   = 1798 // Transaction Payment Failed
	vivaEventPriceCalculated = 1799 // Transaction Price Calculated (commission)
	vivaEventAccountTx       = 2054 // Account Transaction (wallet balance change)
	vivaEventOrderUpdated    = 4865 // Order Updated (e.g. order cancelled)
)

// vivaWebhookEnvelope — the envelope every Viva webhook arrives in.
//
// NOTE: EventData is kept as raw JSON so 16-digit order codes survive
// round-tripping (float64 would silently lose precision) — it is decoded
// with json.Decoder.UseNumber().
type vivaWebhookEnvelope struct {
	Key         string          `json:"Key"`
	EventTypeId int             `json:"EventTypeId"`
	MessageId   string          `json:"MessageId"`
	EventData   json.RawMessage `json:"EventData"`
	Created     string          `json:"Created"`
}

// ConstructWebhookEvent verifies + parses a Viva webhook.
//
// Viva does NOT sign webhook bodies. Instead every payload carries a `Key`
// field that must equal the webhook verification key generated in the Viva
// dashboard (Settings > API Access > Webhooks). When a key is configured
// here, a mismatch is a hard error; a payload without a Key is accepted
// with a loud warning (development fallback — pair with an IP allowlist in
// production, see the Viva docs).
func (p *VivaWalletProvider) ConstructWebhookEvent(_ context.Context, payload []byte, _ map[string]string) (*WebhookEvent, error) {
	var env vivaWebhookEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil, fmt.Errorf("viva: parse webhook payload: %w", err)
	}
	// Verification-key check.
	switch {
	case p.webhookKey == "":
		log.Printf("[payment/viva] WARNING: webhook verification key not configured (env %s) — accepting unverified webhook; DO NOT USE IN PRODUCTION", p.webhookKeyEnv)
	case env.Key == "":
		log.Printf("[payment/viva] WARNING: webhook payload has no Key field — accepting unverified webhook; DO NOT USE IN PRODUCTION")
	case env.Key != p.webhookKey:
		return nil, fmt.Errorf("viva: webhook verification key mismatch")
	}

	// EventData → map, keeping numbers as json.Number (exact order codes).
	data := map[string]interface{}{}
	if len(env.EventData) > 0 {
		dec := json.NewDecoder(bytes.NewReader(env.EventData))
		dec.UseNumber()
		if err := dec.Decode(&data); err != nil {
			return nil, fmt.Errorf("viva: parse webhook EventData: %w", err)
		}
	}

	// Normalise the IDs the manager's dispatcher looks for. Viva sends
	// PascalCase field names; orderCode arrives as a NUMBER (16 digits).
	eventType := vivaEventName(env.EventTypeId)
	if oc := vivaOrderCodeString(data["OrderCode"]); oc != "" {
		data["provider_intent_id"] = oc
	} else if oc := vivaOrderCodeString(data["orderCode"]); oc != "" {
		data["provider_intent_id"] = oc
	}
	if txID, _ := data["TransactionId"].(string); txID != "" {
		data["provider_charge_id"] = txID
	} else if txID, _ := data["transactionId"].(string); txID != "" {
		data["provider_charge_id"] = txID
	}
	data["event_type_id"] = env.EventTypeId

	return &WebhookEvent{
		Provider:        ProviderViva,
		EventType:       eventType,
		ProviderEventID: env.MessageId,
		Data:            data,
	}, nil
}

// vivaEventName maps EventTypeId → the package's lowercase dotted event
// names (the manager dispatches on strings.ToLower(event type)):
//
//	1796 → transaction.payment.created
//	1797 → transaction.reversal.created
//	1798 → transaction.payment.failed
//	4865 → order.updated
func vivaEventName(typeID int) string {
	switch typeID {
	case vivaEventPaymentCreated:
		return "transaction.payment.created"
	case vivaEventReversalCreated:
		return "transaction.reversal.created"
	case vivaEventPaymentFailed:
		return "transaction.payment.failed"
	case vivaEventPriceCalculated:
		return "transaction.price.calculated"
	case vivaEventAccountTx:
		return "account.transaction.created"
	case vivaEventOrderUpdated:
		return "order.updated"
	default:
		return fmt.Sprintf("viva.event.%d", typeID)
	}
}

// vivaOrderCodeString pulls the order code out of a webhook EventData value
// without losing precision (json.Number keeps the exact digits).
func vivaOrderCodeString(v interface{}) string {
	switch n := v.(type) {
	case json.Number:
		return n.String()
	case string:
		return n
	case float64:
		return strconv.FormatInt(int64(n), 10)
	}
	return ""
}

// vivaTxStatusToPaymentStatus maps a Viva transaction StatusId → PaymentStatus.
// F = finished/captured, A = authorized (pre-auth), X = cancelled,
// E = error, I = incomplete.
func vivaTxStatusToPaymentStatus(s string) PaymentStatus {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "F":
		return StatusSucceeded
	case "A":
		return StatusPending
	case "X":
		return StatusCancelled
	case "E", "I":
		return StatusFailed
	default:
		return StatusPending
	}
}

// vivaRefundStatusToPaymentStatus maps a refund transaction StatusId.
func vivaRefundStatusToPaymentStatus(s string) PaymentStatus {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "F":
		return StatusRefunded
	case "E":
		return StatusFailed
	default:
		return StatusPending
	}
}

// init registers the VivaWalletProvider IF payment.gateways.viva is
// configured AND the Smart Checkout env vars are set.
func init() {
	id := os.Getenv("VIVA_CLIENT_ID")
	secret := os.Getenv("VIVA_CLIENT_SECRET")
	if id == "" || secret == "" {
		log.Printf("[payment/viva] env vars VIVA_CLIENT_ID and VIVA_CLIENT_SECRET must both be set — viva provider will not be wired")
		return
	}
	p, err := NewVivaWalletProvider("test", "VIVA_CLIENT_ID", "VIVA_CLIENT_SECRET", "VIVA_MERCHANT_ID", "VIVA_API_KEY", "VIVA_WEBHOOK_KEY", "Default")
	if err != nil {
		log.Printf("[payment/viva] init failed: %v", err)
		return
	}
	vivaProviderQueue = append(vivaProviderQueue, p)
}

// vivaProviderQueue — same pattern as stripeProviderQueue / paypalProviderQueue.
var vivaProviderQueue []PaymentProvider

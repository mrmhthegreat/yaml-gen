package modules

import (
	"fmt"
	"regexp"
)

// Payment — payment gateway integration config.
//
// The generator emits a working Stripe + PayPal + Viva Wallet payment
// integration:
//   - pkg/payment/types.go      — common types (PaymentIntent, Charge, Refund,
//     PaymentProvider interface) — always emitted when payment.enabled
//   - pkg/payment/manager.go    — PaymentManager that routes to providers —
//     always emitted when payment.enabled
//   - pkg/payment/stripe.go     — StripeProvider using stripe-go SDK — when
//     payment.gateways.stripe is set
//   - pkg/payment/paypal.go     — PayPalProvider using paypal SDK — when
//     payment.gateways.paypal is set
//   - pkg/payment/viva.go       — VivaWalletProvider using plain net/http
//     (Smart Checkout REST API, no SDK dependency) — when
//     payment.gateways.viva is set
//   - internal/api/handlers/payment.go — REST endpoints (POST /api/payments/intent,
//     /confirm, /webhook/stripe, /webhook/paypal, /webhook/viva) — when
//     controller.enabled
//   - internal/db/schema/payments.sql + internal/db/queries/payments.sql —
//     payments table + sqlc queries — always when payment.enabled
//
// Supported gateways (per gateway key under .Gateways):
//   - stripe  — requires SecretKeyEnv + (optional) WebhookSecretEnv
//   - paypal  — requires ClientIDEnv + ClientSecretEnv + (optional) WebhookIDEnv
//   - viva    — requires ClientIDEnv + ClientSecretEnv (Smart Checkout OAuth2)
//   - MerchantIDEnv + APIKeyEnv (Basic auth, needed for refunds)
//   - (optional) WebhookSecretEnv (webhook verification key) + SourceCode
//
// Multiple gateways may be enabled at once. Each gateway's *_env keys hold
// the NAMES of env vars (not the values themselves).
type Payment struct {
	Enabled    bool                      `yaml:"enabled"`
	Gateways   map[string]PaymentGateway `yaml:"gateways,omitempty"`
	Controller *PaymentController        `yaml:"controller,omitempty"`
}

// PaymentController — REST API endpoints. Mounted at /api/payments by default.
// The webhook endpoints (POST /webhook/stripe, /webhook/paypal,
// /webhook/viva) are NOT behind auth — they receive callbacks from the
// gateway and authenticate via signature / verification-key checks instead.
type PaymentController struct {
	Enabled    bool     `yaml:"enabled"`
	BasePath   string   `yaml:"base_path,omitempty"`
	Middleware []string `yaml:"middleware,omitempty"` // applied to non-webhook routes only
}

// PaymentGateway — one gateway's config. The fields used depend on the
// gateway key:
//
//   - stripe: SecretKeyEnv (required), WebhookSecretEnv (optional)
//   - paypal: ClientIDEnv (required), ClientSecretEnv (required), WebhookIDEnv (optional)
//   - viva:   ClientIDEnv + ClientSecretEnv (required — Smart Checkout OAuth2
//     credentials from Settings > API Access), MerchantIDEnv + APIKeyEnv
//     (required — Basic-auth credentials used by the refund API),
//     WebhookSecretEnv (optional — the webhook verification key from
//     Settings > API Access > Webhooks), SourceCode (optional — payment
//     source code, defaults to "Default")
//
// Unknown gateways are a hard error so the user sees the typo immediately.
type PaymentGateway struct {
	SecretKeyEnv     string `yaml:"secret_key_env,omitempty"`     // stripe: sk_live_xxx
	WebhookSecretEnv string `yaml:"webhook_secret_env,omitempty"` // stripe: whsec_xxx | viva: webhook verification key
	ClientIDEnv      string `yaml:"client_id_env,omitempty"`      // paypal: client id | viva: Smart Checkout client id
	ClientSecretEnv  string `yaml:"client_secret_env,omitempty"`  // paypal: client secret | viva: Smart Checkout client secret
	WebhookIDEnv     string `yaml:"webhook_id_env,omitempty"`     // paypal: webhook id
	MerchantIDEnv    string `yaml:"merchant_id_env,omitempty"`    // viva: merchant id (Basic auth — refunds)
	APIKeyEnv        string `yaml:"api_key_env,omitempty"`        // viva: API key (Basic auth — refunds)
	SourceCode       string `yaml:"source_code,omitempty"`        // viva: payment source code (plain value, not an env var)
	Mode             string `yaml:"mode,omitempty"`               // "live" | "test" (default "test")
}

// supportedPaymentGateways — every gateway name the loader recognises.
var supportedPaymentGateways = map[string]bool{
	"stripe": true,
	"paypal": true,
	"viva":   true,
}

// envNameRe — env var name shape: UPPER_SNAKE_CASE.
var paymentEnvNameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// Validate — every gateway in the map must be known + the required env
// vars for that gateway must be set (and look like env var names).
//
//   - stripe: SecretKeyEnv required.
//   - paypal: ClientIDEnv + ClientSecretEnv required.
//   - viva:   ClientIDEnv + ClientSecretEnv + MerchantIDEnv + APIKeyEnv
//     required (OAuth2 for orders/transactions, Basic for refunds).
//
// Mode defaults to "test" when unset; "live" or "test" only.
func (p *Payment) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !p.Enabled {
		return out
	}
	if len(p.Gateways) == 0 {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "payment",
			Path:     "payment.gateways",
			Code:     "payment.no_gateways",
			Message:  "payment.enabled=true but gateways map is empty — no gateway will be wired.",
		})
		return out
	}
	for name, gw := range p.Gateways {
		if !supportedPaymentGateways[name] {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "payment",
				Path:     "payment.gateways." + name,
				Code:     "payment.gateway_unknown",
				Message:  fmt.Sprintf("payment.gateways.%s: %q is not a supported gateway. Valid: stripe, paypal, viva.", name, name),
			})
			continue
		}
		// Mode check.
		if gw.Mode == "" {
			// default to "test" — don't emit; the loader will fill it.
		} else if gw.Mode != "live" && gw.Mode != "test" {
			out = append(out, ValidationError{
				Severity: SeverityError,
				Module:   "payment",
				Path:     "payment.gateways." + name + ".mode",
				Code:     "payment.bad_mode",
				Message:  fmt.Sprintf("payment.gateways.%s.mode must be 'live' or 'test' (got %q).", name, gw.Mode),
			})
		}
		switch name {
		case "stripe":
			if gw.SecretKeyEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.stripe.secret_key_env",
					Code:     "payment.stripe_no_secret",
					Message:  "payment.gateways.stripe requires secret_key_env (env var name holding your Stripe secret key).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.SecretKeyEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.stripe.secret_key_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.stripe.secret_key_env %q must be an UPPER_CASE env var name (e.g. STRIPE_SECRET_KEY).", gw.SecretKeyEnv),
				})
			}
			if gw.WebhookSecretEnv != "" && !paymentEnvNameRe.MatchString(gw.WebhookSecretEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.stripe.webhook_secret_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.stripe.webhook_secret_env %q must be an UPPER_CASE env var name.", gw.WebhookSecretEnv),
				})
			}
		case "paypal":
			if gw.ClientIDEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.paypal.client_id_env",
					Code:     "payment.paypal_no_client_id",
					Message:  "payment.gateways.paypal requires client_id_env (env var name holding your PayPal client id).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.ClientIDEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.paypal.client_id_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.paypal.client_id_env %q must be an UPPER_CASE env var name (e.g. PAYPAL_CLIENT_ID).", gw.ClientIDEnv),
				})
			}
			if gw.ClientSecretEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.paypal.client_secret_env",
					Code:     "payment.paypal_no_client_secret",
					Message:  "payment.gateways.paypal requires client_secret_env (env var name holding your PayPal client secret).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.ClientSecretEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.paypal.client_secret_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.paypal.client_secret_env %q must be an UPPER_CASE env var name.", gw.ClientSecretEnv),
				})
			}
			if gw.WebhookIDEnv != "" && !paymentEnvNameRe.MatchString(gw.WebhookIDEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.paypal.webhook_id_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.paypal.webhook_id_env %q must be an UPPER_CASE env var name.", gw.WebhookIDEnv),
				})
			}
		case "viva":
			// Viva Wallet needs TWO credential sets: the Smart Checkout
			// OAuth2 pair (client id + secret — order creation + transaction
			// retrieval) and the Basic-auth pair (merchant id + API key —
			// the standard refund API only accepts Basic auth).
			if gw.ClientIDEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.client_id_env",
					Code:     "payment.viva_no_client_id",
					Message:  "payment.gateways.viva requires client_id_env (env var name holding your Viva Smart Checkout client id).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.ClientIDEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.client_id_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.viva.client_id_env %q must be an UPPER_CASE env var name (e.g. VIVA_CLIENT_ID).", gw.ClientIDEnv),
				})
			}
			if gw.ClientSecretEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.client_secret_env",
					Code:     "payment.viva_no_client_secret",
					Message:  "payment.gateways.viva requires client_secret_env (env var name holding your Viva Smart Checkout client secret).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.ClientSecretEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.client_secret_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.viva.client_secret_env %q must be an UPPER_CASE env var name.", gw.ClientSecretEnv),
				})
			}
			if gw.MerchantIDEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.merchant_id_env",
					Code:     "payment.viva_no_merchant_id",
					Message:  "payment.gateways.viva requires merchant_id_env (env var name holding your Viva merchant id — the refund API uses Basic auth with merchant id + API key).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.MerchantIDEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.merchant_id_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.viva.merchant_id_env %q must be an UPPER_CASE env var name (e.g. VIVA_MERCHANT_ID).", gw.MerchantIDEnv),
				})
			}
			if gw.APIKeyEnv == "" {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.api_key_env",
					Code:     "payment.viva_no_api_key",
					Message:  "payment.gateways.viva requires api_key_env (env var name holding your Viva API key — the refund API uses Basic auth with merchant id + API key).",
				})
			} else if !paymentEnvNameRe.MatchString(gw.APIKeyEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.api_key_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.viva.api_key_env %q must be an UPPER_CASE env var name (e.g. VIVA_API_KEY).", gw.APIKeyEnv),
				})
			}
			if gw.WebhookSecretEnv != "" && !paymentEnvNameRe.MatchString(gw.WebhookSecretEnv) {
				out = append(out, ValidationError{
					Severity: SeverityError,
					Module:   "payment",
					Path:     "payment.gateways.viva.webhook_secret_env",
					Code:     "payment.bad_env_name",
					Message:  fmt.Sprintf("payment.gateways.viva.webhook_secret_env %q must be an UPPER_CASE env var name (e.g. VIVA_WEBHOOK_KEY).", gw.WebhookSecretEnv),
				})
			}
		}
	}
	return out
}

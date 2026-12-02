package generator

import (
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// PaymentContext is the per-run template context.
type PaymentContext struct {
	Config  *config.Config
	Project *modules.Project
	Payment *modules.Payment
	UserID  UserIDTypeInfo
	Module  string
	Paths   PathsInfo

	// Derived / normalized fields.
	HasStripe             bool
	HasPaypal             bool
	StripeMode            string // "live" | "test"
	PaypalMode            string
	StripeSecretEnv       string // env var name (e.g. STRIPE_SECRET_KEY)
	StripeWebhookEnv      string // env var name (e.g. STRIPE_WEBHOOK_SECRET)
	PaypalClientIDEnv     string
	PaypalClientSecretEnv string
	PaypalWebhookIDEnv    string

	// Viva Wallet (Smart Checkout — plain net/http REST, no SDK).
	HasViva             bool
	VivaMode            string // "live" | "test"
	VivaClientIDEnv     string // env var name (e.g. VIVA_CLIENT_ID)
	VivaClientSecretEnv string // env var name (e.g. VIVA_CLIENT_SECRET)
	VivaMerchantIDEnv   string // env var name (e.g. VIVA_MERCHANT_ID) — Basic auth (refunds)
	VivaAPIKeyEnv       string // env var name (e.g. VIVA_API_KEY) — Basic auth (refunds)
	VivaWebhookKeyEnv   string // env var name (e.g. VIVA_WEBHOOK_KEY) — webhook verification key
	VivaSourceCode      string // payment source code (plain value, default "Default")

	HasController  bool
	ControllerPath string // "/api/payments"
}

func (g *Generator) buildPaymentContext() *PaymentContext {
	cfg := g.Config
	if cfg.Payment == nil || !cfg.Payment.Enabled {
		return nil
	}
	p := cfg.Payment
	ctx := &PaymentContext{
		Config:  cfg,
		Project: &cfg.Project,
		Payment: p,
		Paths:   g.resolvePaths(),
		UserID:  g.resolveUserIDType(),
		Module:  cfg.Project.Module,
	}

	// Stripe gateway.
	if gw, ok := p.Gateways["stripe"]; ok {
		ctx.HasStripe = true
		ctx.StripeSecretEnv = gw.SecretKeyEnv
		ctx.StripeWebhookEnv = gw.WebhookSecretEnv
		ctx.StripeMode = or2(gw.Mode, "test")
	}

	// PayPal gateway.
	if gw, ok := p.Gateways["paypal"]; ok {
		ctx.HasPaypal = true
		ctx.PaypalClientIDEnv = gw.ClientIDEnv
		ctx.PaypalClientSecretEnv = gw.ClientSecretEnv
		ctx.PaypalWebhookIDEnv = gw.WebhookIDEnv
		ctx.PaypalMode = or2(gw.Mode, "test")
	}

	// Viva Wallet gateway (Smart Checkout).
	if gw, ok := p.Gateways["viva"]; ok {
		ctx.HasViva = true
		ctx.VivaClientIDEnv = gw.ClientIDEnv
		ctx.VivaClientSecretEnv = gw.ClientSecretEnv
		ctx.VivaMerchantIDEnv = gw.MerchantIDEnv
		ctx.VivaAPIKeyEnv = gw.APIKeyEnv
		ctx.VivaWebhookKeyEnv = gw.WebhookSecretEnv
		ctx.VivaSourceCode = or2(gw.SourceCode, "Default")
		ctx.VivaMode = or2(gw.Mode, "test")
	}

	// Controller.
	if p.Controller != nil && p.Controller.Enabled {
		ctx.HasController = true
		base := strings.TrimSpace(p.Controller.BasePath)
		if base == "" {
			base = "/api/payments"
		}
		ctx.ControllerPath = strings.TrimRight(base, "/")
	}
	return ctx
}

// GeneratePayment emits the payment integration when payment.enabled = true.
//
// Files emit under <project.dir>/pkg/payment/ + <project.dir>/internal/api/handlers/
// + top-level internal/db/schema + internal/db/queries (per the share convention
// — the payment package isn't in the share.layers list, so it's service-specific).
func (g *Generator) GeneratePayment() error {
	ctx := g.buildPaymentContext()
	if ctx == nil {
		return nil
	}

	dir := ctx.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}

	// types.go — always emitted (common types + interface).
	if err := g.RenderTo("shared/pkg/payment/types.go",
		g.resolvePaths().PaymentDir+"/types.go", ctx); err != nil {
		return err
	}

	// manager.go — always emitted (PaymentManager orchestrates providers).
	if err := g.RenderTo("shared/pkg/payment/manager.go",
		g.resolvePaths().PaymentDir+"/manager.go", ctx); err != nil {
		return err
	}

	// stripe.go — only when stripe is configured.
	if ctx.HasStripe {
		if err := g.RenderTo("shared/pkg/payment/stripe.go",
			g.resolvePaths().PaymentDir+"/stripe.go", ctx); err != nil {
			return err
		}
	}

	// paypal.go — only when paypal is configured.
	if ctx.HasPaypal {
		if err := g.RenderTo("shared/pkg/payment/paypal.go",
			g.resolvePaths().PaymentDir+"/paypal.go", ctx); err != nil {
			return err
		}
	}

	// viva.go — only when viva is configured.
	if ctx.HasViva {
		if err := g.RenderTo("shared/pkg/payment/viva.go",
			g.resolvePaths().PaymentDir+"/viva.go", ctx); err != nil {
			return err
		}
	}

	// handlers.go — REST endpoints, only when controller.enabled.
	if ctx.HasController {
		if err := g.RenderTo("internal/api/handlers/pay_handlers.go",
			prefix+"internal/api/handlers/payment.go", ctx); err != nil {
			return err
		}
	}

	// SQL schema + queries — always emitted (sqlc native; the user runs
	// psql + sqlc generate to materialise the typed query wrappers).
	if err := g.RenderTo("shared/db/payments_schema.sql",
		g.resolvePaths().DBDir+"/schema/payments.sql", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/db/payments_queries.sql",
		g.resolvePaths().DBDir+"/queries/payments.sql", ctx); err != nil {
		return err
	}

	return nil
}

package modules

// Webhooks — external system event subscription.
type Webhooks struct {
	Enabled       bool             `yaml:"enabled"`
	RetryAttempts int              `yaml:"retry_attempts,omitempty"`
	Timeout       string           `yaml:"timeout,omitempty"`
	Events        []string         `yaml:"events,omitempty"`
	Delivery      *WebhookDelivery `yaml:"delivery,omitempty"`
}

// WebhookDelivery — delivery persistence.
type WebhookDelivery struct {
	Storage string `yaml:"storage,omitempty"` // database | log
}

// Validate — events list must not be empty when enabled.
func (w *Webhooks) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !w.Enabled {
		return out
	}
	if len(w.Events) == 0 {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "webhooks",
			Path:     "webhooks.events",
			Code:     "webhooks.no_events",
			Message:  "webhooks.enabled=true but events list is empty — no events will fire.",
		})
	}
	return out
}

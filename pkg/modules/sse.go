package modules

// SSE — Server-Sent Events.
type SSE struct {
	Enabled  bool     `yaml:"enabled"`
	Endpoint string   `yaml:"endpoint,omitempty"`
	Events   []string `yaml:"events,omitempty"`
}

// Validate — endpoint must be set.
func (s *SSE) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !s.Enabled {
		return out
	}
	if s.Endpoint == "" {
		out = append(out, ValidationError{
			Severity: SeverityWarning,
			Module:   "sse",
			Path:     "sse.endpoint",
			Code:     "sse.endpoint_defaulted",
			Message:  "sse.endpoint is empty — defaulting to /api/events/stream.",
		})
	}
	return out
}

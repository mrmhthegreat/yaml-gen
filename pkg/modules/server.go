package modules

import "strings"

// Server — HTTP server constraints.
type Server struct {
        Port                string `yaml:"port,omitempty"`
        DefaultPort         string `yaml:"default_port,omitempty"`
        BodyLimit           string `yaml:"body_limit,omitempty"`
        BodyLimitDescription string `yaml:"body_limit_description,omitempty"`
        PassLocalsToViews   bool   `yaml:"pass_locals_to_views,omitempty"`
        ReadTimeout         string `yaml:"read_timeout,omitempty"`
        WriteTimeout        string `yaml:"write_timeout,omitempty"`
        GracefulShutdown    string `yaml:"graceful_shutdown,omitempty"`
        IdleTimeout         string `yaml:"idle_timeout,omitempty"`

        // JSONEncoder — the JSON library the generated service uses.
        //   "" (default) → encoding/json (standard library)
        //   "sonic"      → github.com/bytedance/sonic (high-performance)
        // Fiber: already wires sonic via fiber.Config{JSONEncoder: sonic.Marshal}
        // Gin:   gin uses encoding/json by default; when "sonic" is set, the
        //        generated main.go sets up a custom render function.
        // Chi:   the writeJSON helper uses sonic.Marshal instead of json.NewEncoder.
        JSONEncoder string `yaml:"json_encoder,omitempty"`

        // LoggerType — the structured logging library the generated service uses.
        //   "" (default) / "text" → the framework's built-in text logger
        //   "zap"                 → go.uber.org/zap (structured logging)
        LoggerType string `yaml:"logger_type,omitempty"`
}

// Features — top-level feature toggles.
type Features struct {
        CronJobs bool `yaml:"cron_jobs,omitempty"`
}

// Validate — Server port should be set.
func (s *Server) Validate(_ *Config) []ValidationError {
        var out []ValidationError
        if s.Port == "" && s.DefaultPort == "" {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "server",
                        Path:     "server.port",
                        Code:     "server.port_defaulted",
                        Message:  "server.port is empty — defaulting to 3000.",
                })
        }
        // common typo: someone wrote a Go expression string but used spaces.
        if s.BodyLimit != "" && strings.Contains(s.BodyLimit, " ") && !strings.Contains(s.BodyLimit, "*") {
                out = append(out, ValidationError{
                        Severity: SeverityWarning,
                        Module:   "server",
                        Path:     "server.body_limit",
                        Code:     "server.body_limit_suspicious",
                        Message:  "server.body_limit contains spaces but no '*' — looks like a Go expression; ensure it parses.",
                })
        }
        return out
}

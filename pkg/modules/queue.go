package modules

import (
	"fmt"
)

// Queue — background job queue.
type Queue struct {
	Enabled       bool       `yaml:"enabled"`
	Driver         string     `yaml:"driver,omitempty"`       // redis | sqs
	Workers        int        `yaml:"workers,omitempty"`
	RetryAttempts  int        `yaml:"retry_attempts,omitempty"`
	RetryDelay     string     `yaml:"retry_delay,omitempty"`
	Jobs           []JobDef   `yaml:"jobs,omitempty"`
}

// JobDef — one background job.
type JobDef struct {
	Name     string `yaml:"name"`
	Handler  string `yaml:"handler,omitempty"`
	Schedule string `yaml:"schedule,omitempty"`
}

// Validate — driver must be redis or sqs.
func (q *Queue) Validate(c *Config) []ValidationError {
	var out []ValidationError
	if !q.Enabled {
		return out
	}
	if q.Driver != "" && q.Driver != "redis" && q.Driver != "sqs" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "queue",
			Path:     "queue.driver",
			Code:     "queue.driver_invalid",
			Message:  fmt.Sprintf("queue.driver %q is not supported (use redis or sqs).", q.Driver),
		})
	}
	if q.Driver == "redis" && (c.Redis == nil || !c.Redis.Enabled) {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "queue",
			Path:     "queue.driver",
			Code:     "queue.redis_not_enabled",
			Message:  "queue.driver=redis but redis.enabled is false — set redis.enabled=true.",
		})
	}
	return out
}

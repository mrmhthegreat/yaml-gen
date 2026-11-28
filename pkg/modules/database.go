package modules

// Database — primary DB driver.
type Database struct {
	Driver            string `yaml:"driver"`               // postgres | mysql | sqlite
	URLEnv            string `yaml:"url_env,omitempty"`
	HostEnv           string `yaml:"host_env,omitempty"`
	PortEnv           string `yaml:"port_env,omitempty"`
	NameEnv           string `yaml:"name_env,omitempty"`
	UserEnv           string `yaml:"user_env,omitempty"`
	PasswordEnv       string `yaml:"password_env,omitempty"`
	SSLModeEnv        string `yaml:"ssl_mode_env,omitempty"`
	MaxOpenConns      int    `yaml:"max_open_conns,omitempty"`
	MaxIdleConns      int    `yaml:"max_idle_conns,omitempty"`
	ConnMaxLifetime   string `yaml:"conn_max_lifetime,omitempty"`
	AutoMigrate       bool   `yaml:"auto_migrate,omitempty"`
	RunMigrations     bool   `yaml:"run_migrations,omitempty"`
}

// Redis — optional cache/OTP store.
type Redis struct {
	Enabled          bool   `yaml:"enabled"`
	HostEnv          string `yaml:"host_env,omitempty"`
	PasswordEnv      string `yaml:"password_env,omitempty"`
	DBEnv            string `yaml:"db_env,omitempty"`
	MinIdleConns     int    `yaml:"min_idle_conns,omitempty"`
	MaxRetries       int    `yaml:"max_retries,omitempty"`
	RetryDelay       string `yaml:"retry_delay,omitempty"`
	PoolSize         int    `yaml:"pool_size,omitempty"`
	SessionAddrEnv   string `yaml:"session_addr_env,omitempty"`
}

var validDBDrivers = map[string]bool{"postgres": true, "mysql": true, "sqlite": true}

// Validate — Driver must be one of the supported engines.
func (d *Database) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if d.Driver == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "database",
			Path:     "database.driver",
			Code:     "database.driver_required",
			Message:  "database.driver is required (postgres | mysql | sqlite).",
		})
	} else if !validDBDrivers[d.Driver] {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "database",
			Path:     "database.driver",
			Code:     "database.driver_invalid",
			Message:  "database.driver %q is not supported (use postgres, mysql, or sqlite).",
		})
	}
	return out
}

// Validate — when Redis is enabled, host_env is required.
func (r *Redis) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !r.Enabled {
		return out
	}
	if r.HostEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "redis",
			Path:     "redis.host_env",
			Code:     "redis.host_required",
			Message:  "redis.enabled=true requires host_env (env var name).",
		})
	}
	return out
}

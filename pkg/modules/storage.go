package modules

// Storage — SECTION 8. File-upload backend (one of supabase / s3 / local,
// chosen at runtime by the env var named in provider_env).
type Storage struct {
	Enabled     bool           `yaml:"enabled"`
	ProviderEnv string         `yaml:"provider_env,omitempty"`
	Supabase    SupabaseConfig `yaml:"supabase,omitempty"`
	S3          *S3Config      `yaml:"s3,omitempty"`
	Local       *LocalConfig   `yaml:"local,omitempty"`
}

// SupabaseConfig — Supabase storage provider.
type SupabaseConfig struct {
	URLEnv        string `yaml:"url_env,omitempty"`
	TokenEnv      string `yaml:"token_env,omitempty"`
	BucketNameEnv string `yaml:"bucket_name_env,omitempty"`
}

// S3Config — AWS S3 / MinIO / R2 / Spaces.
type S3Config struct {
	EndpointEnv        string `yaml:"endpoint_env,omitempty"`
	RegionEnv          string `yaml:"region_env,omitempty"`
	BucketEnv          string `yaml:"bucket_env,omitempty"`
	AccessKeyIDEnv     string `yaml:"access_key_id_env,omitempty"`
	SecretAccessKeyEnv string `yaml:"secret_access_key_env,omitempty"`
	UseSSLEnv          string `yaml:"use_ssl_env,omitempty"`
}

// LocalConfig — local filesystem storage.
type LocalConfig struct {
	UploadPathEnv string `yaml:"upload_path_env,omitempty"`
	BaseURLEnv    string `yaml:"base_url_env,omitempty"`
}

// Validate — when enabled, provider_env must be set.
func (s *Storage) Validate(_ *Config) []ValidationError {
	var out []ValidationError
	if !s.Enabled {
		return out
	}
	if s.ProviderEnv == "" {
		out = append(out, ValidationError{
			Severity: SeverityError,
			Module:   "storage",
			Path:     "storage.provider_env",
			Code:     "storage.provider_required",
			Message:  "storage.enabled=true requires provider_env (env var holding 'supabase' | 's3' | 'local').",
		})
	}
	// Supabase fields when supabase is configured
	if s.Supabase.URLEnv != "" || s.Supabase.TokenEnv != "" || s.Supabase.BucketNameEnv != "" {
		if s.Supabase.URLEnv == "" {
			out = append(out, ValidationError{
				Severity: SeverityWarning,
				Module:   "storage",
				Path:     "storage.supabase.url_env",
				Code:     "storage.supabase_partial",
				Message:  "storage.supabase is partially configured — url_env is missing.",
			})
		}
	}
	return out
}

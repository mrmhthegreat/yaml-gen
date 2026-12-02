package generator

import (
	"fmt"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// ──────────────────────────────────────────────────────────────────────
// context types
// ──────────────────────────────────────────────────────────────────────

// StorageContext is the per-run template context for every storage template.
type StorageContext struct {
	Config  *config.Config
	Project *modules.Project
	Storage *modules.Storage
	Paths   PathsInfo

	// Providers is the ordered list of provider names that have a configured
	// block (supabase, s3, local — in that order). Drives provider.go's switch
	// + which per-provider .go files are emitted.
	Providers []string

	// DefaultProvider — validated against Providers; falls back to Providers[0].
	// Used by provider.go's defaultProvider constant.
	DefaultProvider string

	// ProviderEnv — the env var name that selects the active provider at runtime.
	ProviderEnv string

	// ── per-provider resolved env names (with defaults applied) ──
	// nil when the provider isn't configured; non-nil with all env names set otherwise.

	Local    *LocalProviderConfig
	Supabase *SupabaseProviderConfig
	S3       *S3ProviderConfig
	// S3AliasMinio — true when the user wrote a `minio:` block (and no `s3:` block);
	// provider.go then accepts both "s3" and "minio" as the env-value case name.
	S3AliasMinio bool
}

// LocalProviderConfig carries the resolved env-var names for the local provider
// (canonical defaults applied when the YAML omits a key).
type LocalProviderConfig struct {
	UploadPathEnv string
	BaseURLEnv    string
}

// SupabaseProviderConfig carries the resolved env-var names for the supabase provider.
type SupabaseProviderConfig struct {
	URLEnv        string
	TokenEnv      string
	BucketNameEnv string
}

// S3ProviderConfig carries the resolved env-var names for the s3 provider.
type S3ProviderConfig struct {
	EndpointEnv        string
	RegionEnv          string
	BucketEnv          string
	AccessKeyIDEnv     string
	SecretAccessKeyEnv string
	UseSSLEnv          string
}

// Used when the YAML omits a key on a configured provider block.
var (
	localProviderDefaults = LocalProviderConfig{
		UploadPathEnv: "STORAGE_LOCAL_UPLOAD_PATH",
		BaseURLEnv:    "STORAGE_LOCAL_BASE_URL",
	}
	supabaseProviderDefaults = SupabaseProviderConfig{
		URLEnv:        "STORAGE_SUPABASE_URL",
		TokenEnv:      "STORAGE_SUPABASE_TOKEN",
		BucketNameEnv: "STORAGE_SUPABASE_BUCKET_NAME",
	}
	s3ProviderDefaults = S3ProviderConfig{
		EndpointEnv:        "STORAGE_S3_ENDPOINT",
		RegionEnv:          "STORAGE_S3_REGION",
		BucketEnv:          "STORAGE_S3_BUCKET",
		AccessKeyIDEnv:     "STORAGE_S3_ACCESS_KEY_ID",
		SecretAccessKeyEnv: "STORAGE_S3_SECRET_ACCESS_KEY",
		UseSSLEnv:          "STORAGE_S3_USE_SSL",
	}
)

// Returns nil when storage is disabled.
func (g *Generator) buildStorageContext() *StorageContext {
	cfg := g.Config
	if cfg.Storage == nil || !cfg.Storage.Enabled {
		return nil
	}

	ctx := &StorageContext{
		Config:  cfg,
		Project: &cfg.Project,
		Storage: cfg.Storage,
		Paths:   g.resolvePaths(),
	}

	storage := cfg.Storage
	ctx.ProviderEnv = storage.ProviderEnv
	if ctx.ProviderEnv == "" {
		ctx.ProviderEnv = "STORAGE_PROVIDER"
	}

	// Resolve each configured provider — apply canonical defaults so the
	// templates can reference the env-var names unconditionally.
	providers := []string{}

	// supabase (value type in modules.Storage — check "any env set" as the
	// proxy for "configured").
	if storage.Supabase.URLEnv != "" || storage.Supabase.TokenEnv != "" || storage.Supabase.BucketNameEnv != "" {
		sb := SupabaseProviderConfig{
			URLEnv:        storage.Supabase.URLEnv,
			TokenEnv:      storage.Supabase.TokenEnv,
			BucketNameEnv: storage.Supabase.BucketNameEnv,
		}
		if sb.URLEnv == "" {
			sb.URLEnv = supabaseProviderDefaults.URLEnv
		}
		if sb.TokenEnv == "" {
			sb.TokenEnv = supabaseProviderDefaults.TokenEnv
		}
		if sb.BucketNameEnv == "" {
			sb.BucketNameEnv = supabaseProviderDefaults.BucketNameEnv
		}
		ctx.Supabase = &sb
		providers = append(providers, "supabase")
	}

	// s3 (pointer — nil means absent).
	if storage.S3 != nil {
		s3 := S3ProviderConfig{
			EndpointEnv:        storage.S3.EndpointEnv,
			RegionEnv:          storage.S3.RegionEnv,
			BucketEnv:          storage.S3.BucketEnv,
			AccessKeyIDEnv:     storage.S3.AccessKeyIDEnv,
			SecretAccessKeyEnv: storage.S3.SecretAccessKeyEnv,
			UseSSLEnv:          storage.S3.UseSSLEnv,
		}
		if s3.EndpointEnv == "" {
			s3.EndpointEnv = s3ProviderDefaults.EndpointEnv
		}
		if s3.RegionEnv == "" {
			s3.RegionEnv = s3ProviderDefaults.RegionEnv
		}
		if s3.BucketEnv == "" {
			s3.BucketEnv = s3ProviderDefaults.BucketEnv
		}
		if s3.AccessKeyIDEnv == "" {
			s3.AccessKeyIDEnv = s3ProviderDefaults.AccessKeyIDEnv
		}
		if s3.SecretAccessKeyEnv == "" {
			s3.SecretAccessKeyEnv = s3ProviderDefaults.SecretAccessKeyEnv
		}
		if s3.UseSSLEnv == "" {
			s3.UseSSLEnv = s3ProviderDefaults.UseSSLEnv
		}
		ctx.S3 = &s3
		providers = append(providers, "s3")
	}

	// local (pointer — nil means absent).
	if storage.Local != nil {
		l := LocalProviderConfig{
			UploadPathEnv: storage.Local.UploadPathEnv,
			BaseURLEnv:    storage.Local.BaseURLEnv,
		}
		if l.UploadPathEnv == "" {
			l.UploadPathEnv = localProviderDefaults.UploadPathEnv
		}
		if l.BaseURLEnv == "" {
			l.BaseURLEnv = localProviderDefaults.BaseURLEnv
		}
		ctx.Local = &l
		providers = append(providers, "local")
	}

	// Fallback: storage.enabled but no provider block — synthesise a local provider
	// with default env names so the user at least gets a working local store.
	if len(providers) == 0 {
		fmt.Println("  ⚠️  WARNING: storage.enabled but no provider block (supabase / s3 / local) — generating the local provider with default env names.")
		def := localProviderDefaults
		ctx.Local = &def
		providers = append(providers, "local")
	}

	// Default-provider resolution — validate against the providers list.
	defaultProvider := ""
	if defaultProvider != "" {
		ok := false
		for _, p := range providers {
			if p == defaultProvider {
				ok = true
				break
			}
		}
		if !ok {
			fmt.Printf("  ⚠️  WARNING: storage.default_provider %q is not a configured provider (%v) — using %q.\n",
				defaultProvider, providers, providers[0])
			defaultProvider = ""
		}
	}
	if defaultProvider == "" {
		defaultProvider = providers[0]
	}
	ctx.DefaultProvider = defaultProvider
	ctx.Providers = providers

	return ctx
}

// ──────────────────────────────────────────────────────────────────────
// generation entrypoint
// ──────────────────────────────────────────────────────────────────────

// GenerateStorage emits the storage package: provider.go + uploader.go are
// always emitted when storage.enabled; the per-provider .go files emit only
// for configured providers. Called from GenerateAll() after GenerateMiddleware().
//
// No-op when storage is disabled.
func (g *Generator) GenerateStorage() error {
	ctx := g.buildStorageContext()
	if ctx == nil {
		return nil
	}

	// provider.go + uploader.go — always emitted.
	if err := g.RenderTo("shared/pkg/storage/provider.go",
		g.resolvePaths().StorageDir+"/provider.go", ctx); err != nil {
		return err
	}
	if err := g.RenderTo("shared/pkg/storage/uploader.go",
		g.resolvePaths().StorageDir+"/uploader.go", ctx); err != nil {
		return err
	}

	// per-provider files — only for configured providers.
	if ctx.Local != nil {
		if err := g.RenderTo("shared/pkg/storage/local_storage.go",
			g.resolvePaths().StorageDir+"/local_storage.go", ctx); err != nil {
			return err
		}
	}
	if ctx.Supabase != nil {
		if err := g.RenderTo("shared/pkg/storage/supabase_storage.go",
			g.resolvePaths().StorageDir+"/supabase_storage.go", ctx); err != nil {
			return err
		}
	}
	if ctx.S3 != nil {
		if err := g.RenderTo("shared/pkg/storage/s3_storage.go",
			g.resolvePaths().StorageDir+"/s3_storage.go", ctx); err != nil {
			return err
		}
	}

	return nil
}

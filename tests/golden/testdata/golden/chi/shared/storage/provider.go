package storage

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// Provider is the storage backend contract. Local, Supabase and S3 implement it.
type Provider interface {
	// Upload stores content under key and returns its public URL.
	Upload(content io.Reader, key string, contentType string) (string, error)
	// Delete removes the file behind a public URL previously returned by Upload.
	Delete(publicURL string) error
	// LocalPath returns the on-disk path of a stored file, or nil when the provider is not local.
	LocalPath(publicURL string) *string
	// Owns reports whether publicURL points into this provider's storage.
	Owns(publicURL string) bool
	Name() string
}

// Current is the active provider, set by Init().
var Current Provider

// Getenv reads one setting. It defaults to os.Getenv; if your app loads its .env
// through viper (and does not export to the process environment) point it there
// before Init():
//
//	storage.Getenv = viper.GetString
var Getenv = os.Getenv

const (
	// ProviderEnv names the env var that selects the provider at runtime.
	ProviderEnv = "STORAGE_PROVIDER"
	// defaultProvider is used when ProviderEnv is empty.
	defaultProvider = "supabase"
)

// Init builds the provider from the environment and stores it in Current.
// It panics on failure because a service that cannot store files should not start.
func Init() {
	p, err := New()
	if err != nil {
		panic(fmt.Sprintf("storage: failed to initialise provider: %v", err))
	}
	Current = p
	fmt.Printf("✅ Storage provider initialised: %s\n", Current.Name())
}

// New builds the provider named by ProviderEnv without touching Current.
func New() (Provider, error) {
	name := strings.ToLower(strings.TrimSpace(Getenv(ProviderEnv)))
	if name == "" {
		name = defaultProvider
	}
	switch name {
	case "supabase":
		p, err := NewSupabaseStorage(SupabaseConfigFromEnv())
		if err != nil {
			return nil, err
		}
		return p, nil
	default:
		return nil, fmt.Errorf("unknown storage provider %q (generated: supabase)", name)
	}
}

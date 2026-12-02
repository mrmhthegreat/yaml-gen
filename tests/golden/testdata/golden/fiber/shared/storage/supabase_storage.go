package storage

import (
	"fmt"
	"io"
	"strings"

	storage_go "github.com/supabase-community/storage-go"
)

// SupabaseConfig configures the Supabase Storage provider.
type SupabaseConfig struct {
	URL    string // project URL, e.g. https://xyz.supabase.co
	Token  string // service-role or anon key
	Bucket string
}

// SupabaseConfigFromEnv reads STORAGE_SUPABASE_URL / STORAGE_SUPABASE_TOKEN / STORAGE_SUPABASE_BUCKET_NAME.
func SupabaseConfigFromEnv() SupabaseConfig {
	return SupabaseConfig{
		URL:    Getenv("STORAGE_SUPABASE_URL"),
		Token:  Getenv("STORAGE_SUPABASE_TOKEN"),
		Bucket: Getenv("STORAGE_SUPABASE_BUCKET_NAME"),
	}
}

type SupabaseStorage struct {
	client     *storage_go.Client
	bucket     string
	storageURL string
}

func NewSupabaseStorage(cfg SupabaseConfig) (*SupabaseStorage, error) {
	if cfg.URL == "" || cfg.Token == "" {
		return nil, fmt.Errorf("storage/supabase: URL and token must not be empty (env STORAGE_SUPABASE_URL, STORAGE_SUPABASE_TOKEN)")
	}
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("storage/supabase: bucket must not be empty (env STORAGE_SUPABASE_BUCKET_NAME)")
	}
	storageURL := strings.TrimRight(cfg.URL, "/") + "/storage/v1"
	return &SupabaseStorage{
		client:     storage_go.NewClient(storageURL, cfg.Token, nil),
		bucket:     cfg.Bucket,
		storageURL: storageURL,
	}, nil
}

func (s *SupabaseStorage) Name() string { return "supabase" }

// Upload overwrites an existing object with the same key (upsert), which SaveUpdateFile relies on.
func (s *SupabaseStorage) Upload(content io.Reader, key string, contentType string) (string, error) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	upsert := true
	if _, err := s.client.UploadFile(s.bucket, key, content, storage_go.FileOptions{
		ContentType: &contentType,
		Upsert:      &upsert,
	}); err != nil {
		return "", fmt.Errorf("storage/supabase: upload %q: %w", key, err)
	}
	return s.publicBase() + key, nil
}

func (s *SupabaseStorage) Delete(publicURL string) error {
	if !s.Owns(publicURL) {
		return fmt.Errorf("storage/supabase: url %q is not in bucket %q", publicURL, s.bucket)
	}
	key := strings.TrimPrefix(publicURL, s.publicBase())
	if _, err := s.client.RemoveFile(s.bucket, []string{key}); err != nil {
		return fmt.Errorf("storage/supabase: delete %q: %w", key, err)
	}
	return nil
}

func (s *SupabaseStorage) LocalPath(string) *string { return nil }

func (s *SupabaseStorage) Owns(publicURL string) bool {
	return strings.HasPrefix(publicURL, s.publicBase())
}

func (s *SupabaseStorage) publicBase() string {
	return fmt.Sprintf("%s/object/public/%s/", s.storageURL, s.bucket)
}

package storage

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Everything here goes through Current (see provider.go), so it behaves the same
// on local, Supabase and S3. Nothing in this package depends on fiber or on
// the service's config.

// ---------------------------------------------------------------------------
// File types and limits
// ---------------------------------------------------------------------------

// category -> allowed extensions (used by SaveAnyFile)
var categoryExts = map[string]map[string]bool{
	"images": {".jpg": true, ".jpeg": true, ".png": true, ".webp": true},
	"pdf":    {".pdf": true},
	"video":  {".mp4": true, ".mov": true, ".webm": true, ".avi": true},
	"audio":  {".mp3": true, ".wav": true, ".ogg": true, ".m4a": true},
	"docx":   {".doc": true, ".docx": true},
}

// category -> subfolder the file is stored in
var categoryFolder = map[string]string{
	"images": "images",
	"pdf":    "pdf",
	"video":  "video",
	"audio":  "audio",
	"docx":   "docx",
}

var maxSizeByCategory = map[string]int{
	"images": 5 * 1024 * 1024,   // 5 MB
	"pdf":    10 * 1024 * 1024,  // 10 MB
	"video":  100 * 1024 * 1024, // 100 MB
	"audio":  20 * 1024 * 1024,  // 20 MB
	"docx":   10 * 1024 * 1024,  // 10 MB
}

var extToMime = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".pdf":  "application/pdf",
	".mp4":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".avi":  "video/x-msvideo",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".ogg":  "audio/ogg",
	".m4a":  "audio/mp4",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

// SaveUploadedFile / SaveUpdateFile accept only these images.
var allowedImageExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true}
var allowedImageMimes = map[string]bool{"image/jpeg": true, "image/png": true}

const maxImageBytes = 5 * 1024 * 1024 // 5 MB

// ---------------------------------------------------------------------------
// Images (jpg / jpeg / png)
// ---------------------------------------------------------------------------

// SaveUploadedFile validates and uploads an image and returns its public URL.
//
// folder: logical subfolder, e.g. "avatars"
// name:   optional base-name override (default: "profile")
func SaveUploadedFile(file *multipart.FileHeader, folder string, name ...string) (string, error) {
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedImageExts[ext] {
		return "", fmt.Errorf("invalid file extension %q: only jpg/jpeg/png are accepted", ext)
	}
	data, contentType, err := readImage(file, ext)
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s/%d-%s%s", folder, time.Now().UTC().Unix(), baseName(name, "profile"), ext)
	return Current.Upload(bytes.NewReader(data), key, contentType)
}

// SaveUpdateFile uploads a new image and replaces the old one: same extension
// overwrites the old key in place; a different extension deletes the old file
// and uploads under a new key.
func SaveUpdateFile(file *multipart.FileHeader, folder string, oldURL string, name ...string) (string, error) {
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedImageExts[ext] {
		return "", fmt.Errorf("invalid file extension %q: only jpg/jpeg/png are accepted", ext)
	}
	data, contentType, err := readImage(file, ext)
	if err != nil {
		return "", err
	}

	oldFilename, err := GetFilenameFromURL(oldURL)
	if err != nil {
		return "", fmt.Errorf("failed to extract filename from URL: %w", err)
	}

	var key string
	if strings.ToLower(filepath.Ext(oldFilename)) == ext {
		key = fmt.Sprintf("%s/%s", folder, oldFilename) // providers upsert, so this overwrites
	} else {
		_ = Current.Delete(oldURL) // best-effort
		key = fmt.Sprintf("%s/%d-%s%s", folder, time.Now().UTC().Unix(), baseName(name, "profile"), ext)
	}
	return Current.Upload(bytes.NewReader(data), key, contentType)
}

// ---------------------------------------------------------------------------
// PDF
// ---------------------------------------------------------------------------

// SaveUploadedPDFFile validates and uploads a PDF.
func SaveUploadedPDFFile(file *multipart.FileHeader, folder string, filen string) (string, error) {
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".pdf" {
		return "", fmt.Errorf("invalid file extension %q: only .pdf is accepted", ext)
	}
	data, _, err := readAndValidate(file, maxSizeByCategory["pdf"])
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s/%d-%s%s", folder, time.Now().UTC().Unix(), filen, ext)
	return Current.Upload(bytes.NewReader(data), key, "application/pdf")
}

// ---------------------------------------------------------------------------
// Any supported file type (images / pdf / video / audio / docx)
// ---------------------------------------------------------------------------

// SaveAnyFile validates by extension, detects the category and stores the file
// in the matching subfolder with a timestamp-prefixed name. name is the base
// filename without extension.
func SaveAnyFile(file *multipart.FileHeader, name string) (string, error) {
	ext := strings.ToLower(filepath.Ext(file.Filename))
	category, ok := detectCategory(ext)
	if !ok {
		return "", fmt.Errorf("unsupported file extension %q", ext)
	}
	data, contentType, err := readAndValidate(file, maxSizeByCategory[category])
	if err != nil {
		return "", err
	}
	if mime, ok := extToMime[ext]; ok {
		contentType = mime // trust the extension over the sniffed type
	}
	if name == "" {
		name = "file"
	}
	key := fmt.Sprintf("%s/%d-%s%s", categoryFolder[category], time.Now().UTC().Unix(), sanitizeName(name), ext)
	return Current.Upload(bytes.NewReader(data), key, contentType)
}

// UpdateAnyFile deletes the old file (best-effort) and saves the new one; the category may change.
func UpdateAnyFile(file *multipart.FileHeader, oldURL string, name string) (string, error) {
	if oldURL != "" {
		_ = Current.Delete(oldURL)
	}
	return SaveAnyFile(file, name)
}

// DeleteAnyFile removes a file by its public URL, whatever its category.
func DeleteAnyFile(publicURL string) error { return DeleteFileFromURL(publicURL) }

// ---------------------------------------------------------------------------
// Delete / lookup
// ---------------------------------------------------------------------------

// DeleteFileFromURL deletes the file behind a public URL. An empty URL is a no-op.
func DeleteFileFromURL(publicURL string) error {
	if publicURL == "" {
		return nil
	}
	if err := Current.Delete(publicURL); err != nil {
		return fmt.Errorf("failed to delete file at %q: %w", publicURL, err)
	}
	return nil
}

// LocalPATH returns the on-disk path for a stored file, or nil when the provider is not local.
func LocalPATH(publicURL string) *string { return Current.LocalPath(publicURL) }

// ReadAndValidate returns the bytes and content type of a stored file. It reads
// from disk for the local provider and downloads it for Supabase / S3.
func ReadAndValidate(publicURL string) ([]byte, string, error) {
	if Current == nil {
		return nil, "", fmt.Errorf("storage engine not initialized")
	}
	data, err := readStored(publicURL, maxSizeByCategory["video"])
	if err != nil {
		return nil, "", err
	}
	contentType := http.DetectContentType(data)
	if mime, ok := extToMime[strings.ToLower(filepath.Ext(publicURLPath(publicURL)))]; ok {
		contentType = mime
	}
	return data, contentType, nil
}

// ---------------------------------------------------------------------------
// Raw bytes / remote images
// ---------------------------------------------------------------------------

// UploadBytes uploads raw bytes (e.g. a generated PDF) and returns the public URL.
func UploadBytes(data []byte, folder, filename, contentType string) (string, error) {
	return Current.Upload(bytes.NewReader(data), fmt.Sprintf("%s/%s", folder, filename), contentType)
}

// DownloadProfileImage downloads an image from pictureURL (e.g. a Google avatar) and stores it.
func DownloadProfileImage(pictureURL, folder string, name ...string) (string, error) {
	body, err := fetch(pictureURL, maxImageBytes)
	if err != nil {
		return "", fmt.Errorf("failed to download image: %w", err)
	}
	contentType := http.DetectContentType(body)
	ext := ".jpg"
	switch contentType {
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	default:
		contentType = "image/jpeg"
	}
	key := fmt.Sprintf("%s/%d-%s%s", folder, time.Now().UTC().Unix(), baseName(name, "profile"), ext)
	return Current.Upload(bytes.NewReader(body), key, contentType)
}

// DuplicateFile copies a stored image to a new key in folder and returns the new public URL.
func DuplicateFile(folder, publicURL string, name ...string) (string, error) {
	if !Current.Owns(publicURL) {
		return "", fmt.Errorf("url does not belong to the active storage provider: %s", publicURL)
	}
	filename, err := GetFilenameFromURL(publicURL)
	if err != nil {
		return "", fmt.Errorf("failed to extract filename from URL: %w", err)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if !allowedImageExts[ext] {
		return "", fmt.Errorf("invalid file extension in URL: %s", ext)
	}
	data, err := readStored(publicURL, maxImageBytes)
	if err != nil {
		return "", err
	}
	contentType := extToMime[ext]
	key := fmt.Sprintf("%s/%d-%s-copy%s", folder, time.Now().UTC().Unix(), baseName(name, "profile"), ext)
	return Current.Upload(bytes.NewReader(data), key, contentType)
}

// ---------------------------------------------------------------------------
// Utilities
// ---------------------------------------------------------------------------

// GetFilenameFromURL extracts the bare filename from a URL path.
func GetFilenameFromURL(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse URL %q: %w", rawURL, err)
	}
	filename := path.Base(parsed.Path)
	if filename == "" || filename == "/" || filename == "." {
		return "", fmt.Errorf("no valid filename found in URL %q", rawURL)
	}
	return filename, nil
}

// GetFormValue returns the first value of a multipart form field, or "".
func GetFormValue(form *multipart.Form, key string) string {
	if values, ok := form.Value[key]; ok && len(values) > 0 {
		return values[0]
	}
	return ""
}

func detectCategory(ext string) (string, bool) {
	for cat, exts := range categoryExts {
		if exts[ext] {
			return cat, true
		}
	}
	return "", false
}

// sanitizeName strips spaces and unsafe characters so stored filenames are clean.
func sanitizeName(name string) string {
	name = strings.ReplaceAll(name, " ", "_")
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return -1
	}, name)
	if name == "" {
		return "file"
	}
	return name
}

func baseName(name []string, fallback string) string {
	if len(name) > 0 && name[0] != "" {
		return name[0]
	}
	return fallback
}

// readImage reads an uploaded jpg/png, enforces the size limit and settles the content type.
func readImage(file *multipart.FileHeader, ext string) ([]byte, string, error) {
	data, contentType, err := readAndValidate(file, maxImageBytes)
	if err != nil {
		return nil, "", err
	}
	if !allowedImageMimes[contentType] {
		mime, ok := extToMime[ext]
		if !ok {
			return nil, "", fmt.Errorf("unsupported content type %q", contentType)
		}
		contentType = mime
	}
	return data, contentType, nil
}

// readAndValidate opens the multipart file, enforces the size limit and sniffs the content type.
func readAndValidate(file *multipart.FileHeader, maxBytes int) ([]byte, string, error) {
	f, err := file.Open()
	if err != nil {
		return nil, "", fmt.Errorf("failed to open uploaded file: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)+1))
	if err != nil {
		return nil, "", fmt.Errorf("failed to read uploaded file: %w", err)
	}
	if len(data) > maxBytes {
		return nil, "", fmt.Errorf("file exceeds the limit of %d bytes", maxBytes)
	}
	return data, http.DetectContentType(data), nil
}

// readStored returns a stored file's bytes: from disk when the provider is local,
// otherwise by downloading its public URL. Only URLs that belong to the active
// provider are accepted.
func readStored(publicURL string, maxBytes int) ([]byte, error) {
	if !Current.Owns(publicURL) {
		return nil, fmt.Errorf("url does not belong to the active storage provider: %s", publicURL)
	}
	if p := Current.LocalPath(publicURL); p != nil {
		data, err := os.ReadFile(*p)
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %w", err)
		}
		if len(data) > maxBytes {
			return nil, fmt.Errorf("file exceeds the limit of %d bytes", maxBytes)
		}
		return data, nil
	}
	return fetch(publicURL, maxBytes)
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// fetch downloads a URL, refusing bodies larger than maxBytes.
func fetch(rawURL string, maxBytes int) ([]byte, error) {
	resp, err := httpClient.Get(rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("file exceeds the limit of %d bytes", maxBytes)
	}
	return data, nil
}

func publicURLPath(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		return u.Path
	}
	return rawURL
}

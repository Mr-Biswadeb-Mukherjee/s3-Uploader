// Package providers defines the Provider interface and shared low-level helpers.
//
// Dependency rule:
//   - providers imports NOTHING from this project.
//   - Every provider receives a plain ProviderConfig struct (not config.Profile)
//     so there is zero coupling to the config package schema.
//   - main.go is responsible for translating config.Profile → ProviderConfig.
package providers

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ─────────────────────────────────────────────────────────────────────────────
// Public interface — the contract every backend must fulfil
// ─────────────────────────────────────────────────────────────────────────────

// Provider is the single interface main.go works with after setup.
type Provider interface {
	// Name returns a human-readable label (e.g. "Cloudflare R2").
	Name() string
	// Upload copies localPath to the bucket at remoteKey.
	Upload(ctx context.Context, localPath, remoteKey string) error
	// List prints objects under prefix to stdout.
	List(ctx context.Context, prefix string) error
}

// ─────────────────────────────────────────────────────────────────────────────
// ProviderConfig — a flat, provider-agnostic config struct.
// main.go fills this in; no provider touches config.Profile.
// ─────────────────────────────────────────────────────────────────────────────

type ProviderConfig struct {
	// Identity
	Label string // human label shown in logs

	// Credentials (S3-compatible)
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string

	// Storage
	Bucket    string
	Region    string
	Endpoint  string
	PathStyle bool
	Prefix    string
	PublicURL string

	// Upload behaviour
	ACL          string
	StorageClass string
	ContentType  string
	CacheControl string
	Metadata     map[string]string
	Concurrency  int
	RetryMax     int
	RetryDelay   time.Duration
	Checksum     bool
	ProgressBar  bool
	Multipart    MultipartConfig

	// GCS-specific
	GCSServiceAccountJSON string
	GCSServiceAccountKey  string
}

type MultipartConfig struct {
	Enabled     bool
	ThresholdMB int
	PartSizeMB  int
}

// ─────────────────────────────────────────────────────────────────────────────
// Shared utilities — used by s3.go and gcs.go, not exported to main.go
// ─────────────────────────────────────────────────────────────────────────────

// DetectContentType guesses MIME type by extension then by sniffing bytes.
func DetectContentType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	f, err := os.Open(path)
	if err != nil {
		return "application/octet-stream"
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	return http.DetectContentType(buf[:n])
}

// HumanSize converts bytes to a human-readable string.
func HumanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

// MD5File returns the hex-encoded MD5 digest of a file.
func MD5File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Retry executes fn up to maxAttempts times with delay between failures.
func Retry(maxAttempts int, delay time.Duration, fn func() error) error {
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	if delay == 0 {
		delay = time.Second
	}
	var last error
	for i := 0; i < maxAttempts; i++ {
		if err := fn(); err == nil {
			return nil
		} else {
			last = err
			if i < maxAttempts-1 {
				fmt.Printf("  retry %d/%d after %s: %v\n", i+1, maxAttempts-1, delay, err)
				time.Sleep(delay)
			}
		}
	}
	return last
}

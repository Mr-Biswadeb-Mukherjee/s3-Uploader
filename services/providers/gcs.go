// gcs.go — Google Cloud Storage provider.
// Imports: only stdlib + GCS client SDK + providers (own package). Never imports config.
package providers

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// GCSProvider implements Provider for Google Cloud Storage.
type GCSProvider struct {
	cfg    ProviderConfig
	client *storage.Client
}

// NewGCS creates a GCSProvider.
// Authentication priority:
//  1. cfg.GCSServiceAccountJSON — path to a key file
//  2. cfg.GCSServiceAccountKey  — inline JSON bytes
//  3. Application Default Credentials (gcloud auth, Workload Identity, etc.)
func NewGCS(cfg ProviderConfig) (*GCSProvider, error) {
	ctx := context.Background()
	var opts []option.ClientOption

	switch {
	case cfg.GCSServiceAccountJSON != "":
		opts = append(opts, option.WithCredentialsFile(cfg.GCSServiceAccountJSON))
	case cfg.GCSServiceAccountKey != "":
		opts = append(opts, option.WithCredentialsJSON([]byte(cfg.GCSServiceAccountKey)))
	default:
		fmt.Printf("[%s] no explicit credentials — using Application Default Credentials\n", cfg.Label)
	}

	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("creating GCS client: %w", err)
	}
	return &GCSProvider{cfg: cfg, client: client}, nil
}

func (p *GCSProvider) Name() string { return p.cfg.Label }

// Upload streams localPath into GCS bucket at remoteKey.
func (p *GCSProvider) Upload(ctx context.Context, localPath, remoteKey string) error {
	f, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", localPath, err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", localPath, err)
	}

	ct := DetectContentType(localPath)
	if p.cfg.ContentType != "" {
		ct = p.cfg.ContentType
	}

	start := time.Now()
	fmt.Printf("[%s] uploading %s (%s) → gs://%s/%s\n",
		p.cfg.Label, filepath.Base(localPath),
		HumanSize(fi.Size()), p.cfg.Bucket, remoteKey)

	err = Retry(p.cfg.RetryMax, p.cfg.RetryDelay, func() error {
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			return seekErr
		}
		wc := p.client.Bucket(p.cfg.Bucket).Object(remoteKey).NewWriter(ctx)
		wc.ContentType = ct
		if p.cfg.CacheControl != "" {
			wc.CacheControl = p.cfg.CacheControl
		}
		if p.cfg.StorageClass != "" {
			wc.StorageClass = p.cfg.StorageClass
		}
		if len(p.cfg.Metadata) > 0 {
			wc.Metadata = p.cfg.Metadata
		}
		if _, err := io.Copy(wc, f); err != nil {
			_ = wc.Close()
			return fmt.Errorf("stream error: %w", err)
		}
		return wc.Close()
	})
	if err != nil {
		return fmt.Errorf("[%s] upload failed: %w", p.cfg.Label, err)
	}

	fmt.Printf("[%s] ✓ done in %s", p.cfg.Label, time.Since(start).Round(time.Millisecond))
	if p.cfg.PublicURL != "" {
		fmt.Printf(" → %s/%s", p.cfg.PublicURL, remoteKey)
	}
	fmt.Println()
	return nil
}

// List prints all objects in the GCS bucket under prefix.
func (p *GCSProvider) List(ctx context.Context, prefix string) error {
	fmt.Printf("[%s] objects in gs://%s/%s:\n", p.cfg.Label, p.cfg.Bucket, prefix)
	count := 0
	it := p.client.Bucket(p.cfg.Bucket).Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return fmt.Errorf("listing error: %w", err)
		}
		fmt.Printf("  %-60s %8s  %s\n",
			attrs.Name,
			HumanSize(attrs.Size),
			attrs.Updated.Format("2006-01-02 15:04"))
		count++
	}
	fmt.Printf("[%s] total: %d object(s)\n", p.cfg.Label, count)
	return nil
}

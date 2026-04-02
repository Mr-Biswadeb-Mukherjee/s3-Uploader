// s3.go — generic S3-compatible provider.
// Imports: only stdlib + AWS SDK + providers (own package). Never imports config.
package providers

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3Provider handles any S3-compatible endpoint.
type S3Provider struct {
	cfg    ProviderConfig
	client *s3.Client
}

// NewS3 creates an S3Provider from a ProviderConfig.
// It is used for: Cloudflare R2, AWS S3, MinIO, Backblaze B2, DO Spaces, Custom.
func NewS3(cfg ProviderConfig) (*S3Provider, error) {
	region := cfg.Region
	if region == "" {
		region = "auto"
	}

	staticCreds := credentials.NewStaticCredentialsProvider(
		cfg.AccessKeyID,
		cfg.SecretAccessKey,
		cfg.SessionToken,
	)

	awsConfig, err := awscfg.LoadDefaultConfig(context.Background(),
		awscfg.WithRegion(region),
		awscfg.WithCredentialsProvider(staticCreds),
	)
	if err != nil {
		return nil, fmt.Errorf("building AWS config for %s: %w", cfg.Label, err)
	}

	client := s3.NewFromConfig(awsConfig, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		o.UsePathStyle = cfg.PathStyle
	})

	return &S3Provider{cfg: cfg, client: client}, nil
}

func (p *S3Provider) Name() string { return p.cfg.Label }

// Upload uploads localPath → bucket/remoteKey using PutObject or multipart.
func (p *S3Provider) Upload(ctx context.Context, localPath, remoteKey string) error {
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

	input := &s3.PutObjectInput{
		Bucket:      aws.String(p.cfg.Bucket),
		Key:         aws.String(remoteKey),
		Body:        f,
		ContentType: aws.String(ct),
	}
	if p.cfg.ACL != "" {
		input.ACL = types.ObjectCannedACL(p.cfg.ACL)
	}
	if p.cfg.CacheControl != "" {
		input.CacheControl = aws.String(p.cfg.CacheControl)
	}
	if p.cfg.StorageClass != "" {
		input.StorageClass = types.StorageClass(p.cfg.StorageClass)
	}
	if len(p.cfg.Metadata) > 0 {
		input.Metadata = p.cfg.Metadata
	}
	if p.cfg.Checksum {
		if hash, err := MD5File(localPath); err == nil {
			input.ContentMD5 = aws.String(hash)
		}
	}

	threshBytes := int64(p.cfg.Multipart.ThresholdMB) * 1024 * 1024
	partBytes := int64(p.cfg.Multipart.PartSizeMB) * 1024 * 1024
	if partBytes == 0 {
		partBytes = 10 * 1024 * 1024
	}

	start := time.Now()
	fmt.Printf("[%s] uploading %s (%s) → s3://%s/%s\n",
		p.cfg.Label, filepath.Base(localPath),
		HumanSize(fi.Size()), p.cfg.Bucket, remoteKey)

	err = Retry(p.cfg.RetryMax, p.cfg.RetryDelay, func() error {
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			return seekErr
		}
		if p.cfg.Multipart.Enabled && fi.Size() > threshBytes {
			up := manager.NewUploader(p.client, func(u *manager.Uploader) {
				u.PartSize = partBytes
				u.Concurrency = p.cfg.Concurrency
			})
			_, err := up.Upload(ctx, input)
			return err
		}
		_, err := p.client.PutObject(ctx, input)
		return err
	})
	if err != nil {
		return fmt.Errorf("[%s] upload failed: %w", p.cfg.Label, err)
	}

	fmt.Printf("[%s] ✓ done in %s", p.cfg.Label, time.Since(start).Round(time.Millisecond))
	if p.cfg.PublicURL != "" {
		fmt.Printf(" → %s/%s", strings.TrimRight(p.cfg.PublicURL, "/"), remoteKey)
	}
	fmt.Println()
	return nil
}

// List prints all objects under prefix to stdout.
func (p *S3Provider) List(ctx context.Context, prefix string) error {
	fmt.Printf("[%s] objects in s3://%s/%s:\n", p.cfg.Label, p.cfg.Bucket, prefix)
	count := 0
	paginator := s3.NewListObjectsV2Paginator(p.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(p.cfg.Bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("list page error: %w", err)
		}
		for _, obj := range page.Contents {
			fmt.Printf("  %-60s %8s  %s\n",
				aws.ToString(obj.Key),
				HumanSize(aws.ToInt64(obj.Size)),
				obj.LastModified.Format("2006-01-02 15:04"))
			count++
		}
	}
	fmt.Printf("[%s] total: %d object(s)\n", p.cfg.Label, count)
	return nil
}

// main.go — single source of truth.
//
// Responsibility map:
//
//	config  → YAML schema, loading, env-expansion, first-run generation
//	providers → Provider interface + S3/GCS backends (know nothing about config)
//	main.go → reads config, decides which profiles are ready, wires config→providers,
//	           owns the CLI, calls providers. Nothing else does wiring.
//
// Import rules (enforced by structure, not a linter):
//
//	config    imports: stdlib only
//	providers imports: stdlib + AWS SDK + GCS SDK
//	main.go   imports: config + providers + cobra (no other internal cross-imports)
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Mr-Biswadeb-Mukherjee/s3-Uploader/services/config"
	"github.com/Mr-Biswadeb-Mukherjee/s3-Uploader/services/providers"
)

// ─────────────────────────────────────────────────────────────────────────────
// Wiring — translate config.Profile into providers.ProviderConfig
// This mapping lives ONLY here. Providers never see config.Profile.
// ─────────────────────────────────────────────────────────────────────────────

// buildProviderConfig translates a config.Profile into the flat providers.ProviderConfig.
// This is the single place that knows the shape of both packages.
func buildProviderConfig(name string, p *config.Profile) providers.ProviderConfig {
	retryDelay, _ := time.ParseDuration(p.Upload.RetryDelay)
	if retryDelay == 0 {
		retryDelay = time.Second
	}
	return providers.ProviderConfig{
		Label:           fmt.Sprintf("%s (%s)", name, p.Provider),
		AccessKeyID:     p.Credentials.AccessKeyID,
		SecretAccessKey: p.Credentials.SecretAccessKey,
		SessionToken:    p.Credentials.SessionToken,
		Bucket:          p.Storage.Bucket,
		Region:          p.Storage.Region,
		Endpoint:        p.Storage.Endpoint,
		PathStyle:       p.Storage.PathStyle,
		Prefix:          p.Storage.Prefix,
		PublicURL:       p.Storage.PublicURL,
		ACL:             p.Upload.ACL,
		StorageClass:    p.Upload.StorageClass,
		ContentType:     p.Upload.ContentType,
		CacheControl:    p.Upload.CacheControl,
		Metadata:        p.Upload.Metadata,
		Concurrency:     p.Upload.Concurrency,
		RetryMax:        p.Upload.RetryMax,
		RetryDelay:      retryDelay,
		Checksum:        p.Upload.Checksum,
		ProgressBar:     p.Upload.ProgressBar,
		Multipart: providers.MultipartConfig{
			Enabled:     p.Upload.Multipart.Enabled,
			ThresholdMB: p.Upload.Multipart.ThresholdMB,
			PartSizeMB:  p.Upload.Multipart.PartSizeMB,
		},
		GCSServiceAccountJSON: p.Credentials.ServiceAccountJSON,
		GCSServiceAccountKey:  p.Credentials.ServiceAccountKey,
	}
}

// buildProvider constructs the correct backend for a profile.
// Returns (nil, nil) if the profile is not ready (disabled or missing creds) — caller skips it.
func buildProvider(name string, p *config.Profile) (providers.Provider, error) {
	if !p.IsReady() {
		return nil, nil // silently skip — not an error
	}

	pc := buildProviderConfig(name, p)

	// Derive endpoint for Cloudflare R2 if not explicitly set
	if p.Provider == "cloudflare_r2" && pc.Endpoint == "" {
		if p.Credentials.AccountID == "" {
			return nil, fmt.Errorf("profile %q (cloudflare_r2): credentials.account_id is required", name)
		}
		pc.Endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", p.Credentials.AccountID)
	}

	switch p.Provider {
	case "cloudflare_r2", "aws_s3", "minio", "backblaze_b2", "do_spaces", "custom":
		return providers.NewS3(pc)
	case "gcs":
		return providers.NewGCS(pc)
	default:
		return nil, fmt.Errorf("profile %q: unknown provider %q", name, p.Provider)
	}
}

// resolveActiveProvider loads the config, selects the requested profile,
// checks it is ready, and returns a constructed Provider.
func resolveActiveProvider(cfgPath, profileName, bucketOverride string) (providers.Provider, *config.Profile, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, nil, err
	}

	resolvedName, profile, err := cfg.GetProfile(profileName)
	if err != nil {
		return nil, nil, err
	}

	if bucketOverride != "" {
		profile.Storage.Bucket = bucketOverride
	}

	if !profile.IsReady() {
		return nil, nil, fmt.Errorf(
			"profile %q is disabled or has no credentials — set enabled: true and fill in credentials",
			resolvedName,
		)
	}

	prov, err := buildProvider(resolvedName, profile)
	if err != nil {
		return nil, nil, err
	}

	fmt.Printf("Active profile: %s  provider: %s  bucket: %s\n",
		resolvedName, profile.Provider, profile.Storage.Bucket)

	return prov, profile, nil
}

// listReadyProfiles scans all profiles and prints which ones are ready and which are skipped.
func listReadyProfiles(cfg *config.Config) {
	fmt.Println("Profile status:")
	for name, p := range cfg.Profiles {
		marker := "✓"
		reason := fmt.Sprintf("provider: %s", p.Provider)
		if !p.IsReady() {
			marker = "✗"
			if !p.Enabled {
				reason = "disabled (enabled: false)"
			} else {
				reason = "missing credentials"
			}
		}
		fmt.Printf("  %s  %-20s  %s\n", marker, name, reason)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Remote key helpers
// ─────────────────────────────────────────────────────────────────────────────

func remoteKey(localPath, destination, prefix string) string {
	key := destination
	if key == "" {
		key = filepath.Base(localPath)
	}
	if prefix != "" {
		key = prefix + "/" + key
	}
	return key
}

// resolveLocalPath expands env vars and "~", then returns an absolute path.
func resolveLocalPath(input string) (string, error) {
	p := os.ExpandEnv(strings.TrimSpace(input))
	if p == "" {
		return "", fmt.Errorf("local file path is empty")
	}
	if strings.HasPrefix(p, "~"+string(os.PathSeparator)) || p == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot resolve home directory: %w", err)
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", fmt.Errorf("cannot resolve absolute path for %q: %w", p, err)
	}
	return abs, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// CLI
// ─────────────────────────────────────────────────────────────────────────────

func main() {
	var (
		cfgPath string
		profile string
	)

	root := &cobra.Command{
		Use:   "s3uploader",
		Short: "Upload files to any S3-compatible storage (R2, GCS, S3, MinIO, …)",
		Long: `s3uploader uploads files to S3-compatible object storage.

Only profiles marked  enabled: true  with valid credentials are connected.
All others are silently skipped.

On first run a default config is written beside the running binary.`,
	}

	root.PersistentFlags().StringVar(&cfgPath, "config", "", "config file (default: <binary-dir>/config.yaml)")
	root.PersistentFlags().StringVarP(&profile, "profile", "p", "", "profile name (overrides default_profile)")

	// ── upload ──────────────────────────────────────────────────────────────
	var (
		bucket string
		dryRun bool
	)
	uploadCmd := &cobra.Command{
		Use:   "upload <local-file> [remote-key]",
		Short: "Upload a file to the active profile's bucket",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			localPath, err := resolveLocalPath(args[0])
			if err != nil {
				return err
			}
			if fi, err := os.Stat(localPath); err != nil {
				return fmt.Errorf("cannot access local file %q: %w", localPath, err)
			} else if fi.IsDir() {
				return fmt.Errorf("local path %q is a directory; provide a file path", localPath)
			}

			destination := ""
			if len(args) == 2 {
				destination = args[1]
			}

			prov, prof, err := resolveActiveProvider(cfgPath, profile, bucket)
			if err != nil {
				return err
			}

			key := remoteKey(localPath, destination, prof.Storage.Prefix)

			if dryRun {
				fmt.Printf("[dry-run] would upload %s → %s/%s\n",
					localPath, prof.Storage.Bucket, key)
				return nil
			}

			return prov.Upload(context.Background(), localPath, key)
		},
	}
	uploadCmd.Flags().StringVarP(&bucket, "bucket", "b", "", "override bucket from config")
	uploadCmd.Flags().BoolVar(&dryRun, "dry-run", false, "simulate without uploading")

	// ── list ────────────────────────────────────────────────────────────────
	var prefix string
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List objects in the active profile's bucket",
		RunE: func(cmd *cobra.Command, args []string) error {
			prov, prof, err := resolveActiveProvider(cfgPath, profile, bucket)
			if err != nil {
				return err
			}
			p := prefix
			if p == "" {
				p = prof.Storage.Prefix
			}
			return prov.List(context.Background(), p)
		},
	}
	listCmd.Flags().StringVarP(&bucket, "bucket", "b", "", "override bucket from config")
	listCmd.Flags().StringVar(&prefix, "prefix", "", "filter by object key prefix")

	// ── init ─────────────────────────────────────────────────────────────────
	var force bool
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Generate the default config file",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := cfgPath
			if path == "" {
				var err error
				path, err = config.DefaultPath()
				if err != nil {
					return err
				}
			}
			return config.WriteDefault(path, force)
		},
	}
	initCmd.Flags().BoolVar(&force, "force", false, "overwrite existing config")

	// ── validate ─────────────────────────────────────────────────────────────
	validateCmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate the config and show which profiles are ready",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return fmt.Errorf("config invalid: %w", err)
			}

			listReadyProfiles(cfg)

			// Try to construct every ready provider to catch credential errors early
			anyReady := false
			for name, p := range cfg.Profiles {
				if !p.IsReady() {
					continue
				}
				anyReady = true
				if _, err := buildProvider(name, p); err != nil {
					fmt.Printf("  ! %s: %v\n", name, err)
				}
			}

			if !anyReady {
				fmt.Println("\nNo profiles are ready. Enable at least one in the config.")
				os.Exit(1)
			}

			fmt.Println("\n✓ Config OK")
			return nil
		},
	}

	// ── status ───────────────────────────────────────────────────────────────
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show which profiles are active vs skipped",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			listReadyProfiles(cfg)
			return nil
		},
	}

	root.AddCommand(uploadCmd, listCmd, initCmd, validateCmd, statusCmd)

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

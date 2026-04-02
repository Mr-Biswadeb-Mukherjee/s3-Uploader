package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// defaultYAML is written on first run.
// Rules:
//   - Every provider block is present but DISABLED by default (enabled: false).
//   - Credential fields are empty strings — the profile's IsReady() check will
//     skip it automatically even if someone sets enabled: true without filling creds.
//   - Users uncomment / fill in only the provider(s) they actually use.
//   - ${ENV_VAR} references work everywhere via os.ExpandEnv at load time.
const defaultYAML = `# s3uploader — configuration
# Version: 1
# Docs: https://github.com/yourorg/s3uploader
#
# HOW TO USE
# ──────────
# 1. Find the provider block(s) you want to use.
# 2. Set  enabled: true
# 3. Fill in credentials (or export env vars and reference them as ${MY_VAR}).
# 4. Set default_profile to the profile name you want as the default.
# 5. Run:  s3uploader validate
#
# Only profiles with  enabled: true  AND non-empty credentials are connected.
# All other profiles are silently ignored.

version: "1"

# Name of the profile used when --profile is not passed on the CLI.
# Must match a key under  profiles:
default_profile: ""

# ─────────────────────────────────────────────────────────────────
# Global upload defaults — applied to every profile unless the
# profile defines its own value.
# ─────────────────────────────────────────────────────────────────
defaults:
  upload:
    progress_bar: true
    checksum: true
    retry_max: 3
    retry_delay: "1s"
    concurrency: 4
    multipart:
      enabled: true
      threshold_mb: 100   # files larger than this use multipart upload
      part_size_mb: 10

# ─────────────────────────────────────────────────────────────────
# Profiles
# ─────────────────────────────────────────────────────────────────
profiles:

  # ── Cloudflare R2 ──────────────────────────────────────────────
  cloudflare_r2:
    provider: cloudflare_r2
    description: "Cloudflare R2 — S3-compatible object storage"
    enabled: false                          # ← set true to activate

    credentials:
      account_id: ""                        # Cloudflare Account ID  (or ${CF_ACCOUNT_ID})
      access_key_id: ""                     # R2 API token key ID    (or ${CF_R2_ACCESS_KEY})
      secret_access_key: ""                 # R2 API token secret    (or ${CF_R2_SECRET_KEY})

    storage:
      bucket: ""                            # bucket name (required)
      # endpoint is auto-derived from account_id; override only for custom domains:
      # endpoint: "https://<account_id>.r2.cloudflarestorage.com"
      prefix: ""                            # optional prefix prepended to every object key
      public_url: ""                        # e.g. "https://cdn.example.com"

    upload:
      cache_control: "public, max-age=31536000"
      metadata:
        uploaded-by: "s3uploader"

  # ── Google Cloud Storage ────────────────────────────────────────
  gcs:
    provider: gcs
    description: "Google Cloud Storage"
    enabled: false                          # ← set true to activate

    credentials:
      # Path to a GCS service account JSON key file.
      # Leave both empty to use Application Default Credentials (gcloud auth).
      service_account_json: ""             # e.g. "/home/user/.gcs/sa-key.json"  (or ${GCS_SA_JSON})
      service_account_key: ""              # inline JSON (not recommended for production)

    storage:
      bucket: ""                           # bucket name (required)
      prefix: ""
      public_url: ""

    upload:
      storage_class: "STANDARD"           # STANDARD | NEARLINE | COLDLINE | ARCHIVE
      cache_control: ""
      metadata:
        uploaded-by: "s3uploader"

  # ── Amazon S3 ──────────────────────────────────────────────────
  aws_s3:
    provider: aws_s3
    description: "Amazon S3"
    enabled: false                         # ← set true to activate

    credentials:
      access_key_id: ""                    # (or ${AWS_ACCESS_KEY_ID})
      secret_access_key: ""               # (or ${AWS_SECRET_ACCESS_KEY})
      session_token: ""                   # optional — for STS / temporary creds

    storage:
      bucket: ""
      region: "us-east-1"
      prefix: ""
      public_url: ""

    upload:
      acl: "private"                      # private | public-read | public-read-write
      storage_class: "STANDARD"           # STANDARD | INTELLIGENT_TIERING | STANDARD_IA | GLACIER

  # ── MinIO ──────────────────────────────────────────────────────
  minio:
    provider: minio
    description: "Self-hosted MinIO"
    enabled: false                         # ← set true to activate

    credentials:
      access_key_id: ""                   # (or ${MINIO_ACCESS_KEY})
      secret_access_key: ""              # (or ${MINIO_SECRET_KEY})

    storage:
      bucket: ""
      endpoint: "http://localhost:9000"   # MinIO server URL (required)
      region: "us-east-1"                # MinIO accepts any region string
      path_style: true                   # MinIO requires path-style URLs
      prefix: ""

    upload:
      acl: "private"

  # ── Backblaze B2 ───────────────────────────────────────────────
  backblaze_b2:
    provider: backblaze_b2
    description: "Backblaze B2 — S3-compatible"
    enabled: false                         # ← set true to activate

    credentials:
      access_key_id: ""                   # B2 Application Key ID  (or ${B2_KEY_ID})
      secret_access_key: ""              # B2 Application Key     (or ${B2_APP_KEY})

    storage:
      bucket: ""
      endpoint: "https://s3.us-west-004.backblazeb2.com"   # update region as needed
      region: "us-west-004"
      prefix: ""

  # ── DigitalOcean Spaces ────────────────────────────────────────
  do_spaces:
    provider: do_spaces
    description: "DigitalOcean Spaces"
    enabled: false                         # ← set true to activate

    credentials:
      access_key_id: ""                   # (or ${DO_SPACES_KEY})
      secret_access_key: ""              # (or ${DO_SPACES_SECRET})

    storage:
      bucket: ""
      endpoint: "https://nyc3.digitaloceanspaces.com"   # update region
      region: "nyc3"
      prefix: ""
      public_url: ""                      # e.g. "https://mybucket.nyc3.cdn.digitaloceanspaces.com"

    upload:
      acl: "private"

  # ── Custom S3-compatible ───────────────────────────────────────
  custom:
    provider: custom
    description: "Any S3-compatible endpoint"
    enabled: false                         # ← set true to activate

    credentials:
      access_key_id: ""                   # (or ${CUSTOM_ACCESS_KEY})
      secret_access_key: ""              # (or ${CUSTOM_SECRET_KEY})

    storage:
      bucket: ""
      endpoint: ""                        # e.g. "https://s3.myprovider.com" (required)
      region: "auto"
      path_style: false
      prefix: ""
`

// WriteDefault writes the default config template to path.
// If force is false and the file already exists, it returns an error.
func WriteDefault(path string, force bool) error {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return err
		}
	}

	if _, err := os.Stat(path); err == nil && !force {
		return fmt.Errorf("config already exists at %s — use --force to overwrite", path)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	if err := os.WriteFile(path, []byte(defaultYAML), 0600); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	fmt.Printf("✓ Config written to %s\n\n", path)
	fmt.Println("Next steps:")
	fmt.Println("  1. Open the config and set  enabled: true  for the provider(s) you want.")
	fmt.Println("  2. Fill in credentials (or export env vars and use ${VAR} syntax).")
	fmt.Println("  3. Set  default_profile  to your preferred profile name.")
	fmt.Println("  4. Run:  s3uploader validate")
	return nil
}

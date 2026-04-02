# Version - v1.0.0

## Overview

Initial stable release of `s3-Uploader`, a unified Go CLI for uploading files to S3-compatible storage and Google Cloud Storage.

## Included Capabilities

- Multi-provider support (R2, AWS S3, GCS, MinIO, Backblaze B2, DO Spaces, custom S3)
- Profile-based configuration with environment variable expansion
- Safe first-run config generation (`init`)
- Config validation and profile readiness reporting (`validate`, `status`)
- File upload with optional destination key and dry-run mode
- Object listing by prefix
- Retry support and multipart upload options

## Stability

- CLI commands: Stable
- Config loading and profile selection: Stable
- Provider implementations (S3/GCS): Stable

## Notes

Future improvements may include additional provider-specific controls and richer operational telemetry.

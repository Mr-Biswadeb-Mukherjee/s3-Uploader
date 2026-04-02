// Package config owns the YAML schema, loading, env-expansion, and first-run generation.
// It imports nothing from this project — it is the foundation every other package reads.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ─────────────────────────────────────────────────────────────────────────────
// Schema
// ─────────────────────────────────────────────────────────────────────────────

type Config struct {
	Version        string              `yaml:"version"`
	DefaultProfile string              `yaml:"default_profile"`
	Defaults       UploadDefaults      `yaml:"defaults"`
	Profiles       map[string]*Profile `yaml:"profiles"`
}

type Profile struct {
	Provider    string      `yaml:"provider"`    // "cloudflare_r2" | "gcs" | "aws_s3" | "minio" | "backblaze_b2" | "do_spaces" | "custom"
	Description string      `yaml:"description"`
	Enabled     bool        `yaml:"enabled"`     // explicit on/off; also auto-disabled when creds are empty
	Credentials Credentials `yaml:"credentials"`
	Storage     Storage     `yaml:"storage"`
	Upload      Upload      `yaml:"upload"`
}

// IsReady reports whether this profile has the minimum credentials to connect.
// A profile with no credentials is silently skipped at startup.
func (p *Profile) IsReady() bool {
	if !p.Enabled {
		return false
	}
	switch p.Provider {
	case "gcs":
		return p.Credentials.ServiceAccountJSON != "" || p.Credentials.ServiceAccountKey != ""
	default: // all S3-compatible providers
		return p.Credentials.AccessKeyID != "" && p.Credentials.SecretAccessKey != ""
	}
}

type Credentials struct {
	// S3-compatible (R2, AWS, MinIO, B2, DO Spaces, Custom)
	AccessKeyID     string `yaml:"access_key_id"`
	SecretAccessKey string `yaml:"secret_access_key"`
	SessionToken    string `yaml:"session_token"`    // AWS only, optional
	AccountID       string `yaml:"account_id"`       // Cloudflare R2 only

	// GCS only
	ServiceAccountJSON string `yaml:"service_account_json"` // path to key file
	ServiceAccountKey  string `yaml:"service_account_key"`  // inline JSON (not recommended)
}

type Storage struct {
	Bucket    string `yaml:"bucket"`
	Region    string `yaml:"region"`
	Endpoint  string `yaml:"endpoint"`   // custom endpoint for S3-compatible APIs
	PathStyle bool   `yaml:"path_style"` // force path-style (MinIO)
	Prefix    string `yaml:"prefix"`
	PublicURL string `yaml:"public_url"`
}

type Upload struct {
	ACL          string            `yaml:"acl"`
	StorageClass string            `yaml:"storage_class"`
	ContentType  string            `yaml:"content_type"`
	CacheControl string            `yaml:"cache_control"`
	Metadata     map[string]string `yaml:"metadata"`
	Concurrency  int               `yaml:"concurrency"`
	RetryMax     int               `yaml:"retry_max"`
	RetryDelay   string            `yaml:"retry_delay"`
	Checksum     bool              `yaml:"checksum"`
	ProgressBar  bool              `yaml:"progress_bar"`
	Multipart    Multipart         `yaml:"multipart"`
}

type Multipart struct {
	Enabled     bool `yaml:"enabled"`
	ThresholdMB int  `yaml:"threshold_mb"`
	PartSizeMB  int  `yaml:"part_size_mb"`
}

type UploadDefaults struct {
	Upload Upload `yaml:"upload"`
}

// ─────────────────────────────────────────────────────────────────────────────
// Load
// ─────────────────────────────────────────────────────────────────────────────

// DefaultPath returns <binary_directory>/config.yaml.
func DefaultPath() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot determine executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(exePath), "config.yaml"), nil
}

// Load reads, env-expands, and unmarshals the config file.
// If the file does not exist it writes the default template and exits with a
// friendly message so the user can fill in their credentials.
func Load(path string) (*Config, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		fmt.Printf("No config found at %s\n", path)
		fmt.Println("Generating default config — fill in your credentials and re-run.")
		if err := WriteDefault(path, false); err != nil {
			return nil, err
		}
		os.Exit(0)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	expanded := os.ExpandEnv(string(raw))

	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	applyUploadDefaults(&cfg)
	return &cfg, nil
}

// applyUploadDefaults copies global defaults into each profile where the
// profile has not set its own value.
func applyUploadDefaults(cfg *Config) {
	d := cfg.Defaults.Upload
	for _, p := range cfg.Profiles {
		u := &p.Upload
		if u.Concurrency == 0 {
			u.Concurrency = d.Concurrency
		}
		if u.RetryMax == 0 {
			u.RetryMax = d.RetryMax
		}
		if u.RetryDelay == "" {
			u.RetryDelay = d.RetryDelay
		}
		if !u.Checksum && d.Checksum {
			u.Checksum = true
		}
		if !u.ProgressBar && d.ProgressBar {
			u.ProgressBar = true
		}
		if !u.Multipart.Enabled && d.Multipart.Enabled {
			u.Multipart = d.Multipart
		}
		if u.Multipart.ThresholdMB == 0 {
			u.Multipart.ThresholdMB = 100
		}
		if u.Multipart.PartSizeMB == 0 {
			u.Multipart.PartSizeMB = 10
		}
		if u.Concurrency == 0 {
			u.Concurrency = 4
		}
		if u.RetryMax == 0 {
			u.RetryMax = 3
		}
		if u.RetryDelay == "" {
			u.RetryDelay = "1s"
		}
	}
}

// GetProfile resolves a profile by name → default_profile → single profile.
func (c *Config) GetProfile(name string) (string, *Profile, error) {
	if name == "" {
		name = c.DefaultProfile
	}
	if name == "" && len(c.Profiles) == 1 {
		for k, v := range c.Profiles {
			return k, v, nil
		}
	}
	if name == "" {
		return "", nil, fmt.Errorf("no --profile specified and no default_profile set in config")
	}
	p, ok := c.Profiles[name]
	if !ok {
		return "", nil, fmt.Errorf("profile %q not found in config", name)
	}
	return name, p, nil
}

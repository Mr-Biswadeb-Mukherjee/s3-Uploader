# Project Structure

```text
s3-Uploader/
├── main.go                          # CLI wiring, profile resolution, command execution
├── go.mod                           # module and dependency definitions
├── go.sum
│
├── services/
│   ├── config/
│   │   ├── config.go                # config schema, loading, env expansion, defaults
│   │   └── generator.go             # default config template generation
│   │
│   └── providers/
│       ├── provider.go              # Provider interface + shared helpers
│       ├── s3.go                    # S3-compatible provider implementation
│       └── gcs.go                   # Google Cloud Storage provider implementation
│
├── README.md
├── AGENTS.md
├── CONTRIBUTING.md
├── SECURITY.md
├── CODE_OF_CONDUCT.md
├── VERSION.md
├── LICENSE
└── NOTICE.md
```

## Dependency Direction

`main -> services/config + services/providers`

- `services/config` does not import other internal packages.
- `services/providers` does not import `services/config`.
- `main.go` is the only wiring/orchestration layer.

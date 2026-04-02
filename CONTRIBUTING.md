# Contributing to s3-Uploader

Thank you for contributing.

## Before You Start

1. Read `README.md` for current usage and commands.
2. Read `AGENTS.md` and follow project rules.
3. Keep changes aligned with existing package boundaries.

## Development Setup

```bash
go mod tidy
go build ./...
go test ./...
```

## Contribution Guidelines

1. Keep pull requests focused and small.
2. Prefer modifying existing modules over creating new ones.
3. Keep behavior backward-compatible unless a breaking change is discussed.
4. Add tests when changing logic that can regress.
5. Keep docs in sync with code changes.

## Architecture Expectations

- `main.go` handles CLI orchestration and provider wiring.
- `services/config` owns config schema/loading/default generation.
- `services/providers` owns upload/list provider implementations.
- Avoid cross-module coupling beyond this flow.

## Pull Request Checklist

1. Build passes: `go build ./...`
2. Tests pass: `go test ./...`
3. Docs updated when CLI/config behavior changed
4. No unrelated refactors in the same PR

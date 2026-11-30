# Backend Guidelines

## Structure

This is a Go 1.24+ service. The executable entry point is `cmd/server/main.go`.
Place application-only packages in `internal/`, potentially reusable packages in
`pkg/`, configuration templates in `configs/`, and database migrations in
`migrations/`. Keep transport, business logic, and persistence concerns in
separate packages as the service grows.

## Commands

Run commands from `backend/`:

- `go run ./cmd/server` starts the service locally.
- `go build ./cmd/server` verifies the server executable builds.
- `go test ./...` runs all package tests.
- `gofmt -w .` formats Go source files; run it on changed Go files before
  committing.

## Style & Tests

Use idiomatic Go and `gofmt` formatting. Package names are short and lowercase;
exported identifiers use `PascalCase`, while unexported identifiers use
`camelCase`. Avoid placing application code in `cmd/`; wire dependencies there
and keep behavior in packages below `internal/`.

Add tests beside implementation as `*_test.go`. Name tests after observable
behavior, for example `TestMonitorService_CreateRejectsInvalidURL`. Exercise both
successful behavior and relevant error paths. Run `go test ./...` before opening
a pull request.

## Configuration & Migrations

Do not commit credentials. Document required environment variables or provide a
sanitized example under `configs/`. Make migrations ordered, reversible when
practical, and include them whenever a storage schema change is required.

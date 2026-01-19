# Dagster OSS AuthN/AuthZ Proxy (Scaffold)

Minimal Go scaffold for a reverse proxy that fronts Dagster OSS with OIDC authentication
and GraphQL-aware authorization as described in `specs.md`.

## What's Included

- Basic HTTP server with placeholder handlers for:
  - `/auth/login`
  - `/auth/callback`
  - `/auth/logout`
  - `/graphql`
  - `/`
- Config loading from a minimal YAML parser (supports the included example).
- Example config and adapter YAML files.

## Quick Start

```bash
cp config.yaml.example config.yaml
go run ./cmd/dagster-proxy --config config.yaml
```

## Configuration

Edit `config.yaml` to set:

- `listen_addr`: address for the proxy.
- `upstream`: Dagster webserver URL.
- `oidc`: issuer/client config.
- `session`: cookie and signing config.
- `adapter.id`: which adapter YAML to load.
- `authorization.assignments`: roles per user/location.

## Next Steps

- Implement OIDC login and callback flow.
- Validate/issue session JWTs.
- Parse/normalize GraphQL, enforce adapter rules, and proxy upstream.
- Implement indirection map caching and response filtering.
- Replace the minimal YAML parser with a full YAML implementation.

## Files

- `config.yaml.example`: sample runtime configuration.
- `adapters/dagster_1_x.yaml.example`: adapter scaffold.

## Development

```bash
# format
go fmt ./...

# build
go build ./cmd/dagster-proxy
```

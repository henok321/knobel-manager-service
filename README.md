# Knobel Manager Service

> [!IMPORTANT]
> This repository has moved to [henok321/knobel-manager](https://github.com/henok321/knobel-manager/tree/main/service) and is archived. Development continues in the monorepo.

[![CI/CD Pipeline](https://github.com/henok321/knobel-manager-service/actions/workflows/pipeline.yml/badge.svg)](https://github.com/henok321/knobel-manager-service/actions/workflows/pipeline.yml)
[![CodeQL Advanced](https://github.com/henok321/knobel-manager-service/actions/workflows/codeql.yml/badge.svg)](https://github.com/henok321/knobel-manager-service/actions/workflows/codeql.yml)
[![CodeFactor](https://www.codefactor.io/repository/github/henok321/knobel-manager-service/badge)](https://www.codefactor.io/repository/github/henok321/knobel-manager-service)

## Overview

REST API service for the dice game "Knobeln" (aka "Schocken") tournament manager. Built with Go, OpenAPI-first design,
PostgreSQL, and Firebase JWT authentication.

**Client app**: [knobel-manager-app](https://github.com/henok321/knobel-manager-app)

## Architecture

```mermaid
graph TB
    Client[Client App<br/>React Frontend]
    API[Knobel Manager Service<br/>Go REST Service<br/>:8080]
    DB[(PostgreSQL<br/>Database)]
    Firebase[Firebase Auth<br/>JWT Validation]
    Metrics[Prometheus<br/>Metrics<br/>:9090]
    Client -->|HTTP + JWT Bearer Token| API
    Client -.->|Authenticate| Firebase
    API -->|Validate JWT| Firebase
    API -->|SQL Queries| DB
    API -->|Export Metrics| Metrics
```

The system uses a client-server model:

- **OpenAPI-First**: Server interfaces generated from `openapi/openapi.yaml` using `oapi-codegen`
- **Database**: PostgreSQL with GORM, migrations via `goose`
- **Authentication**: Firebase JWT tokens validated on each request
- **Deployment**: GitHub Actions CI/CD pipeline
- **Monitoring**: Prometheus metrics at `:9090/metrics`, health endpoints at `:8080/health/live` (liveness) and
  `:8080/health/ready` (readiness)

## Prerequisites

- [Go](https://go.dev/doc/install)
- [Docker](https://docs.docker.com/get-docker/)
- [pre-commit](https://pre-commit.com/) (`pip install pre-commit`)
- Firebase service account credentials (see Setup)

## Setup

1. Download Firebase credentials
   from [Firebase Console](https://console.firebase.google.com/u/1/project/knobel-manager-webapp/settings/serviceaccounts/adminsdk)
   and save as `firebaseServiceAccount.json`
2. Run setup:

   ```sh
   make setup  # Installs hooks, starts database, runs database migrations, creates .env for local development
   make reset  # Reset docker database, remove .env, uninstall pre-commit hooks (run make setup again)
   ```

## Environment Variables

Required variables (set by `make setup` in `.env` for local development):

| Variable           | Description                                                        |
|--------------------|--------------------------------------------------------------------|
| `FIREBASE_SECRET`  | Base64-encoded Firebase service account JSON                       |
| `ENVIRONMENT`      | Environment name (`local` for debug logging, otherwise info level) |
| `DATABASE_URL`     | PostgreSQL connection string                                       |
| `DB_MIGRATION_DIR` | Directory for database migrations                                  |

## Development

```sh
set -o allexport             # Export all variables
source .env                  # Load environment variables
go run cmd/main.go           # Start API server (localhost:8080)
set +o allexport             # Disable exporting variables

# Only needed when OpenAPI spec changes:
make openapi-generate        # Regenerate server code from spec
```

## Code Quality

```sh
make lint                   # Run golangci-lint only (fast)
make lint-all               # Run all pre-commit hooks
make test                   # Run tests
```

## Build & Deploy

```sh
make build                  # Build binary
set -a
source .env
set +a
./bin/knobel-manager-service    # Run binary (requires sourced .env)
```

Deployment happens automatically via GitHub Actions on push to main. Server setup, TLS, backups and
rollback are documented in [DEPLOYMENT.md](DEPLOYMENT.md).

## Maintenance

```sh
make update                  # Update Go modules
make clean                   # Remove build artifacts
make help                    # List all Makefile targets
```

## License

Licensed under MIT License (see [LICENSE](LICENSE) file for details).

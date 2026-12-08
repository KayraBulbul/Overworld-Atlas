# Overworld Atlas

Overworld Atlas is the community website and archive for a private Fabric Minecraft server. It is built as a modular monolith with a React/TypeScript frontend, a Go/Chi REST API, and PostgreSQL.

Project status, planning, and session history are tracked with [Trail](https://github.com/KayraBulbul/Trail) (`trail status`, `trail log`, `trail plan`).

## Stack

- **Frontend (`web/`)**: React, TypeScript, Vite, React Router, TanStack Query, modern nested CSS (Cloudflare Pages)
- **Backend (`api/`)**: Go, Chi, `pgx/v5`, `sqlc`, Goose, `log/slog` (Docker on Proxmox via Cloudflare Tunnel + Caddy)
- **Database**: PostgreSQL 17 (Docker Compose locally and on Proxmox)

## Requirements

- Node.js 22.12+ and npm
- Go 1.26+
- Docker with Docker Compose
- `goose` and `sqlc` (for database schema and query changes)

## Local Setup

Environment variable examples are committed in `web/.env.example` and `api/.env.example`. Keep local overrides in ignored `.env` files and never point local development at production databases.

```bash
# Install frontend dependencies
make install

# Start local PostgreSQL (localhost:5432)
make db-up

# Apply database migrations
goose -dir api/internal/database/migrations postgres "$DATABASE_URL" up

# Start the Go API (http://localhost:8080 by default)
make api

# Start the React dev server (http://localhost:5173)
make web
```

Stop PostgreSQL with `make db-down`.

In development, Vite proxies `/api` to `http://localhost:8080`. In production, either serve `/api` through a same-origin reverse proxy or set `VITE_API_BASE_URL` on the web build and `CORS_ALLOWED_ORIGIN` on the Go API to match the web origin.

## API Endpoints (`/api/v1`)

- `GET /api/v1/health` — Internal API liveness check (independent of PostgreSQL and Minecraft)
- `GET /api/v1/ready` — Readiness probe verifying PostgreSQL connectivity
- `GET /api/v1/server/status` — Live Minecraft server-list status with short in-memory cache and stale fallback
- `GET /api/v1/players` — Paginated persistent player directory with optional case-insensitive `?search=`
- `GET /api/v1/players/{username}` — Case-insensitive player profile lookup
- `GET /api/v1/stories` — Paginated published stories ordered newest first
- `GET /api/v1/stories/{slug}` — Published story detail
- `GET /api/v1/events` — Paginated published events filtered by `?status=upcoming|ongoing|past`
- `GET /api/v1/events/{slug}` — Published event detail with derived status

## Database Workflow

1. Add a Goose migration under `api/internal/database/migrations/` (never rewrite an applied shared migration).
2. Add or update SQL queries under `api/internal/database/queries/`.
3. Regenerate database access code with `cd api && sqlc generate` (never edit `api/internal/database/generated/` manually).

## Checks

Run all frontend and backend checks:

```bash
make check
```

This runs Prettier formatting checks, oxlint, TypeScript type checking, Vitest tests, Vite production build, `gofmt`, `go vet`, `go test -race` (including PostgreSQL integration tests when `TEST_DATABASE_URL` is set), and the Go server build.

## Production Deployment

See [deploy/README.md](deploy/README.md) for the Cloudflare Pages + Proxmox (Docker Compose, Caddy, Cloudflare Tunnel, rolling backups, and HTTPS BlueMap proxy) setup guide.

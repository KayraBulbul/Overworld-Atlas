# Production Deployment (Cloudflare Pages + Proxmox)

Overworld Atlas uses a hybrid architecture with zero open home ports and zero cold starts:

- **`https://<SITE_DOMAIN>`**: Static Vite frontend hosted on **Cloudflare Pages** (global CDN, auto-built on push to `main`).
- **`https://api.<SITE_DOMAIN>`**: Go/Chi API + PostgreSQL 17 on your **Proxmox** VM/LXC, exposed outbound via **Cloudflare Tunnel** → **Caddy**.
- **`https://map.<SITE_DOMAIN>`**: WiseHosting HTTP BlueMap proxied over HTTPS through **Cloudflare Tunnel** → **Caddy** with `frame-ancestors` restricted to `https://<SITE_DOMAIN>`.

Keeping web, API, and map under one registrable domain ensures Phase 5 `SameSite=Lax` HTTP-only session cookies work across Safari and Firefox without third-party cookie restrictions.

## 1. Cloudflare Pages (`web/`)

Connect this GitHub repository to Cloudflare Pages:

- **Root directory:** `web`
- **Build command:** `npm run build`
- **Build output directory:** `dist`
- **Node version:** `22`
- **Production environment variables:**
  - `VITE_API_BASE_URL=https://api.<SITE_DOMAIN>/api/v1`
  - `VITE_BLUEMAP_URL=https://map.<SITE_DOMAIN>/`
- Bind custom domain `<SITE_DOMAIN>`.

During `vite build`, `web/vite.config.ts` automatically generates `dist/_headers` with immutable caching for `/assets/*` and `/fonts/*` plus a strict CSP (zero `'unsafe-inline'`, locked to the exact `VITE_API_BASE_URL` and `VITE_BLUEMAP_URL` origins).

## 2. Cloudflare Tunnel

In Cloudflare Zero Trust → Networks → Tunnels, create a tunnel and configure two public hostnames pointing at the internal Caddy service:

| Public Hostname | Service URL |
|---|---|
| `api.<SITE_DOMAIN>` | `http://caddy:80` |
| `map.<SITE_DOMAIN>` | `http://caddy:80` |

Copy the tunnel token into `CLOUDFLARE_TUNNEL_TOKEN` in `deploy/.env.prod`.

## 3. Proxmox Host Setup

Inside a dedicated Docker-enabled VM or LXC on Proxmox:

```bash
cp deploy/.env.prod.example deploy/.env.prod
# Edit deploy/.env.prod with your domain, strong Postgres password, and tunnel token
docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod pull
docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod up -d
```

On startup, the API container verifies PostgreSQL connectivity and automatically applies embedded Goose migrations before serving traffic. Docker monitors health via `/server -healthcheck` (`GET /api/v1/ready`).

## 4. Routine Updates

Merges to `main` touching `api/` automatically publish a new ~12–14 MB distroless image to GHCR via `.github/workflows/publish-api.yml`. Update on Proxmox with:

```bash
docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod pull api
docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod up -d api
```

## 5. Backups & Post-Deploy Verification

- Daily at 03:00 UTC, `db-backup` writes a gzip-compressed `pg_dump` to the `postgres_backups` volume and prunes files older than `BACKUP_RETENTION_DAYS` (default 7 days; text/metadata only, typically a few MB total).
- Verify manually:
  ```bash
  # Trigger one backup immediately
  docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod exec db-backup /usr/local/bin/backup-postgres.sh

  # Verify edge compression, health, and readiness
  curl -sI -H 'Accept-Encoding: zstd, br, gzip' "https://api.<SITE_DOMAIN>/api/v1/stories"
  curl -fsS "https://api.<SITE_DOMAIN>/api/v1/health"
  curl -fsS "https://api.<SITE_DOMAIN>/api/v1/ready"
  ```
- For off-box Cloudflare R2 backups (free 10 GB tier), sync the `postgres_backups` volume from the Proxmox host via `rclone sync` on a daily systemd timer/cron, or set `BACKUP_UPLOAD_CMD`.

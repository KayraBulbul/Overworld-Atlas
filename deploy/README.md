# Production Deployment (Cloudflare Pages + Proxmox)

Overworld Atlas uses a hybrid architecture with zero open home ports and zero cold starts:

- **`https://<SITE_DOMAIN>`**: Static Vite frontend hosted on **Cloudflare Pages** (global CDN, auto-built on push to `main`).
- **`https://api.<SITE_DOMAIN>`**: Go/Chi API + PostgreSQL 17 on your **Proxmox** VM/LXC, exposed outbound via **Cloudflare Tunnel** → **Caddy**.
- **`https://map.<SITE_DOMAIN>`**: WiseHosting HTTP BlueMap proxied over HTTPS through **Cloudflare Tunnel** → **Caddy** with `frame-ancestors` restricted to `https://<SITE_DOMAIN>`.

Keeping web, API, and map under one registrable domain ensures Phase 5 `SameSite=Lax` HTTP-only session cookies work across Safari and Firefox without third-party cookie restrictions.

## 1. Cloudflare Workers Static Assets (`web/`)

Connect this GitHub repository to **Cloudflare Workers & Pages → Create application → From Git repository**:

- **Project name:** `overworld-atlas` (matches `web/wrangler.jsonc`)
- **Root directory** *(under Advanced settings)*: `web`
- **Build command:** `npm run build`
- **Deploy command:** `npx wrangler deploy`
- **Environment variables** *(add under Advanced settings for Production & Preview)*:
  - `NODE_VERSION=22` (also pinned in `web/.nvmrc`)
  - `VITE_API_BASE_URL=https://api.<SITE_DOMAIN>/api/v1` (required on Cloudflare builds — must use `https://`)
  - `VITE_BLUEMAP_URL=https://map.<SITE_DOMAIN>/`
  - `VITE_MEDIA_BASE_URL=https://media.<SITE_DOMAIN>` (Phase 7 R2 custom media domain — allowed in CSP `img-src`)
  - `VITE_R2_UPLOAD_ORIGIN=https://<ACCOUNT_ID>.r2.cloudflarestorage.com` (Phase 7 R2 S3 endpoint origin — allowed in CSP `connect-src` for direct browser presigned `PUT`s)
- Bind custom domain `<SITE_DOMAIN>` under **Settings → Domains & Routes**.

During `vite build`, `web/vite.config.ts` automatically generates `dist/_headers` (honored natively by Workers Static Assets) with immutable caching for hashed `/assets/*`, 30-day caching for `/fonts/*`, and a strict CSP (zero `'unsafe-inline'`, locked to the exact `VITE_API_BASE_URL` and `VITE_BLUEMAP_URL` origins).

*(Note: Cloudflare preview builds also run with `WORKERS_CI=1` and `mode=production`, so set `VITE_API_BASE_URL` in both Production and Preview. Preview URLs `*.workers.dev` will not match production `CORS_ALLOWED_ORIGIN` or `frame-ancestors`; test live API/map integration on the custom domain.)*

## 2. Cloudflare Tunnel & Edge Caching

In Cloudflare Zero Trust → Networks → Tunnels, create a tunnel and configure two public hostnames pointing at the internal Caddy service:

| Public Hostname | Service URL |
|---|---|
| `api.<SITE_DOMAIN>` | `http://caddy:80` |
| `map.<SITE_DOMAIN>` | `http://caddy:80` |

Optional bandwidth tip: add a Cloudflare Cache Rule on `map.<SITE_DOMAIN>` matching `/maps/*/tiles/*` with a short Edge TTL (e.g. 5–15 minutes) so BlueMap tile requests are served from Cloudflare's edge instead of traversing your Proxmox uplink twice.

Copy the tunnel token into `CLOUDFLARE_TUNNEL_TOKEN` in `deploy/.env.prod`.

## 3. Proxmox Host Setup

Because this repository is **private**, authenticate both Git (for `deploy/Caddyfile` and `backup-postgres.sh`) and GHCR (for the private API container image) on your Proxmox VM/LXC:

1. **Clone the repo** using a read-only GitHub Deploy Key (Settings → Deploy keys):
   ```bash
   git clone git@github.com:KayraBulbul/Overworld-Atlas.git
   cd Overworld-Atlas
   ```
2. **Log in to GHCR** with a read-only GitHub PAT (`read:packages` scope — or mark the package public in GHCR package settings):
   ```bash
   echo "$GHCR_READ_PAT" | docker login ghcr.io -u <github-username> --password-stdin
   ```
3. **Configure env and start the stack** (generate a URL-safe Postgres password with `openssl rand -hex 32`):
   ```bash
   cp deploy/.env.prod.example deploy/.env.prod
   # Edit deploy/.env.prod with SITE_DOMAIN, POSTGRES_PASSWORD, CLOUDFLARE_TUNNEL_TOKEN,
   # and Phase 5 Discord OAuth variables (DISCORD_CLIENT_ID, DISCORD_CLIENT_SECRET,
   # DISCORD_REDIRECT_URI=https://api.<SITE_DOMAIN>/api/v1/auth/discord/callback, ADMIN_DISCORD_IDS)
   docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod pull
   docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod up -d
   ```

   In the Discord Developer Portal → OAuth2 → Redirects, register `https://api.<SITE_DOMAIN>/api/v1/auth/discord/callback` (and `http://localhost:5173/api/v1/auth/discord/callback` for local development). Session cookies use `__Host-oa_session` (host-only on `api.<SITE_DOMAIN>`, `HttpOnly`, `Secure`, `SameSite=Lax`), ensuring other subdomains such as `bios.<SITE_DOMAIN>` never receive Overworld Atlas session cookies.

On startup, the API container verifies PostgreSQL connectivity and automatically applies embedded Goose migrations (under a PostgreSQL session lock) before serving traffic. Docker monitors container readiness via `/server -healthcheck` (`GET /api/v1/ready` over loopback).

## 4. Routine Updates

After CI passes on `main`, `.github/workflows/publish-api.yml` builds and pushes a ~24 MB distroless image to GHCR. Update on Proxmox with:

```bash
git pull --ff-only
docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod pull api
docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod up -d api
```

## 5. Backups, Restore & Verification

- Daily at 03:00 UTC, `db-backup` writes a verified gzip-compressed `pg_dump` to the `postgres_backups` volume and keeps the newest `BACKUP_RETENTION_COUNT` valid archives (default 7; text/metadata only, typically a few MB total).
- **Off-box Cloudflare R2 sync (recommended):** install `rclone` on the Proxmox host, find the volume mountpoint with `docker volume inspect --format '{{.Mountpoint}}' overworld-atlas_postgres_backups`, and run a daily host cron/systemd timer executing `rclone sync <mountpoint> r2:<bucket>/postgres-backups`.
- **Manual backup & verification:**
  ```bash
  # Trigger one backup immediately
  docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod exec db-backup sh /usr/local/bin/backup-postgres.sh

  # Verify edge compression, health, and readiness
  curl -sD - -o /dev/null -H 'Accept-Encoding: zstd, br, gzip' "https://api.<SITE_DOMAIN>/api/v1/stories"
  curl -fsS "https://api.<SITE_DOMAIN>/api/v1/health"
  curl -fsS "https://api.<SITE_DOMAIN>/api/v1/ready"
  ```
- **Restore from a backup archive:**
  ```bash
  gunzip -c /path/to/overworld_atlas_<timestamp>.sql.gz \
    | docker compose -f docker-compose.prod.yml --env-file deploy/.env.prod exec -T postgres \
        psql -U overworld_atlas -d overworld_atlas
  ```

## 6. Phase 7 Cloudflare R2 Media Bucket Setup

Create a dedicated Cloudflare R2 bucket (separate from any private `postgres-backups` bucket) for public `/screenshots` and optional story cover images:

1. **Custom Domain:** Under R2 bucket **Settings → Custom Domains**, connect `media.<SITE_DOMAIN>` (HTTPS, global Cloudflare CDN caching).
2. **CORS Policy:** Under R2 bucket **Settings → CORS Policy**, add:
   ```json
   [
     {
       "AllowedOrigins": ["https://<SITE_DOMAIN>", "http://localhost:5173"],
       "AllowedMethods": ["PUT", "GET", "HEAD"],
       "AllowedHeaders": ["Content-Type", "Cache-Control"],
       "MaxAgeSeconds": 3600
     }
   ]
   ```
3. **API Token:** Create an R2 API Token with **Object Read & Write** scoped only to this media bucket, and set `R2_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com`, `R2_BUCKET`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, and `R2_PUBLIC_BASE_URL=https://media.<SITE_DOMAIN>` in `deploy/.env.prod`.
4. **Frontend CSP:** Set `VITE_MEDIA_BASE_URL=https://media.<SITE_DOMAIN>` and `VITE_R2_UPLOAD_ORIGIN=https://<ACCOUNT_ID>.r2.cloudflarestorage.com` in Cloudflare Workers/Pages build environment variables so generated `_headers` permits both media display (`img-src`) and direct presigned uploads (`connect-src`).
5. **Lifecycle Rule (recommended):** Add an R2 bucket Object Lifecycle Rule targeting prefix `staging/` to auto-delete objects after 1 day as defense-in-depth alongside the Go API sweeper, and optionally block `/staging/*` via a Cloudflare WAF Custom Rule on `media.<SITE_DOMAIN>`.

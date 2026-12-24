# service-manager

Pi console — shows Docker container status and a detailed host memory breakdown (apps, buffers, page cache, slab, swap). Deployed as part of the homelab infra stack and accessible at `/services/` on the Pi's Tailscale hostname.

Built with a Go backend (stdlib + golang-jwt) and a React/Vite frontend. Auth is handled by account-manager via OAuth 2.0 PKCE — service-manager holds only the RSA public key and verifies tokens locally.

The dashboard auto-refreshes every 10 s and shows a "Updated Xs ago" timestamp. Running and stopped containers are displayed in separate sections. Running containers can be sorted by name, CPU, or memory.

---

## Repo layout

```
service-manager/
  main.go                      — server entry point, route wiring
  internal/
    auth/
      pkce.go                  — PKCE code_verifier and code_challenge generation
      jwt.go                   — RS256 JWT parsing and verification
      jwks.go                  — JWKSKeyProvider: fetches RSA public key at startup (with retry), refreshes hourly in background
      middleware.go            — HTTP middleware: verifies sm_token cookie, returns 401 or 403 JSON
    docker/
      types.go                 — Docker API response types (ContainerSummary, ContainerStats)
      client.go                — HTTP client over /var/run/docker.sock
    system/
      metrics.go               — /proc/meminfo parser, MetricsReader interface
    api/
      containers.go            — GET /api/containers
      system.go                — GET /api/system
      oauth.go                 — GET /oauth/start, GET /oauth/callback, POST /api/auth/logout
  client/                      — React + Vite SPA
    src/
      api.ts                   — fetch wrapper; auto-redirects to /oauth/start on 401
      App.tsx                  — polling dashboard (refreshes every 10 s); running/stopped grouping; sort by name, CPU, memory
      components/
        ContainerCard.tsx
        SystemMemory.tsx
  e2e/                         — Playwright end-to-end tests
    tests/
      auth.spec.ts             — unauthenticated flows (8 tests)
      dashboard.spec.ts        — authenticated dashboard (7 tests) + 1 unauthenticated redirect test
  Dockerfile                   — Go multi-stage, GOARCH=arm64, scratch runtime
```

---

## Environment variables

| Variable | Required | Description |
|---|---|---|
| `PORT` | No | Listen port (default: `8082`) |
| `ACCOUNT_MANAGER_URL` | Yes | Base URL of account-manager, e.g. `http://account-manager:3001`. The RSA public key is fetched automatically from `ACCOUNT_MANAGER_URL/.well-known/jwks.json` at startup — no key file needed. |
| `JWT_ISSUER` | Yes | Must equal account-manager's `JWT_ISSUER`. Access tokens with another issuer are refused. |
| `OAUTH_AUTHORIZE_URL` | Yes | Full authorize URL of account-manager, e.g. `http://account-manager:3001/authorize` |
| `OAUTH_CLIENT_ID` | Yes | Client ID from `npm run setup` in account-manager |
| `OAUTH_CLIENT_SECRET` | Yes | Client secret from `npm run setup` in account-manager |
| `OAUTH_REDIRECT_URI` | Yes | Full callback URL registered with account-manager, e.g. `https://yourpi.ts.net/services/oauth/callback` |
| `DOCKER_SOCKET` | No | Path to Docker socket (default: `/var/run/docker.sock`) |

---

## Development

### Backend

```bash
# From service-manager/
go run .
```

The server starts on `:8082`. It fetches the RSA public key from account-manager's JWKS endpoint at startup, so account-manager must be running first.

```bash
export ACCOUNT_MANAGER_URL=http://localhost:3001
export JWT_ISSUER=http://localhost:3001
export OAUTH_CLIENT_ID=service-manager
export OAUTH_CLIENT_SECRET=<from-setup-output>
export OAUTH_REDIRECT_URI=http://localhost:5175/oauth/callback
go run .
```

### Frontend

```bash
cd client
npm install
npm run dev   # starts Vite dev server on :5175, proxies /api and /oauth to :8082
```

Open `http://localhost:5175/services/`.

---

## Tests

### Unit and integration (Go)

```bash
go test ./...
```

Covers:
- `internal/auth` — PKCE generation, JWT verification, JWKS key loading, middleware (5 subtests with valid/expired/malformed/wrong-key tokens)
- `internal/docker` — JSON unmarshalling, Docker HTTP client over a fake unix socket
- `internal/system` — /proc/meminfo parsing, edge cases (missing fields, empty input)
- `internal/api` — all handlers via `httptest`, with stub Docker client and stub metrics reader

### End-to-end (Playwright)

```bash
cd e2e
npm install
npx playwright install chromium

# Run unauthenticated tests (no stack needed — just the Go backend):
BASE_URL=http://localhost:8082 npx playwright test tests/auth.spec.ts

# Run authenticated dashboard tests (needs full stack running):
# 1. Obtain a valid sm_token cookie and save it to a Playwright storageState file
# 2. Point STORAGE_STATE at that file
BASE_URL=https://yourpi.ts.net STORAGE_STATE=./auth-state.json npx playwright test
```

The authenticated tests in `dashboard.spec.ts` are automatically skipped when `STORAGE_STATE` is not set — they will not produce false failures in CI.

---

## API

All API routes require the `sm_token` httpOnly cookie: an RS256 access token that account-manager issued for service-manager to an admin. A missing or invalid token returns `401 {"error":"unauthenticated"}`. A valid token of a non-admin returns `403 {"error":"forbidden"}`.

| Method | Path | Description |
|---|---|---|
| `GET` | `/health` | Health check — always returns 200 (no auth required) |
| `GET` | `/api/containers` | List all containers with state, memory usage, CPU usage, and restart count |
| `GET` | `/api/system` | Host memory stats (total, used, free, %) |
| `GET` | `/oauth/start` | Initiates PKCE OAuth flow → redirects to account-manager |
| `GET` | `/oauth/callback` | Handles auth code, sets `sm_token` + `sm_refresh` cookies |
| `POST` | `/api/auth/logout` | Clears `sm_token` and `sm_refresh` cookies |

### GET /api/containers

```json
[
  {
    "id": "abc123",
    "name": "nginx",
    "image": "nginx:alpine",
    "state": "running",
    "status": "Up 3 hours",
    "memoryUsageBytes": 10485760,
    "memoryLimitBytes": 33554432,
    "cpuPercent": 15.5,
    "restartCount": 2
  }
]
```

`memoryUsageBytes` is RSS (usage minus page cache), matching what `docker stats` shows. `cpuPercent` uses the same delta calculation as `docker stats`. Both are `0` for non-running containers. `restartCount` is the lifetime restart count reported by the Docker daemon.

### GET /api/system

```json
{
  "memTotalKB": 2048000,
  "memUsedKB": 1248000,
  "memFreeKB": 800000,
  "memUsedPct": 60.9,
  "buffersKB": 50000,
  "cachedKB": 400000,
  "slabKB": 30000,
  "swapTotalKB": 524288,
  "swapUsedKB": 262144
}
```

`memUsedKB` is `MemTotal − MemAvailable`, and `memFreeKB` is `MemAvailable` from `/proc/meminfo` (reclaimable free, not raw `MemFree`); the two sum to `memTotalKB`. `buffersKB`, `cachedKB`, and `slabKB` are the kernel buffer cache, page cache, and slab allocator respectively. They are shown as reclaimable-cache details, not subtracted from `memUsedKB`: `MemAvailable` already counts the reclaimable part, so subtracting them would double-count it. `swapUsedKB` is `SwapTotal − SwapFree`; both swap fields are `0` when the host has no swap configured.

---

## Deployment

Deployed via the infra repo's `deploy.sh`. See [homelab-infra/README.md](../homelab-infra/README.md) for the full deployment guide.

The Go backend reads from `/var/run/docker.sock` (mounted read-only in docker-compose). The frontend is served by nginx as a static build output — it is not embedded in the Go binary.

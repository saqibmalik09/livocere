# Xani backend services

Cell-sharded, event-driven backend. Go workspace, native Windows dev
environment (portable binaries, **no Docker**).

## Layout

| Path | What |
|---|---|
| `pkg/` | Shared library: snowflake IDs, Argon2id passwords, PASETO v4.public tokens, HTTP plumbing + rate limiting |
| `identity/` | Identity service: signup (email, Google), multi-identifier login, password activation, refresh rotation, bans, device limits, audit log |
| `identity/internal/migrations/sql/` | Versioned SQL migrations (goose format, embedded in the binary) |
| `dev/` | Dev runner: portable PostgreSQL + `.env` bootstrap + smoke tests |

## Quick start

```powershell
cd backend-services\dev
.\dev.ps1 setup      # once: download portable Postgres, init cluster, write .env
.\dev.ps1 migrate    # apply SQL migrations
.\dev.ps1 serve      # run the identity API on :8081
.\smoke.ps1          # end-to-end auth flow test (separate terminal)
```

`dev\.env` holds local secrets (PASETO seed, DB URL) and is git-ignored.
Google sign-in needs `GOOGLE_CLIENT_IDS` in `.env` (or the
`auth.google_client_ids` row in `app_settings`).

## Identity API (v1)

| Endpoint | Purpose |
|---|---|
| `POST /v1/auth/signup` | Email signup (full name, username, email, password, country, location, device) |
| `POST /v1/auth/google` | Google sign-in — creates the account on first use |
| `POST /v1/auth/login` | One endpoint: email **or** username **or** phone + password |
| `POST /v1/auth/refresh` | Rotate refresh token (replay of an old token revokes the whole session family) |
| `POST /v1/auth/logout` | Revoke the session family |
| `POST /v1/auth/password/activate` | Social-only account sets new+confirm password to enable password login |
| `GET /v1/config` | App name + enabled features (dashboard-editable via `app_settings`) |

Every attempt (success or blocked) is recorded in `auth_attempts` with device,
IP, outcome code, and message. Enforcement — banned device / banned email /
banned user / blocked country / max accounts per device — fails closed and
runs on signup, login, and refresh.

## Design rules baked in

- BIGINT snowflake IDs (time-sortable, cell-addressable), never UUIDs on hot tables
- Lean `users` table (identifiers + state only); profile/credentials/oauth are satellite tables
- Every index exists for a named query; keyset pagination only
- Access tokens are PASETO v4.public — the gateway verifies locally, zero DB reads per request
- Refresh tokens stored as SHA-256 hashes, rotating families with theft detection
- Product config (`app.name`, device limits, provider keys) lives in `app_settings`,
  cached in-process, refreshed every 30 s — dashboard change, not a deploy
- Audit logging is async and bounded — it can never stall a login

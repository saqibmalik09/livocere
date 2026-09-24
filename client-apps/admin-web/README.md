# Admin console

Web console for the same identity API and Postgres that serve the mobile apps.
No direct database access from the browser.

## Setup

```bash
cp .env.example .env
npm install
npm run dev
```

Open http://localhost:5173. Vite proxies `/v1` to `VITE_API_BASE_URL`.

## Super Admin (seeded on identity boot)

- Email: `superadministrator@gmail.com`
- Username: `superadmin`
- Password: `simple123password`

Restart identity after deploy so the seed runs once (idempotent).

## Scripts

- `npm run dev` — local SPA + API proxy
- `npm run build` — production assets in `dist/`
- `npm run preview` — serve `dist/`

Serve `dist/` behind the same host as `/v1` in production (nginx reverse proxy), or configure CORS on identity for the console origin.

## Scope (phase 1)

- Sign in with email or username + password
- Gate on `admin.view_dashboard`
- Overview shell, profile (name, bio, username, avatar, password)
- Multi-role / user management: next

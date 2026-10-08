# App branches (MaxLive vs Omni)

This repo ships **two apps** from one codebase:

| Branch    | App     | Android `applicationId`   |
|-----------|---------|---------------------------|
| `maxlive` | MaxLive | (that branch’s `APP_ID`)  |
| `omni`    | Omni    | `app.wavetechnologies`    |

## What users see

| Surface | Source |
|---------|--------|
| In-app name, logo, tagline | Backend dashboard → `/v1/config` (`BrandStore`) |
| Launcher label / icon | `sync-brand.ps1` from dashboard, then rebuild |
| Play Store package | `APP_ID` in `gradle.properties` / `brand.env` |

Kotlin sources stay under `package app.xani` on purpose (internal namespace). Do **not** rename packages when rebranding — change `APP_ID` only.

## Merge fixes without copying identity

```bash
git config merge.ours.driver true   # once per clone
git checkout omni
# fix bug, commit
git checkout maxlive
git merge omni
# gradle.properties / brand.env stay MaxLive (merge=ours)
```

**Never merge across brands:**

- `client-apps/android-client/gradle.properties`
- `client-apps/brand.env`
- Google OAuth client IDs, API keys, signing keystores, `.env` secrets

## Omni setup checklist

1. Branch `omni` — `APP_ID=app.wavetechnologies`
2. Create Google Cloud OAuth clients for `app.wavetechnologies` and `.debug`
3. Point `API_BASE_URL` at Omni’s identity API
4. Set dashboard branding (name, logo) — app reads it live
5. Run `sync-brand.ps1` before release builds for launcher name/icon

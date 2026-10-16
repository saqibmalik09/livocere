# Branches

| Branch     | Contains                                                         | Deployed where                          |
|------------|------------------------------------------------------------------|-----------------------------------------|
| `main`     | Everything: backend, dashboard, **app clients**                  | —                                       |
| `maxlive`  | Backend + dashboard (`admin-web`) **only** (no app clients)      | MaxLive / smilee.online                 |
| `zevolive` | Full clone of MaxLive stack: backend + admin-web + **Android/iOS/native** | Zevolive / omnilive.online (`139.59.72.116`) |
| `omni`     | Omni-brand app (`APP_ID=app.wavetechnologies`)                   | Omni                                    |

## `maxlive` never carries app client code

For security the servers that pull `maxlive` must not receive the Android /
iOS / native-core sources, brand or store identity, or release tooling. App
code for MaxLive development stays on `main`.

Guard hooks enforce this locally. Install once per clone:

```bash
git config core.hooksPath .githooks
```

- `pre-commit` / `pre-merge-commit` — refuse a commit on `maxlive` that adds or
  edits anything under `client-apps/` other than `client-apps/admin-web/`.
- `pre-push` — refuse to push a `maxlive` tip whose tree still contains app
  code, however it got there.

## `zevolive` is a full product branch

Created from `maxlive`, then given the full MaxLive app client tree (Android,
iOS, native-core, release bats) and rebranded for Zevolive:

| Surface | Value |
|---------|--------|
| DNS | `api` / `admin` / `db` / `sfu` / `turn` `.omnilive.online` → `139.59.72.116` |
| Package / bundle | `com.zevolivetech.android` (live Play listing) |
| API | `https://api.omnilive.online` |
| Server checklist | `infra/rtc/OMNILIVE.md` |
| Nginx (api+db) | `backend-services/dev/install-omnilive.sh` |

Do **not** merge `brand.env` / `gradle.properties` across brands.

## Moving a backend fix between branches

```bash
git checkout maxlive
git merge main -- backend-services client-apps/admin-web   # or cherry-pick the backend commit
```

If a merge drags `client-apps/android-client` onto `maxlive`, the hook stops it;
drop those paths before committing. Onto `zevolive`, app clients are expected.

## App brands (`main` / `maxlive` app vs `zevolive` vs `omni`)

Kotlin sources stay under `package app.xani` on purpose (internal namespace).
Do **not** rename packages when rebranding — change `APP_ID` only.

| Surface | Source |
|---------|--------|
| In-app name, logo, tagline | Backend dashboard → `/v1/config` (`BrandStore`) |
| Launcher label / icon | `sync-brand.ps1` from dashboard, then rebuild |
| Play Store package | `APP_ID` in `gradle.properties` / `brand.env` |

**Never merge across brands:**

- `client-apps/android-client/gradle.properties`
- `client-apps/brand.env`
- Google OAuth client IDs, API keys, signing keystores, `.env` secrets

(`.gitattributes` marks these `merge=ours`; run `git config merge.ours.driver true` once per clone.)

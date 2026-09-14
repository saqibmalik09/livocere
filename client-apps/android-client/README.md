# Xani Android client

Auth surface only: splash, onboarding, provider choice, sign up, log in, OTP. The
signed-in surfaces (feed, inbox, live, profile) are intentionally not implemented.

UI is derived from the Figma Make prototype in `app-ui/Prepare Figma prompts/`.
Tokens live in `client-apps/design-tokens.json`.

## App name

Never hardcoded. Resolved at build time from `APP_NAME`, falling back to a Gradle
property and then to `Xani`:

```powershell
$env:APP_NAME = "Xani"
```

It reaches the UI through `BuildConfig.APP_NAME` (via `AppConfig.appName`) and the
launcher label through a generated `@string/app_name`.

## Build

Open `client-apps/android-client` in Android Studio. Point the Gradle JDK at **21**
(Settings > Build, Execution, Deployment > Build Tools > Gradle). Gradle 8.9 and
AGP 8.7.x do not run on JDK 22+.

The Gradle wrapper is included. From this directory:

```powershell
$env:JAVA_HOME = "C:\path\to\jdk-21"
.\gradlew :app:assembleDebug
```

## Dependency policy

Deliberately minimal, to keep cold start fast and avoid libraries that churn or
break across releases:

- Compose `ui`, `ui-graphics`, `foundation`
- `activity-compose`, `core-ktx`

Explicitly **not** used, and why:

- **Material3** - the design is fully custom; buttons, fields and press feedback are
  built on `foundation`, so there is no theme to fight and no unused component code.
- **material-icons-extended** - tens of thousands of unused vectors. Icons here are
  Figma path data rendered by `ui/vector/VectorCanvas.kt`.
- **navigation-compose** - the auth flow is linear; one `rememberSaveable` route
  value survives rotation and process death with no graph to maintain.
- **Coil / Glide** - no remote images on the auth surface.
- **Accompanist** - insets and system bars are handled by `foundation` and `core-ktx`.

## Responsiveness

Dimensions are authored against the 390dp Figma frame and multiplied by
`LocalUiScale`, clamped to 0.82-1.18, so small phones stay legible and large screens
do not inflate. Content width is capped at 460dp and centred, so tablets and
unfolded foldables keep phone-like line lengths. Text uses `sp`, so the user's font
scale still applies on top.

## Performance notes

- Entrance animations and press feedback run on the graphics layer (alpha, scale,
  translation), so they animate in the draw phase without relayout or per-frame
  recomposition.
- The logo and all icons are geometry, so there is no drawable decode at startup.
- No blocking work, no `Thread.sleep`, no fake network delays.

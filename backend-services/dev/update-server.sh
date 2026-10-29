#!/usr/bin/env bash
# One-command update: identity API + face sidecar + admin console.
#
# On the droplet (Zevolive: branch zevolive, checkout ~/Xani):
#   cd ~/Xani && git pull --ff-only && sudo bash backend-services/dev/update-server.sh
#   # after first run you can also:
#   sudo xani-deploy
#   # thin alias of this script:
#   sudo bash backend-services/dev/deploy.sh
#
# What it does:
#   1. git pull          in the checkout (e.g. ~/Xani)
#   2. rsync             → /opt/xani/backend-services  (never touches .env;
#                        preserves face/venv + face/models)
#   3. face sidecar      pgvector apt + CREATE EXTENSION, FACE_* env,
#                        face/install.sh (venv, models, systemd xani-face)
#   4. migrate           pending SQL (goose; includes 00067 face)
#   5. build + restart   identity (xani-identity)
#   6. build admin-web   npm run build → dist/  (same-origin /v1)
#   7. reload nginx      (and pm2 xani-admin if that process exists)
#
# Postgres data, pgweb, certbot, MySQL, phpMyAdmin, Laravel are left alone.
# Existing /opt/xani/backend-services/dev/.env is NEVER overwritten.
# Face feature stays off until dashboard face.enabled is flipped.
# First-time admin TLS: sudo bash client-apps/admin-web/install-admin.sh

set -euo pipefail

APP_DIR="${APP_DIR:-/opt/xani/backend-services}"
# Repo root that contains identity/ (…/backend-services). Script lives in …/dev/.
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
# Git root is usually one level above backend-services (…/Xani).
GIT_ROOT="$(cd "$REPO_DIR/.." && pwd)"
ENV_FILE="$APP_DIR/dev/.env"
SERVICE="xani-identity"

need_root() {
  if [ "$(id -u)" -ne 0 ]; then
    echo "ERROR: run as root:  sudo bash $0" >&2
    exit 1
  fi
}

need_root

if [ ! -s "$ENV_FILE" ]; then
  echo "ERROR: ${ENV_FILE} is missing. Run deploy-server.sh once first." >&2
  exit 1
fi

export PATH="/usr/local/go/bin:/usr/local/bin:${PATH}"
command -v go >/dev/null 2>&1 || { echo "ERROR: go is not on PATH (/usr/local/go/bin)." >&2; exit 1; }

# ─── 1) pull latest code ─────────────────────────────────────────────────────
if [ -d "$GIT_ROOT/.git" ]; then
  echo "==> git pull  (${GIT_ROOT})"
  (
    cd "$GIT_ROOT"
    git fetch --prune origin
    BRANCH="$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)"
    if git show-ref --verify --quiet "refs/remotes/origin/${BRANCH}"; then
      git pull --ff-only origin "$BRANCH"
    elif git show-ref --verify --quiet refs/remotes/origin/main; then
      git pull --ff-only origin main
    else
      git pull --ff-only
    fi
    echo "    HEAD $(git rev-parse --short HEAD)  $(git log -1 --pretty=%s)"
  )
else
  echo "==> no .git at ${GIT_ROOT} — skipping pull (using local files)"
fi

# ─── 2) sync source into the live app dir ────────────────────────────────────
echo "==> syncing  ${REPO_DIR}  →  ${APP_DIR}"
if [ "$(readlink -f "$REPO_DIR")" != "$(readlink -f "$APP_DIR")" ]; then
  rsync -a --delete \
    --exclude 'dev/pgsql' \
    --exclude 'dev/pgdata' \
    --exclude 'dev/.env' \
    --exclude 'dev/.paseto_seed' \
    --exclude 'dev/*.zip' \
    --exclude 'dev/pgweb.exe' \
    --exclude 'identity-server' \
    --exclude 'identity-server.new' \
    --exclude 'face/venv' \
    --exclude 'face/models' \
    --exclude '.git' \
    "$REPO_DIR/" "$APP_DIR/"
else
  echo "    (already running from ${APP_DIR})"
fi

# ─── ensure common env keys exist (never overwrite existing values) ──────────
ensure_env() {
  local key="$1" value="$2"
  if grep -qE "^[[:space:]]*${key}=" "$ENV_FILE" 2>/dev/null; then
    return 0
  fi
  echo "==> adding missing ${key} to ${ENV_FILE}"
  printf '\n%s=%s\n' "$key" "$value" >> "$ENV_FILE"
}

# Force-set a key (used for the short-TTL absolute-session test knobs).
set_env() {
  local key="$1" value="$2" shown="$2"
  case "$key" in *SECRET*|*PASSWORD*|*SEED*) shown="********" ;; esac
  if grep -qE "^[[:space:]]*${key}=" "$ENV_FILE" 2>/dev/null; then
    echo "==> setting ${key}=${shown}"
    sed -i -E "s|^[[:space:]]*${key}=.*|${key}=${value}|" "$ENV_FILE"
  else
    echo "==> adding ${key}=${shown}"
    printf '\n%s=%s\n' "$key" "$value" >> "$ENV_FILE"
  fi
}

ensure_env "GOOGLE_CLIENT_IDS" \
  "478634587205-js6vd3832ag5sdtkndi9b9cjt2ad6feg.apps.googleusercontent.com,478634587205-kj50e24sv6buu7m66jhprl6ca73hk1ao.apps.googleusercontent.com"
# Session: 72-day sliding window. Every silent renew pushes the deadline forward
# from "now", so an app in active use never hits a login wall; the window only
# ends after 72 days of no use. 1728h = 72 × 24h.
set_env "AUTH_REFRESH_TTL" "1728h"
set_env "AUTH_REFRESH_SLIDE" "1"
# Access (bearer) token: 72h. Game pages and long broadcasts hold this token,
# and the old 10-minute default cut them off mid-session.
set_env "AUTH_ACCESS_TTL" "72h"

# ─── media: storage, public prefix, processing ───────────────────────────────
# MaxLive (smilee): DigitalOcean Spaces under the shared `xani/` prefix.
# Zevolive (zevolive.com): Spaces under the zevolive/ prefix — do not force
# MaxLive Spaces keys onto this brand.
MEDIA_ROOT="/var/lib/xani/media"
MEDIA_WORK="/var/lib/xani/media-work"
NGINX_SITE="/etc/nginx/sites-available/xani-identity"
API_DOMAIN="$(grep -m1 -oE 'server_name[[:space:]]+[^; ]+' "$NGINX_SITE" 2>/dev/null | awk '{print $2}' || true)"

DEPLOY_BRANCH="$(git -C "$GIT_ROOT" rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)"
case "$DEPLOY_BRANCH" in
  zevolive)
    DEFAULT_TURN_HOST="turn.zevolive.com"
    DEFAULT_SFU_HOST="sfu.zevolive.com"
    # Public share / App Links host (overridable later from dashboard Branding).
    set_env "APP_WEB_URL" "https://zevolive.com"
    # Zevolive Spaces: bucket wavetechnologies (sgp1), prefix zevolive/
    # Origin: https://wavetechnologies.sgp1.digitaloceanspaces.com
    SPACES_REGION="sgp1"
    SPACES_BUCKET="wavetechnologies"
    SPACES_FOLDER="zevolive"
    set_env "MEDIA_STORE" "s3"
    set_env "MEDIA_S3_ENDPOINT" "https://${SPACES_REGION}.digitaloceanspaces.com"
    set_env "MEDIA_S3_REGION" "$SPACES_REGION"
    set_env "MEDIA_S3_BUCKET" "$SPACES_BUCKET"
    set_env "MEDIA_S3_PREFIX" "$SPACES_FOLDER"
    set_env "MEDIA_S3_PATH_STYLE" "0"
    set_env "MEDIA_S3_ACCESS_KEY" "DO00U64NEP7YLFCLMK8Q"
    set_env "MEDIA_S3_SECRET_KEY" "psQc1mb4R/16HHVqRm7w4nt16wSk+3cEh90+FT57o74"
    # Prefer Spaces CDN; fall back to origin if CDN is not enabled on the Space.
    set_env "MEDIA_PUBLIC_BASE" "https://${SPACES_BUCKET}.${SPACES_REGION}.cdn.digitaloceanspaces.com/${SPACES_FOLDER}"
    ensure_env "MEDIA_FS_ROOT" "$MEDIA_ROOT"
    ensure_env "MEDIA_WORK_DIR" "$MEDIA_WORK"
    ensure_env "MEDIA_WORKERS" "1"
    ;;
  *)
    DEFAULT_TURN_HOST="turn.smilee.online"
    DEFAULT_SFU_HOST="sfu.smilee.online"
    # Objects live in DigitalOcean Spaces (S3 API, SigV4 — no AWS SDK, no AWS).
    # Forced (set_env) so an already-provisioned MaxLive server flips to Spaces.
    SPACES_REGION="sfo3"
    SPACES_BUCKET="pikachulive"
    SPACES_FOLDER="xani"
    set_env "MEDIA_STORE" "s3"
    set_env "MEDIA_S3_ENDPOINT" "https://${SPACES_REGION}.digitaloceanspaces.com"
    set_env "MEDIA_S3_REGION" "$SPACES_REGION"
    set_env "MEDIA_S3_BUCKET" "$SPACES_BUCKET"
    set_env "MEDIA_S3_PREFIX" "$SPACES_FOLDER"
    set_env "MEDIA_S3_PATH_STYLE" "0"
    set_env "MEDIA_S3_ACCESS_KEY" "DO00263GUA9Y9QB7EQ8D"
    set_env "MEDIA_S3_SECRET_KEY" "m3K50z7cghG7dq+ZqD0Gma160VCxQrrf0tTddHQZuYg"
    set_env "MEDIA_PUBLIC_BASE" "https://${SPACES_BUCKET}.${SPACES_REGION}.cdn.digitaloceanspaces.com/${SPACES_FOLDER}"
    ensure_env "MEDIA_FS_ROOT" "$MEDIA_ROOT"
    ensure_env "MEDIA_WORK_DIR" "$MEDIA_WORK"
    ensure_env "MEDIA_WORKERS" "1"
    ;;
esac
# Ceilings the app reads from /v1/config, so raising them here raises them in the
# client on its next launch. set_env, not ensure_env: an earlier deploy already
# wrote the old numbers into the env file.
set_env "MEDIA_MAX_VIDEO_SECONDS" "60"
set_env "MEDIA_MAX_VIDEO_MB" "500"
set_env "MEDIA_MAX_IMAGE_MB" "500"

# ─── RTC: TURN + SFU (secrets come from /opt/xani/rtc/.env) ──────────────────
# Run infra/rtc/deploy.sh first so that file exists. We copy the shared secrets
# into identity's env; never invent new ones here or TURN verification breaks.
RTC_ENV="/opt/xani/rtc/.env"
if [ -s "$RTC_ENV" ]; then
  echo "==> wiring RTC from ${RTC_ENV} (branch=${DEPLOY_BRANCH})"
  # shellcheck disable=SC1090
  set -a; . "$RTC_ENV"; set +a
  # Domain migration: if the RTC env still holds a retired hostname
  # (omnilive.online), fall through to this branch's defaults so a plain
  # update-server.sh picks up zevolive.com without a hand edit.
  case "${RTC_TURN_HOST:-}" in *omnilive.online*) RTC_TURN_HOST="$DEFAULT_TURN_HOST" ;; esac
  case "${RTC_SFU_HOST:-}" in *omnilive.online*) RTC_SFU_HOST="$DEFAULT_SFU_HOST" ;; esac
  set_env "RTC_TURN_HOST" "${RTC_TURN_HOST:-$DEFAULT_TURN_HOST}"
  set_env "RTC_TURN_SECRET" "${RTC_TURN_SECRET}"
  set_env "RTC_TURN_TLS_PORT" "5349"
  set_env "RTC_SFU_URL" "wss://${RTC_SFU_HOST:-$DEFAULT_SFU_HOST}"
  # Prefer the host from the RTC env file; fall back to the branch hostname.
  set_env "RTC_SFU_KEY" "${RTC_SFU_KEY}"
  set_env "RTC_SFU_SECRET" "${RTC_SFU_SECRET}"
  set_env "RTC_STUN_URLS" "stun:stun.l.google.com:19302,stun:${RTC_TURN_HOST:-$DEFAULT_TURN_HOST}:3478"
  # HLS origin path once egress is enabled; empty is fine until then.
  ensure_env "RTC_LIVE_HLS_BASE" "https://${RTC_SFU_HOST:-$DEFAULT_SFU_HOST}/live"
  ensure_env "RTC_LIVE_SFU_SEATS" "500"
  ensure_env "RTC_RING_TIMEOUT_SEC" "60"
  ensure_env "RTC_RECONNECT_GRACE_SEC" "150"
else
  echo "WARN: ${RTC_ENV} missing — run: sudo bash ${GIT_ROOT}/infra/rtc/deploy.sh" >&2
  echo "      identity will start but group/live and NAT'd 1:1 calls need TURN/SFU." >&2
fi

# ─── FCM: incoming-call push when the app is backgrounded / closed ───────────
# Preferred: store the Firebase service-account JSON in app_settings via
#   PUT /v1/admin/settings/push/fcm  (admin.manage_settings)
# Optional bootstrap: a file on disk if the DB row is still null.
FCM_CREDS="${FCM_CREDENTIALS_FILE:-/opt/xani/secrets/firebase-fcm.json}"
if [ -s "$FCM_CREDS" ]; then
  chmod 600 "$FCM_CREDS"
  chown xani:xani "$FCM_CREDS" 2>/dev/null || true
  set_env "FCM_CREDENTIALS_FILE" "$FCM_CREDS"
  ensure_env "FCM_PROJECT_ID" ""
  echo "==> FCM file bootstrap present (${FCM_CREDS}); DB app_settings still preferred"
else
  ensure_env "FCM_CREDENTIALS_FILE" ""
  echo "==> FCM: no file bootstrap (fine when app_settings.push.fcm_credentials is set)"
fi

mkdir -p "$MEDIA_ROOT" "$MEDIA_WORK"
chown -R xani:xani "$MEDIA_ROOT" "$MEDIA_WORK"
chmod 755 "$MEDIA_ROOT"

# ffmpeg + ffprobe do the encode ladder, posters and image sizes.
if ! command -v ffmpeg >/dev/null 2>&1 || ! command -v ffprobe >/dev/null 2>&1; then
  echo "==> installing ffmpeg (apt)"
  DEBIAN_FRONTEND=noninteractive apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ffmpeg
fi
echo "    $(ffmpeg -version 2>/dev/null | head -n1 || echo 'ffmpeg: NOT INSTALLED — uploads will queue until it is')"

ensure_env "FACE_SVC_URL" "http://127.0.0.1:7810"
ensure_env "FACE_WORKERS" "3"

set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

# ─── nginx: upload part size + /media static, added once via include ─────────
# Adds one `include` line after each `client_max_body_size 1m;` in the API
# site. Nothing else in the file is touched; a failed nginx -t restores the
# backup and leaves the running config as it was.
MEDIA_SNIPPET="$APP_DIR/dev/nginx-xani-media.conf"
# Backups live outside sites-available so the next deploy never greps them
# (writing "${site}.bak.$ts" next to the live file caused an exponential pile
# of nested xani-identity.bak.*.bak.* files that each deploy re-processed).
NGINX_BAK_DIR="/var/backups/xani-nginx"

# certbot does not edit the file we ship: it writes its own 443 server block,
# often in a separate file, copied from the port-80 block as it looked back then.
# A 443 block without these rules answers an upload part with a 413 or 504 HTML
# page — which a client can only report as "the server sent something
# unexpected" — and its own `return 301` sends the app to a redirect it will not
# follow. So find every live file that proxies to identity and normalise all of
# them, every deploy, instead of patching one file once.
nginx_media_sites() {
  # Skip *.bak.* — those are snapshots, not live vhosts. Including them made
  # every deploy back up the backups and print thousands of "==> nginx:" lines.
  grep -rlF 'xani_identity_8081' /etc/nginx/sites-available /etc/nginx/sites-enabled \
    /etc/nginx/conf.d 2>/dev/null \
    | grep -vE '\.bak(\.|$)' \
    | sort -u || true
}

# One-shot cleanup of the nested bak pile left by older deploys. Live configs
# are never named *.bak.*; nginx only loads sites-enabled links, so removing
# these files cannot take the API offline.
prune_nginx_site_baks() {
  local n=0
  local f
  while IFS= read -r f; do
    [ -n "$f" ] || continue
    rm -f -- "$f"
    n=$((n + 1))
  done < <(
    find /etc/nginx/sites-available /etc/nginx/sites-enabled /etc/nginx/conf.d \
      -type f \( -name '*.bak.*' -o -name '*.bak' \) 2>/dev/null || true
  )
  if [ "$n" -gt 0 ]; then
    echo "==> nginx: removed ${n} stale site backup(s) from sites-available/enabled"
  fi
}

normalise_site() {
  site="$1"
  [ -f "$site" ] || return 0
  # Never treat a backup as a live site (belt-and-suspenders with the grep filter).
  case "$site" in *.bak|*.bak.*) return 0 ;; esac
  # grep -c prints 0 and exits 1 when nothing matches; keep the count, drop the exit.
  blocks="$(grep -cE '^[[:space:]]*server[[:space:]]*\{' "$site" || true)"
  [ "${blocks:-0}" -gt 0 ] || return 0
  includes="$(grep -cF 'nginx-xani-media.conf' "$site" || true)"
  limits="$(grep -cE '^[[:space:]]*client_max_body_size' "$site" || true)"
  if [ "$includes" = "$blocks" ] && [ "$limits" = "$blocks" ] &&
     ! grep -qE '^[[:space:]]*client_max_body_size[[:space:]]+(1m|17m);' "$site"; then
    return 0
  fi
  echo "==> nginx: ${site}  (${blocks} server blocks, ${includes} media includes)"
  mkdir -p "$NGINX_BAK_DIR"
  bak="${NGINX_BAK_DIR}/$(basename "$site").bak.$(date +%s)"
  cp -a "$site" "$bak"
  sed -i -E "\|include[[:space:]]+.*nginx-xani-media\.conf;|d" "$site"
  # A part is at most 16 MiB; JSON bodies stay bounded inside the service itself.
  sed -i -E "s|^([[:space:]]*)client_max_body_size[[:space:]]+[^;]+;|\1client_max_body_size ${PART_LIMIT};|" "$site"
  # Blocks that never had a limit line get both, right after server_name.
  if [ "$(grep -cE '^[[:space:]]*client_max_body_size' "$site" || true)" != "$blocks" ]; then
    sed -i -E "\|^[[:space:]]*client_max_body_size|d" "$site"
    sed -i -E "s|^([[:space:]]*)server_name[[:space:]]+([^;]+);|\1server_name \2;\n\1client_max_body_size ${PART_LIMIT};|" "$site"
  fi
  sed -i -E "s|^([[:space:]]*)client_max_body_size ${PART_LIMIT};|\1client_max_body_size ${PART_LIMIT};\n\1include ${MEDIA_SNIPPET};|" "$site"
  if nginx -t >/dev/null 2>&1; then
    echo "    ok  $(grep -cF 'nginx-xani-media.conf' "$site" || true) includes"
  else
    echo "WARN: nginx -t failed for ${site}; restoring backup. Upload parts may 413." >&2
    cp -a "$bak" "$site"
    nginx -t >&2 || true
  fi
}

PART_LIMIT="17m"
prune_nginx_site_baks
for site in $(nginx_media_sites); do
  normalise_site "$site"
done
if nginx -t >/dev/null 2>&1; then
  systemctl reload nginx
  echo "    nginx reloaded"
else
  echo "WARN: nginx config is invalid; not reloading." >&2
fi

# ─── 3) pgvector + face sidecar (must run before migrate 00067) ──────────────
# "extension vector is not available" = OS package missing. Ubuntu 24.04:
# postgresql-16-pgvector. Only the postgres OS user can CREATE EXTENSION on
# noble (not trusted for the app role); migration IF NOT EXISTS then no-ops.
PG_PORT="${PG_PORT:-5432}"
DB_NAME="${DB_NAME:-xani}"
echo "==> pgvector"
if ! dpkg -s postgresql-16-pgvector >/dev/null 2>&1; then
  echo "    installing postgresql-16-pgvector"
  DEBIAN_FRONTEND=noninteractive apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq postgresql-16-pgvector \
    || { echo "ERROR: apt install postgresql-16-pgvector failed. Enable universe:  sudo add-apt-repository universe && apt-get update" >&2; exit 1; }
fi
if ! sudo -u postgres psql -p "$PG_PORT" -d "$DB_NAME" -tAc "SELECT 1 FROM pg_available_extensions WHERE name='vector'" 2>/dev/null | grep -q 1; then
  echo "ERROR: package installed but extension 'vector' is not available to Postgres. Check: dpkg -L postgresql-16-pgvector" >&2
  exit 1
fi
sudo -u postgres psql -p "$PG_PORT" -d "$DB_NAME" -c "CREATE EXTENSION IF NOT EXISTS vector;"
echo "    vector extension ready on ${DB_NAME}"

# Zevolive domain move: force public website URL off any leftover omnilive host
# so /privacy, share links and App Links stop pointing at admin.omnilive.online.
if [ "${DEPLOY_BRANCH}" = "zevolive" ]; then
  echo "==> branding web_url → https://zevolive.com"
  sudo -u postgres psql -p "$PG_PORT" -d "$DB_NAME" -v ON_ERROR_STOP=1 -c \
    "INSERT INTO app_settings (key, value, updated_at)
     VALUES ('app.web_url', '\"https://zevolive.com\"'::jsonb, now())
     ON CONFLICT (key) DO UPDATE
     SET value = EXCLUDED.value, updated_at = now();" \
    || echo "WARN: could not upsert app.web_url (table missing?)" >&2
fi

FACE_INSTALL="${APP_DIR}/face/install.sh"
SKIP_FACE="${SKIP_FACE:-0}"
if [ "$SKIP_FACE" = "1" ]; then
  echo "==> face sidecar skipped (SKIP_FACE=1)"
elif [ ! -f "$FACE_INSTALL" ]; then
  echo "WARN: ${FACE_INSTALL} missing — face verify will stay pending until install." >&2
else
  echo "==> face sidecar (install.sh)"
  FACE_DIR="${APP_DIR}/face" bash "$FACE_INSTALL"
  if curl -fsS --max-time 5 "http://127.0.0.1:7810/healthz" >/dev/null 2>&1; then
    echo "    xani-face healthy"
  else
    echo "WARN: xani-face healthz failed — identity will fail-closed (pending review)." >&2
    journalctl -u xani-face -n 30 --no-pager >&2 || true
  fi
fi

# ─── 4) migrations ───────────────────────────────────────────────────────────
echo "==> migrate"
(cd "$APP_DIR/identity" && go run ./cmd/identity migrate)

# ─── 5) build (atomic) ───────────────────────────────────────────────────────
echo "==> build"
(cd "$APP_DIR/identity" && go build -o "$APP_DIR/identity-server.new" ./cmd/identity)
mv -f "$APP_DIR/identity-server.new" "$APP_DIR/identity-server"
chmod 755 "$APP_DIR/identity-server"
chown -R xani:xani "$APP_DIR"

# ─── install one-word command ────────────────────────────────────────────────
# The wrapper must run the script from the git checkout, not from APP_DIR:
# from APP_DIR there is no .git above it, the pull is skipped, and every
# "deploy" rebuilds the same stale source (migrations stuck, new fields 400).
INSTALL_BIN="/usr/local/bin/xani-deploy"
if [ -d "$GIT_ROOT/.git" ]; then
  DEPLOY_SCRIPT="${REPO_DIR}/dev/update-server.sh"
else
  DEPLOY_SCRIPT="${APP_DIR}/dev/update-server.sh"
fi
cat > "$INSTALL_BIN" <<EOF
#!/usr/bin/env bash
exec bash "${DEPLOY_SCRIPT}" "\$@"
EOF
chmod 755 "$INSTALL_BIN"

# ─── 6) restart + health ─────────────────────────────────────────────────────
echo "==> restart ${SERVICE}"
systemctl daemon-reload
systemctl restart "$SERVICE"

ADDR="${IDENTITY_ADDR:-0.0.0.0:8081}"
PORT="${ADDR##*:}"
IDENTITY_OK=0
for _ in $(seq 1 30); do
  if curl -fsS --max-time 2 "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    IDENTITY_OK=1
    echo
    echo "OK  healthz"
    echo "    config  $(curl -fsS "http://127.0.0.1:${PORT}/v1/config")"
    # Push a real 8 MiB part through nginx over TLS — the exact path and scheme
    # the app uses. Unauthenticated, so the service must answer 401 as JSON.
    # Anything else means the app never reaches the handler: 413 = a block still
    # caps the body, 301 = a block redirects (clients do not follow a redirect on
    # a request with a body), 502/504 = nginx gave up. Each of those arrives at
    # the client as an HTML page it cannot parse.
    if [ -f "$NGINX_SITE" ]; then
      PROBE_HOST="$(grep -m1 -E '^[[:space:]]*server_name' "$NGINX_SITE" | awk '{print $2}' | tr -d ';')"
      PROBE_BODY="$(mktemp)"
      head -c 8388608 /dev/zero >"$PROBE_BODY"
      for scheme in https http; do
        port=443; [ "$scheme" = http ] && port=80
        code="$(curl -sk -o /dev/null -w '%{http_code}' --max-time 30 \
          --resolve "${PROBE_HOST}:${port}:127.0.0.1" \
          -X PUT -H 'Content-Type: application/octet-stream' \
          --data-binary "@${PROBE_BODY}" \
          "${scheme}://${PROBE_HOST}/v1/media/uploads/1/parts/0" 2>/dev/null || echo 000)"
        case "$code" in
          401) echo "    uploads  ${scheme}: 8 MiB part reached the service (401 as expected)" ;;
          301|302|307|308)
            if [ "$scheme" = http ]; then
              echo "    uploads  http: HTTP ${code} → TLS (normal; the app uses https)"
            else
              echo "    uploads  https: WARN HTTP ${code} — this block redirects uploads." >&2
            fi
            ;;
          413) echo "    uploads  ${scheme}: WARN HTTP 413 — this block still caps client_max_body_size." >&2 ;;
          *) echo "    uploads  ${scheme}: WARN HTTP ${code}, expected 401." >&2 ;;
        esac
      done
      rm -f "$PROBE_BODY"
    fi
    break
  fi
  sleep 1
done

if [ "$IDENTITY_OK" != "1" ]; then
  echo "ERROR: ${SERVICE} did not become healthy. Recent log:" >&2
  journalctl -u "$SERVICE" -n 50 --no-pager >&2
  exit 1
fi

# ─── 7) admin-web: build + reload ────────────────────────────────────────────
# Static SPA under client-apps/admin-web/dist. Nginx already serves it when
# install-admin.sh ran once; we only rebuild and reload (skip certbot).
ADMIN_WEB="${GIT_ROOT}/client-apps/admin-web"
SKIP_ADMIN_WEB="${SKIP_ADMIN_WEB:-0}"
if [ "$SKIP_ADMIN_WEB" = "1" ]; then
  echo "==> admin-web skipped (SKIP_ADMIN_WEB=1)"
elif [ ! -d "$ADMIN_WEB" ]; then
  echo "==> admin-web: no checkout at ${ADMIN_WEB} — skip"
elif ! command -v npm >/dev/null 2>&1; then
  echo "WARN: npm not found — skip admin-web build. Install Node or run install-admin.sh later." >&2
else
  echo "==> build admin-web"
  (
    cd "$ADMIN_WEB"
    # Empty VITE_API_BASE_URL → browser calls same-origin /v1 (nginx → :8081).
    VITE_API_BASE_URL= VITE_APP_NAME="${VITE_APP_NAME:-Xani}" npm run build
  )
  if [ ! -f "$ADMIN_WEB/dist/index.html" ]; then
    echo "ERROR: admin-web build missing dist/index.html" >&2
    exit 1
  fi
  if [ -f /etc/nginx/sites-enabled/xani-admin ] || [ -L /etc/nginx/sites-enabled/xani-admin ]; then
    echo "==> reload nginx (admin-web)"
    if nginx -t; then
      systemctl reload nginx
      echo "    nginx reloaded (admin console)"
    else
      echo "WARN: nginx -t failed; admin dist updated but nginx not reloaded." >&2
    fi
  else
    echo "    admin dist ready; nginx site not installed yet."
    echo "    First time: sudo bash ${ADMIN_WEB}/install-admin.sh"
  fi
  if command -v pm2 >/dev/null 2>&1 && pm2 describe xani-admin >/dev/null 2>&1; then
    echo "==> pm2 restart xani-admin"
    pm2 restart xani-admin
  fi
fi

echo
echo "OK  identity + face + admin-web"
echo "Face stays off until dashboard Settings → Face verification → face.enabled."
echo "Next time:  cd ~/Xani && git pull --ff-only && sudo bash backend-services/dev/update-server.sh"
echo "       or:  sudo xani-deploy"
echo "       or:  sudo bash backend-services/dev/deploy.sh"
exit 0

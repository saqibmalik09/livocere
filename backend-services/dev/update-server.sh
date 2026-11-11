#!/usr/bin/env bash
# One-command update: identity API + admin console.
#
# On the droplet:
#   cd ~/Xani && git pull --ff-only && sudo bash backend-services/dev/update-server.sh
#   # after first run you can also:
#   sudo xani-deploy
#
# What it does:
#   1. git pull          in the checkout (e.g. ~/Xani)
#   2. rsync             → /opt/xani/backend-services  (never touches .env)
#   3. migrate           pending SQL (goose)
#   4. build + restart   xani-face (if installed) then identity (xani-identity)
#   5. build admin-web   npm run build → dist/  (same-origin /v1)
#   6. reload nginx      (and pm2 xani-admin if that process exists)
#
# Postgres, pgweb, certbot, MySQL, phpMyAdmin, Laravel are left alone.
# Existing /opt/xani/backend-services/dev/.env is NEVER overwritten.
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
# face/venv + face/models are created by face/install.sh (~150MB ONNX + pip).
# They are NOT in git. Without these excludes, --delete wipes them every
# deploy → xani-face crash-loops ("activating") → every verify returns busy.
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
# Zevolive objects live in DigitalOcean Spaces (S3 API, SigV4). The bucket is
# shared with other brands, so Zevolive sits under the `zevolive/` folder.
# The driver prepends that prefix; MEDIA_PUBLIC_BASE ends with it. DB rows
# keep relative keys (bn/…/banner.png). The app asks /v1/config for
# media_base_url and concatenates: {MEDIA_PUBLIC_BASE}/{image_key}.
# Never point this droplet at pikachulive/xani (Maxlive).
#
# Wavetechnologies Spaces (sgp1 / zevolive/). Do not use pikachulive keys —
# those 403 Put on this bucket and the dashboard shows "File storage is unavailable."
MEDIA_ROOT="/var/lib/xani/media"
MEDIA_WORK="/var/lib/xani/media-work"
NGINX_SITE="/etc/nginx/sites-available/xani-identity"
API_DOMAIN="$(grep -m1 -oE 'server_name[[:space:]]+[^; ]+' "$NGINX_SITE" 2>/dev/null | awk '{print $2}' || true)"
SPACES_REGION="sgp1"
SPACES_BUCKET="wavetechnologies"
SPACES_FOLDER="zevolive"
set_env "MEDIA_STORE" "s3"
set_env "MEDIA_S3_ENDPOINT" "https://${SPACES_REGION}.digitaloceanspaces.com"
set_env "MEDIA_S3_REGION" "$SPACES_REGION"
set_env "MEDIA_S3_BUCKET" "$SPACES_BUCKET"
set_env "MEDIA_S3_PREFIX" "$SPACES_FOLDER"
set_env "MEDIA_S3_PATH_STYLE" "0"
set_env "MEDIA_S3_ACCESS_KEY" "DO00DEF4DCPNZ62L6W7V"
set_env "MEDIA_S3_SECRET_KEY" "RVEAOW+0ClSHWkhrXDZy620xcmeUZU0RvfrKsijt8DM"
set_env "MEDIA_PUBLIC_BASE" "https://${SPACES_BUCKET}.${SPACES_REGION}.cdn.digitaloceanspaces.com/${SPACES_FOLDER}"
# Local disk stays configured as the fallback target and for scratch.
ensure_env "MEDIA_FS_ROOT" "$MEDIA_ROOT"
ensure_env "MEDIA_WORK_DIR" "$MEDIA_WORK"
ensure_env "MEDIA_WORKERS" "1"
# Ceilings the app reads from /v1/config, so raising them here raises them in the
# client on its next launch. set_env, not ensure_env: an earlier deploy already
# wrote the old numbers into the env file.
set_env "MEDIA_MAX_VIDEO_SECONDS" "600"
set_env "MEDIA_MAX_VIDEO_MB" "500"
set_env "MEDIA_MAX_IMAGE_MB" "500"

# Local xani-face sidecar (backend-services/face). Empty = Go default :7810.
ensure_env "FACE_SVC_URL" "http://127.0.0.1:7810"

# ─── RTC: TURN + SFU (secrets come from /opt/xani/rtc/.env) ──────────────────
# Run infra/rtc/deploy.sh first so that file exists. We copy the shared secrets
# into identity's env; never invent new ones here or TURN verification breaks.
RTC_ENV="/opt/xani/rtc/.env"
if [ -s "$RTC_ENV" ]; then
  echo "==> wiring RTC from ${RTC_ENV}"
  # shellcheck disable=SC1090
  set -a; . "$RTC_ENV"; set +a
  set_env "RTC_TURN_HOST" "${RTC_TURN_HOST:-turn.smilee.online}"
  set_env "RTC_TURN_SECRET" "${RTC_TURN_SECRET}"
  set_env "RTC_TURN_TLS_PORT" "5349"
  set_env "RTC_SFU_URL" "wss://${RTC_SFU_HOST:-sfu.smilee.online}"
  # Prefer the host from the RTC env file; fall back to the smilee hostname.
  set_env "RTC_SFU_KEY" "${RTC_SFU_KEY}"
  set_env "RTC_SFU_SECRET" "${RTC_SFU_SECRET}"
  set_env "RTC_STUN_URLS" "stun:stun.l.google.com:19302,stun:${RTC_TURN_HOST:-turn.smilee.online}:3478"
  # HLS origin path once egress is enabled; empty is fine until then.
  ensure_env "RTC_LIVE_HLS_BASE" "https://sfu.smilee.online/live"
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

# ─── 3) migrations ───────────────────────────────────────────────────────────
echo "==> migrate"
(cd "$APP_DIR/identity" && go run ./cmd/identity migrate)

# Dump restore as postgres leaves schema gifting owned by postgres. Identity
# logs in as the app role, which deploy-server.sh only granted on public —
# GET /v1/gifts/catalog still works, send returns gift_unavailable.
_gift_url="${IDENTITY_DB_URL:-}"
_gift_user="${_gift_url#postgres://}"; _gift_user="${_gift_user%%:*}"
_gift_db="${_gift_url##*/}"; _gift_db="${_gift_db%%\?*}"
_gift_port="$(printf '%s' "$_gift_url" | sed -n 's/.*:\([0-9][0-9]*\)\/.*/\1/p')"
_gift_port="${_gift_port:-5432}"
if [ -n "$_gift_user" ] && [ -n "$_gift_db" ]; then
  echo "==> grant schema gifting to ${_gift_user}"
  sudo -u postgres psql -p "$_gift_port" -d "$_gift_db" <<SQL
DO \$\$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'gifting') THEN
    EXECUTE format('GRANT ALL ON SCHEMA gifting TO %I', '${_gift_user}');
    EXECUTE format('ALTER SCHEMA gifting OWNER TO %I', '${_gift_user}');
    EXECUTE format('GRANT ALL ON ALL TABLES IN SCHEMA gifting TO %I', '${_gift_user}');
    EXECUTE format('GRANT ALL ON ALL SEQUENCES IN SCHEMA gifting TO %I', '${_gift_user}');
    EXECUTE format('GRANT ALL ON ALL FUNCTIONS IN SCHEMA gifting TO %I', '${_gift_user}');
  END IF;
END
\$\$;
SQL
fi

# ─── 4) build (atomic) ───────────────────────────────────────────────────────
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

# ─── 5) restart + health ─────────────────────────────────────────────────────
# Face sidecar first: identity workers call it with a 20s timeout. If xani-face
# is down after a deploy, the 512-slot queue fills and every capture returns
# face_busy ("Verification is busy…") with nothing useful in the identity log.
# Restarting clears that backlog; healthz below fails the deploy if it stays dead.
FACE_SERVICE="xani-face"
FACE_PORT="${FACE_PORT:-7810}"
SKIP_FACE="${SKIP_FACE:-0}"
if [ "$SKIP_FACE" = "1" ]; then
  echo "==> ${FACE_SERVICE} skipped (SKIP_FACE=1)"
elif systemctl list-unit-files "${FACE_SERVICE}.service" >/dev/null 2>&1 \
  && systemctl cat "${FACE_SERVICE}.service" >/dev/null 2>&1; then
  echo "==> restart ${FACE_SERVICE}"
  systemctl restart "$FACE_SERVICE" || true
  FACE_OK=0
  for _ in $(seq 1 30); do
    if curl -fsS --max-time 2 "http://127.0.0.1:${FACE_PORT}/healthz" >/dev/null 2>&1; then
      FACE_OK=1
      echo "OK  ${FACE_SERVICE} healthz"
      break
    fi
    sleep 1
  done
  if [ "$FACE_OK" != "1" ]; then
    FACE_INSTALL="${APP_DIR}/face/install.sh"
    if [ ! -x "$FACE_INSTALL" ] && [ -f "$FACE_INSTALL" ]; then
      chmod +x "$FACE_INSTALL" || true
    fi
    if [ -f "$FACE_INSTALL" ]; then
      echo "==> ${FACE_SERVICE} unhealthy — re-running face/install.sh (models/venv may have been wiped)" >&2
      journalctl -u "$FACE_SERVICE" -n 40 --no-pager >&2 || true
      bash "$FACE_INSTALL" || true
      systemctl restart "$FACE_SERVICE" || true
      FACE_OK=0
      for _ in $(seq 1 45); do
        if curl -fsS --max-time 2 "http://127.0.0.1:${FACE_PORT}/healthz" >/dev/null 2>&1; then
          FACE_OK=1
          echo "OK  ${FACE_SERVICE} healthz (after reinstall)"
          break
        fi
        sleep 1
      done
    fi
    if [ "$FACE_OK" != "1" ]; then
      echo "WARN: ${FACE_SERVICE} not healthy on :${FACE_PORT} — face verify will show busy until it is." >&2
      journalctl -u "$FACE_SERVICE" -n 40 --no-pager >&2 || true
    fi
  fi
else
  echo "==> ${FACE_SERVICE}: unit not installed — skip (run backend-services/face/install.sh once)"
fi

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

# ─── 6) admin-web: build + reload ────────────────────────────────────────────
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
    if [ ! -d node_modules ]; then
      echo "    npm install (first time on this checkout)"
      npm install
    fi
    # Empty VITE_API_BASE_URL → browser calls same-origin /v1 (nginx → :8081).
    VITE_API_BASE_URL= VITE_APP_NAME="${VITE_APP_NAME:-Xani}" npm run build
  )
  if [ ! -f "$ADMIN_WEB/dist/index.html" ]; then
    echo "ERROR: admin-web build missing dist/index.html" >&2
    exit 1
  fi
  # www-data cannot read /root/Xani/.../dist — publish to the nginx docroot.
  WWW_ROOT="${WWW_ROOT:-/var/www/xani-admin}"
  echo "==> publish admin-web → ${WWW_ROOT}"
  mkdir -p "$WWW_ROOT"
  rsync -a --delete "$ADMIN_WEB/dist/" "$WWW_ROOT/"
  chown -R www-data:www-data "$WWW_ROOT"
  chmod -R a+rX "$WWW_ROOT"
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
echo "OK  identity + admin-web"
echo "Next time:  cd ~/Xani && git pull --ff-only && sudo bash backend-services/dev/update-server.sh"
echo "       or:  sudo xani-deploy"
exit 0

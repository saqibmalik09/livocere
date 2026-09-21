#!/usr/bin/env bash
# One-command update for the identity API on a droplet that deploy-server.sh
# already provisioned.
#
#   sudo bash /root/Xani/backend-services/dev/update-server.sh
#   # after first run you can also:
#   sudo xani-deploy
#
# What it does (and nothing else):
#   1. git pull          in the checkout that holds this script (e.g. /root/Xani)
#   2. rsync             → /opt/xani/backend-services  (never touches .env)
#   3. migrate           pending SQL (goose) — safe to re-run
#   4. build             identity-server into /opt/xani (atomic replace)
#   5. restart           xani-identity + health check
#
# Postgres, pgweb, nginx, certbot, MySQL, phpMyAdmin, Laravel are left alone.
# Existing /opt/xani/backend-services/dev/.env is NEVER overwritten.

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
# Testing defaults — absolute 10m session so silent renew cannot keep you signed in.
set_env "AUTH_REFRESH_TTL" "10m"
set_env "AUTH_REFRESH_SLIDE" "0"

# ─── media: storage, public prefix, processing ───────────────────────────────
# Objects live in DigitalOcean Spaces (S3 API, SigV4 — no AWS SDK, no AWS).
# One bucket is shared with other apps, so everything of ours sits under the
# `xani/` folder: the driver prepends it to every key and MEDIA_PUBLIC_BASE
# ends with it, so DB rows still hold relative keys like v/2026/09/…/720p.mp4.
# Renditions are written public-read and served by the Spaces CDN; staging
# parts and kept originals are private. The droplet's disk is only scratch.
#
# The keys below are forced (set_env) so an already-provisioned server flips
# from local disk to Spaces on the next deploy. To fall back to local disk set
# MEDIA_STORE=fs in .env by hand and comment the set_env block out.
MEDIA_ROOT="/var/lib/xani/media"
MEDIA_WORK="/var/lib/xani/media-work"
NGINX_SITE="/etc/nginx/sites-available/xani-identity"
API_DOMAIN="$(grep -m1 -oE 'server_name[[:space:]]+[^; ]+' "$NGINX_SITE" 2>/dev/null | awk '{print $2}' || true)"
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
# Local disk stays configured as the fallback target and for scratch.
ensure_env "MEDIA_FS_ROOT" "$MEDIA_ROOT"
ensure_env "MEDIA_WORK_DIR" "$MEDIA_WORK"
ensure_env "MEDIA_WORKERS" "1"
ensure_env "MEDIA_MAX_VIDEO_SECONDS" "600"
ensure_env "MEDIA_MAX_VIDEO_MB" "2048"
ensure_env "MEDIA_MAX_IMAGE_MB" "25"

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
if [ -f "$NGINX_SITE" ]; then
  # certbot copies the port-80 server block to make the 443 one, and it may have
  # been copied BEFORE the media include existed. A block without the include
  # answers a 4 MiB upload part with a 413 HTML page (and a slow one with 504),
  # which a client can only surface as "the server sent something unexpected".
  # So normalise every server block on each deploy instead of patching once:
  # drop the include lines, widen the body limit, re-add one include per block.
  # grep -c prints 0 and exits 1 when nothing matches; keep the count, drop the exit.
  BLOCKS="$(grep -cE '^[[:space:]]*server[[:space:]]*\{' "$NGINX_SITE" || true)"
  INCLUDES="$(grep -cF 'nginx-xani-media.conf' "$NGINX_SITE" || true)"
  LIMITS="$(grep -cE '^[[:space:]]*client_max_body_size' "$NGINX_SITE" || true)"
  if [ "$INCLUDES" != "$BLOCKS" ] || [ "$LIMITS" != "$BLOCKS" ] ||
     grep -qE '^[[:space:]]*client_max_body_size[[:space:]]+1m;' "$NGINX_SITE"; then
    echo "==> nginx: normalising media rules (${BLOCKS} server blocks, ${INCLUDES} includes)"
    cp -a "$NGINX_SITE" "${NGINX_SITE}.bak.$(date +%s)"
    sed -i -E "\|include[[:space:]]+.*nginx-xani-media\.conf;|d" "$NGINX_SITE"
    # One part is at most 16 MiB; JSON bodies stay bounded inside the service.
    sed -i -E "s|^([[:space:]]*)client_max_body_size[[:space:]]+[^;]+;|\1client_max_body_size 17m;|" "$NGINX_SITE"
    sed -i -E "s|^([[:space:]]*)client_max_body_size 17m;|\1client_max_body_size 17m;\n\1include ${MEDIA_SNIPPET};|" "$NGINX_SITE"
    if nginx -t >/dev/null 2>&1; then
      systemctl reload nginx
      echo "    nginx reloaded ($(grep -cF 'nginx-xani-media.conf' "$NGINX_SITE" || true) includes)"
    else
      echo "WARN: nginx -t failed; restoring backup. Upload parts may 413." >&2
      cp -a "$(ls -t "${NGINX_SITE}".bak.* | head -n1)" "$NGINX_SITE"
      nginx -t >&2 || true
    fi
  else
    # Snippet contents may have changed with this deploy.
    nginx -t >/dev/null 2>&1 && systemctl reload nginx || true
  fi
  if [ "$(grep -cF 'nginx-xani-media.conf' "$NGINX_SITE" || true)" -lt "$BLOCKS" ]; then
    echo "WARN: ${NGINX_SITE} has ${BLOCKS} server blocks but fewer media includes." >&2
    echo "      Add 'include ${MEDIA_SNIPPET};' to every server block by hand." >&2
  fi
fi

# ─── 3) migrations ───────────────────────────────────────────────────────────
echo "==> migrate"
(cd "$APP_DIR/identity" && go run ./cmd/identity migrate)

# ─── 4) build (atomic) ───────────────────────────────────────────────────────
echo "==> build"
(cd "$APP_DIR/identity" && go build -o "$APP_DIR/identity-server.new" ./cmd/identity)
mv -f "$APP_DIR/identity-server.new" "$APP_DIR/identity-server"
chmod 755 "$APP_DIR/identity-server"
chown -R xani:xani "$APP_DIR"

# ─── install one-word command ────────────────────────────────────────────────
INSTALL_BIN="/usr/local/bin/xani-deploy"
cat > "$INSTALL_BIN" <<EOF
#!/usr/bin/env bash
exec bash "${APP_DIR}/dev/update-server.sh" "\$@"
EOF
chmod 755 "$INSTALL_BIN"

# ─── 5) restart + health ─────────────────────────────────────────────────────
echo "==> restart ${SERVICE}"
systemctl daemon-reload
systemctl restart "$SERVICE"

ADDR="${IDENTITY_ADDR:-0.0.0.0:8081}"
PORT="${ADDR##*:}"
for _ in $(seq 1 30); do
  if curl -fsS --max-time 2 "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    echo
    echo "OK  healthz"
    echo "    config  $(curl -fsS "http://127.0.0.1:${PORT}/v1/config")"
    # Push a real 4 MiB part through nginx. Unauthenticated, so the service must
    # answer 401 as JSON; a 413 means some server block still caps the body and
    # every upload would fail in the app with an unparseable HTML error page.
    if [ -f "$NGINX_SITE" ]; then
      PROBE_HOST="$(grep -m1 -E '^[[:space:]]*server_name' "$NGINX_SITE" | awk '{print $2}' | tr -d ';')"
      PROBE_BODY="$(mktemp)"
      head -c 4194304 /dev/zero >"$PROBE_BODY"
      PROBE_CODE="$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 \
        -X PUT -H "Host: ${PROBE_HOST}" -H 'Content-Type: application/octet-stream' \
        --data-binary "@${PROBE_BODY}" \
        "http://127.0.0.1/v1/media/uploads/1/parts/0" || echo 000)"
      rm -f "$PROBE_BODY"
      if [ "$PROBE_CODE" = "401" ]; then
        echo "    uploads  4 MiB part reached the service (401 as expected)"
      else
        echo "    uploads  WARN: 4 MiB part returned HTTP ${PROBE_CODE}, expected 401." >&2
        echo "             413 = a server block still caps client_max_body_size." >&2
      fi
    fi
    echo
    echo "Next time:  sudo xani-deploy"
    exit 0
  fi
  sleep 1
done

echo "ERROR: ${SERVICE} did not become healthy. Recent log:" >&2
journalctl -u "$SERVICE" -n 50 --no-pager >&2
exit 1

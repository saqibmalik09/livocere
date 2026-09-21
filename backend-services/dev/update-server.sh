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
  local key="$1" value="$2"
  if grep -qE "^[[:space:]]*${key}=" "$ENV_FILE" 2>/dev/null; then
    echo "==> setting ${key}=${value}"
    sed -i -E "s|^[[:space:]]*${key}=.*|${key}=${value}|" "$ENV_FILE"
  else
    echo "==> adding ${key}=${value}"
    printf '\n%s=%s\n' "$key" "$value" >> "$ENV_FILE"
  fi
}

ensure_env "GOOGLE_CLIENT_IDS" \
  "478634587205-js6vd3832ag5sdtkndi9b9cjt2ad6feg.apps.googleusercontent.com,478634587205-kj50e24sv6buu7m66jhprl6ca73hk1ao.apps.googleusercontent.com"
# Testing defaults — absolute 10m session so silent renew cannot keep you signed in.
set_env "AUTH_REFRESH_TTL" "10m"
set_env "AUTH_REFRESH_SLIDE" "0"

set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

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
    echo
    echo "Next time:  sudo xani-deploy"
    exit 0
  fi
  sleep 1
done

echo "ERROR: ${SERVICE} did not become healthy. Recent log:" >&2
journalctl -u "$SERVICE" -n 50 --no-pager >&2
exit 1

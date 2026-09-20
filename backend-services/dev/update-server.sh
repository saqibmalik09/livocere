#!/usr/bin/env bash
# Redeploy the identity API onto a droplet that deploy-server.sh already provisioned.
#
# Use this — not deploy-server.sh — for every code change. It does four things and
# touches nothing else: sync the source, apply pending migrations, rebuild, restart.
# Postgres, pgweb, nginx, certbot, MySQL, phpMyAdmin and Laravel are left alone.
#
#   sudo bash /root/tiktok-global-platform/backend-services/dev/update-server.sh
#
# Codes (email verification, password reset) currently go to the service log rather
# than to an inbox, because no SMTP provider is configured yet. To read one:
#
#   journalctl -u xani-identity -n 50 | grep 'notify'
#
# That prints the masked destination. To print the code itself while testing, set
# AUTH_ECHO_CODES=1 in the env file below and restart — it also returns the code in
# the API response, so never leave it on once real users exist.

set -euo pipefail

APP_DIR="${APP_DIR:-/opt/xani/backend-services}"
REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
ENV_FILE="$APP_DIR/dev/.env"
SERVICE="xani-identity"

if [ ! -s "$ENV_FILE" ]; then
  echo "ERROR: ${ENV_FILE} is missing. Run deploy-server.sh first." >&2
  exit 1
fi

export PATH="/usr/local/go/bin:${PATH}"
command -v go >/dev/null 2>&1 || { echo "ERROR: go is not on PATH." >&2; exit 1; }

echo "==> syncing source into ${APP_DIR}"
if [ "$(readlink -f "$REPO_DIR")" != "$(readlink -f "$APP_DIR")" ]; then
  rsync -a --delete \
    --exclude 'dev/pgsql' --exclude 'dev/pgdata' --exclude 'dev/.env' \
    --exclude 'dev/.paseto_seed' --exclude 'dev/*.zip' --exclude 'dev/pgweb.exe' \
    --exclude 'identity-server' \
    "$REPO_DIR/" "$APP_DIR/"
fi

set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

echo "==> applying pending migrations"
(cd "$APP_DIR/identity" && go run ./cmd/identity migrate)

# Build to a temp path and move into place. A failed build then leaves the running
# binary untouched instead of truncating it and taking the API down.
echo "==> building"
(cd "$APP_DIR/identity" && go build -o "$APP_DIR/identity-server.new" ./cmd/identity)
mv -f "$APP_DIR/identity-server.new" "$APP_DIR/identity-server"

chown -R xani:xani "$APP_DIR"

echo "==> restarting ${SERVICE}"
systemctl restart "$SERVICE"

# Wait for the port to answer before declaring success, so a crash-on-boot shows up
# here rather than in a user's app.
ADDR="${IDENTITY_ADDR:-0.0.0.0:8081}"
PORT="${ADDR##*:}"
for _ in $(seq 1 30); do
  if curl -fsS --max-time 2 "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    echo
    echo "healthz  ok"
    echo "config   $(curl -fsS "http://127.0.0.1:${PORT}/v1/config")"
    echo
    echo "Expect the envelope: {\"statusCode\":200,\"error\":false,\"message\":...,\"data\":{...}}"
    exit 0
  fi
  sleep 1
done

echo "ERROR: ${SERVICE} did not become healthy. Recent log:" >&2
journalctl -u "$SERVICE" -n 40 --no-pager >&2
exit 1

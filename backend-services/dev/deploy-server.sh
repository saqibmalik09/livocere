#!/usr/bin/env bash
# Xani identity — Ubuntu 24.04 (Noble) x64 on DigitalOcean.
# Does not install, stop, or bind MySQL / phpMyAdmin / Laravel ports.
#
# Stack this script installs (versions for Ubuntu 24.04 x64):
#   PostgreSQL 16   from Ubuntu noble  (port 5432, localhost only)
#   Go 1.27.0       official tarball   (apt golang is 1.22 — too old for this repo)
#   pgweb 0.16.2    GitHub release     (Postgres viewer, port 5050)
#   identity API    this repo          (port 8081)
#
# Ports we NEVER use: 80, 443, 3306, 8000, 8001, 4000, 40001, 8080.
#
# On the droplet:
#   sudo bash /opt/xani/backend-services/dev/deploy-server.sh
#
# Zevolive (branch zevolive / omnilive.online): same script. After this, run
#   sudo bash backend-services/dev/install-omnilive.sh
# See infra/rtc/OMNILIVE.md for the full checklist (Postgres → nginx → admin → RTC).

set -euo pipefail

need_ubuntu_2404() {
  if [ ! -f /etc/os-release ]; then
    echo "ERROR: this script is for Ubuntu 24.04 x64 DigitalOcean droplets." >&2
    exit 1
  fi
  # shellcheck disable=SC1091
  . /etc/os-release
  if [ "${ID:-}" != "ubuntu" ] || [ "${VERSION_ID:-}" != "24.04" ]; then
    echo "ERROR: detected ${ID:-unknown} ${VERSION_ID:-unknown}. Need Ubuntu 24.04 (LTS) x64." >&2
    exit 1
  fi
  if [ "$(uname -m)" != "x86_64" ]; then
    echo "ERROR: need x86_64 (DigitalOcean Ubuntu 24.04 x64). Got $(uname -m)." >&2
    exit 1
  fi
}

need_ubuntu_2404

APP_DIR="${APP_DIR:-/opt/xani/backend-services}"
REPO_DIR="$(cd "$(dirname "$0")/.." && pwd)"
PG_PORT="${PG_PORT:-5432}"
API_PORT="${API_PORT:-8081}"
STUDIO_PORT="${STUDIO_PORT:-5050}"
DB_NAME="${DB_NAME:-xani}"
DB_USER="${DB_USER:-electronicwave}"
DB_PASS="${DB_PASS:-simplepassword123}"
GO_VER="${GO_VER:-1.27.0}"
PGWEB_VER="${PGWEB_VER:-0.16.2}"
# Listen on all interfaces so the droplet public IP works. Postgres stays localhost-only.
API_BIND="${API_BIND:-0.0.0.0}"
STUDIO_BIND="${STUDIO_BIND:-0.0.0.0}"

port_busy() {
  ss -lnt | awk '{print $4}' | grep -qE ":${1}$"
}

echo "==> Ubuntu 24.04 x64  postgres:${PG_PORT}  api:${API_BIND}:${API_PORT}  studio:${STUDIO_BIND}:${STUDIO_PORT}"
echo "==> leaving MySQL/phpMyAdmin/Laravel alone (3306, 80, 443, 8000, 8001, 4000, 40001, 8080)"

for p in "$API_PORT" "$STUDIO_PORT"; do
  if port_busy "$p"; then
    echo "ERROR: port ${p} is already in use. Identity uses 8081, viewer uses 5050." >&2
    exit 1
  fi
done

export DEBIAN_FRONTEND=noninteractive
apt-get update -y
# postgresql-16 is the default on Ubuntu 24.04. Do NOT apt-get install golang-* (1.22).
apt-get install -y --no-install-recommends \
  postgresql-16 postgresql-contrib-16 postgresql-client-16 \
  postgresql-16-pgvector \
  curl unzip ca-certificates rsync xz-utils

# --- PostgreSQL 16: localhost only, never 3306 ---
PG_CONF="/etc/postgresql/16/main/postgresql.conf"
PG_HBA="/etc/postgresql/16/main/pg_hba.conf"
if [ ! -f "$PG_CONF" ]; then
  echo "ERROR: PostgreSQL 16 config missing at ${PG_CONF}" >&2
  exit 1
fi
sed -i "s/^#\\?port = .*/port = ${PG_PORT}/" "$PG_CONF"
sed -i "s/^#\\?listen_addresses = .*/listen_addresses = '127.0.0.1'/" "$PG_CONF"
if ! grep -q "xani electronicwave" "$PG_HBA"; then
  printf '\nhost    %s    %s    127.0.0.1/32    scram-sha-256\n' "$DB_NAME" "$DB_USER" >> "$PG_HBA"
fi
systemctl enable --now postgresql@16-main 2>/dev/null || systemctl enable --now postgresql
systemctl restart postgresql@16-main 2>/dev/null || systemctl restart postgresql

# Wait until Postgres accepts connections.
for i in $(seq 1 20); do
  if sudo -u postgres psql -p "$PG_PORT" -c 'SELECT 1' >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done

sudo -u postgres psql -p "$PG_PORT" <<SQL
DO \$\$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '${DB_USER}') THEN
    CREATE ROLE ${DB_USER} LOGIN PASSWORD '${DB_PASS}';
  ELSE
    ALTER ROLE ${DB_USER} WITH LOGIN PASSWORD '${DB_PASS}';
  END IF;
END
\$\$;
SELECT 'CREATE DATABASE ${DB_NAME} OWNER ${DB_USER}'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '${DB_NAME}')\gexec
ALTER DATABASE ${DB_NAME} OWNER TO ${DB_USER};
GRANT ALL PRIVILEGES ON DATABASE ${DB_NAME} TO ${DB_USER};
SQL

sudo -u postgres psql -p "$PG_PORT" -d "$DB_NAME" <<SQL
-- pgvector is not a trusted extension on noble, so the app user cannot
-- CREATE EXTENSION itself; migration 00067's IF NOT EXISTS then no-ops.
CREATE EXTENSION IF NOT EXISTS vector;
GRANT ALL ON SCHEMA public TO ${DB_USER};
ALTER SCHEMA public OWNER TO ${DB_USER};
GRANT ALL ON ALL TABLES IN SCHEMA public TO ${DB_USER};
GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO ${DB_USER};
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO ${DB_USER};
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO ${DB_USER};
SQL

# --- Go 1.27.0 official (matches this repo; skip apt golang) ---
if ! /usr/local/go/bin/go version 2>/dev/null | grep -q "go${GO_VER}"; then
  echo "==> installing Go ${GO_VER} linux-amd64"
  curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-amd64.tar.gz" -o /tmp/go.tgz
  rm -rf /usr/local/go
  tar -C /usr/local -xzf /tmp/go.tgz
fi
ln -sfn /usr/local/go/bin/go /usr/local/bin/go
export PATH="/usr/local/go/bin:${PATH}"
go version

mkdir -p "$APP_DIR"
if [ "$(readlink -f "$REPO_DIR")" != "$(readlink -f "$APP_DIR")" ]; then
  rsync -a --delete \
    --exclude 'dev/pgsql' --exclude 'dev/pgdata' --exclude 'dev/.env' \
    --exclude 'dev/*.zip' --exclude 'dev/pgweb.exe' \
    --exclude 'face/venv' --exclude 'face/models' \
    "$REPO_DIR/" "$APP_DIR/"
fi

SEED_FILE="$APP_DIR/dev/.paseto_seed"
mkdir -p "$APP_DIR/dev"
if [ ! -s "$SEED_FILE" ]; then
  (cd "$APP_DIR/identity" && go run ./cmd/identity keygen) \
    | awk -F= '/^PASETO_SEED=/{print $2}' > "$SEED_FILE"
fi
SEED="$(tr -d '[:space:]' < "$SEED_FILE")"
if [ -z "$SEED" ]; then
  echo "ERROR: failed to generate PASETO_SEED" >&2
  exit 1
fi

# Brand-specific Google OAuth: MaxLive ids on smilee; Zevolive starts empty
# (create clients for com.zevolivetech.android, then set GOOGLE_CLIENT_IDS in .env).
GIT_ROOT_FOR_BRAND="$(cd "$REPO_DIR/.." && pwd)"
DEPLOY_BRANCH="$(git -C "$GIT_ROOT_FOR_BRAND" rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)"
case "$DEPLOY_BRANCH" in
  zevolive)
    GOOGLE_CLIENT_IDS_DEFAULT=""
    MEDIA_BLOCK=$(cat <<'MEDIAEOF'
MEDIA_STORE=s3
MEDIA_S3_ENDPOINT=https://sgp1.digitaloceanspaces.com
MEDIA_S3_REGION=sgp1
MEDIA_S3_BUCKET=wavetechnologies
MEDIA_S3_PREFIX=zevolive
MEDIA_S3_PATH_STYLE=0
MEDIA_S3_ACCESS_KEY=DO00U64NEP7YLFCLMK8Q
MEDIA_S3_SECRET_KEY=psQc1mb4R/16HHVqRm7w4nt16wSk+3cEh90+FT57o74
MEDIA_PUBLIC_BASE=https://wavetechnologies.sgp1.cdn.digitaloceanspaces.com/zevolive
MEDIAEOF
)
    ;;
  *)
    GOOGLE_CLIENT_IDS_DEFAULT="478634587205-js6vd3832ag5sdtkndi9b9cjt2ad6feg.apps.googleusercontent.com,478634587205-kj50e24sv6buu7m66jhprl6ca73hk1ao.apps.googleusercontent.com"
    MEDIA_BLOCK=$(cat <<'MEDIAEOF'
MEDIA_STORE=fs
MEDIA_PUBLIC_BASE=https://api.smilee.online/media
MEDIAEOF
)
    ;;
esac

MEDIA_ROOT="/var/lib/xani/media"
MEDIA_WORK="/var/lib/xani/media-work"
mkdir -p "$MEDIA_ROOT" "$MEDIA_WORK"

ENV_FILE="$APP_DIR/dev/.env"
umask 077
cat > "$ENV_FILE" <<EOF
IDENTITY_ADDR=${API_BIND}:${API_PORT}
IDENTITY_DB_URL=postgres://${DB_USER}:${DB_PASS}@127.0.0.1:${PG_PORT}/${DB_NAME}?sslmode=disable
PASETO_SEED=${SEED}
CELL_ID=0
WORKER_ID=0
# Comma-separated Google OAuth client ids (web + iOS). ID-token audience must match.
GOOGLE_CLIENT_IDS=${GOOGLE_CLIENT_IDS_DEFAULT}
# Session: 72-day sliding refresh window (1728h = 72 × 24h). Silent renew slides
# the deadline forward, so active use never expires; 72 days of no use does.
AUTH_REFRESH_TTL=1728h
AUTH_REFRESH_SLIDE=1
# Access (bearer) token lifetime: 72h, so game pages and long broadcasts are
# never cut off mid-session; the app renews it silently off the refresh token.
AUTH_ACCESS_TTL=72h
# Returns verification/reset codes in the API response. Testing only — there is no
# SMTP provider yet, so codes otherwise appear only in \`journalctl -u xani-identity\`.
AUTH_ECHO_CODES=0
# Media (scratch dirs always on disk; object store is MEDIA_STORE).
MEDIA_FS_ROOT=${MEDIA_ROOT}
MEDIA_WORK_DIR=${MEDIA_WORK}
MEDIA_WORKERS=1
MEDIA_MAX_VIDEO_SECONDS=600
MEDIA_MAX_VIDEO_MB=500
MEDIA_MAX_IMAGE_MB=500
${MEDIA_BLOCK}
# Face verification sidecar (install: sudo bash ${APP_DIR}/face/install.sh).
# The feature stays off until face.enabled is flipped in the dashboard.
FACE_SVC_URL=http://127.0.0.1:7810
FACE_WORKERS=3
EOF
chmod 600 "$ENV_FILE"

set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

echo "==> migrate + build"
(cd "$APP_DIR/identity" && go run ./cmd/identity migrate)
(cd "$APP_DIR/identity" && go build -o "$APP_DIR/identity-server" ./cmd/identity)

id xani >/dev/null 2>&1 || useradd --system --home "$APP_DIR" --shell /usr/sbin/nologin xani
chown -R xani:xani "$APP_DIR"
chown -R xani:xani "$MEDIA_ROOT" "$MEDIA_WORK"

# Face sidecar (optional on first boot; feature off until dashboard face.enabled).
if [ -f "$APP_DIR/face/install.sh" ] && [ "${SKIP_FACE:-0}" != "1" ]; then
  echo "==> face sidecar"
  FACE_DIR="$APP_DIR/face" bash "$APP_DIR/face/install.sh" || \
    echo "WARN: face install failed — identity still starts; flip face.enabled only after healthz." >&2
fi

cat > /etc/systemd/system/xani-identity.service <<EOF
[Unit]
Description=Xani identity API
After=network.target postgresql.service postgresql@16-main.service

[Service]
Type=simple
User=xani
Group=xani
EnvironmentFile=${ENV_FILE}
WorkingDirectory=${APP_DIR}
ExecStart=${APP_DIR}/identity-server serve
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF

PGWEB="/usr/local/bin/pgweb"
if [ ! -x "$PGWEB" ]; then
  echo "==> installing pgweb ${PGWEB_VER} linux-amd64"
  curl -fsSL "https://github.com/sosedoff/pgweb/releases/download/v${PGWEB_VER}/pgweb_linux_amd64.zip" -o /tmp/pgweb.zip
  unzip -o /tmp/pgweb.zip -d /tmp/pgweb-extract
  BIN="$(find /tmp/pgweb-extract -type f -name 'pgweb*' | head -n1)"
  install -m 0755 "$BIN" "$PGWEB"
fi

cat > /etc/systemd/system/xani-pgweb.service <<EOF
[Unit]
Description=Xani Postgres viewer (pgweb)
After=network.target postgresql.service postgresql@16-main.service

[Service]
Type=simple
User=xani
Group=xani
ExecStart=${PGWEB} --bind=${STUDIO_BIND} --listen=${STUDIO_PORT} --skip-open --url=postgres://${DB_USER}:${DB_PASS}@127.0.0.1:${PG_PORT}/${DB_NAME}?sslmode=disable
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now xani-identity xani-pgweb

if command -v ufw >/dev/null 2>&1 && ufw status | grep -q 'Status: active'; then
  ufw allow ${API_PORT}/tcp comment 'xani-identity'
  ufw allow ${STUDIO_PORT}/tcp comment 'xani-pgweb'
  echo "==> ufw allowed ${API_PORT} and ${STUDIO_PORT} (did not open 5432)"
fi

DROPLET_IP="$(curl -fsS --max-time 3 http://169.254.169.254/metadata/v1/interfaces/public/0/ipv4/address || hostname -I | awk '{print $1}')"

echo
echo "PostgreSQL 16   127.0.0.1:${PG_PORT}   user=${DB_USER}  db=${DB_NAME}  (not root, not mysql)"
echo "Identity API    http://${DROPLET_IP}:${API_PORT}/healthz"
echo "Config          http://${DROPLET_IP}:${API_PORT}/v1/config"
echo "DB viewer       http://${DROPLET_IP}:${STUDIO_PORT}/"
echo
systemctl --no-pager --full status xani-identity xani-pgweb postgresql || true

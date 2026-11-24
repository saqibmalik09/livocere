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
# HTTP basic auth for pgweb (browser prompts). Override with PGWEB_USER / PGWEB_PASS.
PGWEB_USER="${PGWEB_USER:-admin}"
if [ -z "${PGWEB_PASS:-}" ]; then
  PGWEB_PASS="$(openssl rand -base64 18 | tr -d '=+/' | head -c 20)"
  PGWEB_PASS_GENERATED=1
fi
# API on all interfaces. pgweb localhost-only — reach it via nginx (db.*), never public :5050.
API_BIND="${API_BIND:-0.0.0.0}"
STUDIO_BIND="${STUDIO_BIND:-127.0.0.1}"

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
GRANT ALL ON SCHEMA public TO ${DB_USER};
ALTER SCHEMA public OWNER TO ${DB_USER};
GRANT ALL ON ALL TABLES IN SCHEMA public TO ${DB_USER};
GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO ${DB_USER};
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO ${DB_USER};
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO ${DB_USER};
-- gifting is created by goose / a dump restore, often as postgres. Identity
-- sends through that schema; public-only grants make every gift look missing.
DO \$\$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'gifting') THEN
    EXECUTE format('GRANT ALL ON SCHEMA gifting TO %I', '${DB_USER}');
    EXECUTE format('ALTER SCHEMA gifting OWNER TO %I', '${DB_USER}');
    EXECUTE format('GRANT ALL ON ALL TABLES IN SCHEMA gifting TO %I', '${DB_USER}');
    EXECUTE format('GRANT ALL ON ALL SEQUENCES IN SCHEMA gifting TO %I', '${DB_USER}');
    EXECUTE format('GRANT ALL ON ALL FUNCTIONS IN SCHEMA gifting TO %I', '${DB_USER}');
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA gifting GRANT ALL ON TABLES TO %I', '${DB_USER}');
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA gifting GRANT ALL ON SEQUENCES TO %I', '${DB_USER}');
  END IF;
END
\$\$;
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

ENV_FILE="$APP_DIR/dev/.env"
umask 077
cat > "$ENV_FILE" <<EOF
IDENTITY_ADDR=${API_BIND}:${API_PORT}
IDENTITY_DB_URL=postgres://${DB_USER}:${DB_PASS}@127.0.0.1:${PG_PORT}/${DB_NAME}?sslmode=disable
PASETO_SEED=${SEED}
CELL_ID=0
WORKER_ID=0
# Comma-separated Google OAuth client ids (web + iOS). ID-token audience must match.
GOOGLE_CLIENT_IDS=478634587205-js6vd3832ag5sdtkndi9b9cjt2ad6feg.apps.googleusercontent.com,478634587205-kj50e24sv6buu7m66jhprl6ca73hk1ao.apps.googleusercontent.com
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
ExecStart=${PGWEB} --bind=${STUDIO_BIND} --listen=${STUDIO_PORT} --skip-open --auth-user=${PGWEB_USER} --auth-pass=${PGWEB_PASS} --url=postgres://${DB_USER}:${DB_PASS}@127.0.0.1:${PG_PORT}/${DB_NAME}?sslmode=disable
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now xani-identity xani-pgweb

if command -v ufw >/dev/null 2>&1 && ufw status | grep -q 'Status: active'; then
  ufw allow ${API_PORT}/tcp comment 'xani-identity'
  # pgweb is localhost-only; close any old public :5050 hole.
  ufw delete allow ${STUDIO_PORT}/tcp >/dev/null 2>&1 || true
  echo "==> ufw allowed ${API_PORT}; pgweb stays on ${STUDIO_BIND}:${STUDIO_PORT} (not public)"
fi

DROPLET_IP="$(curl -fsS --max-time 3 http://169.254.169.254/metadata/v1/interfaces/public/0/ipv4/address || hostname -I | awk '{print $1}')"

echo
echo "PostgreSQL 16   127.0.0.1:${PG_PORT}   user=${DB_USER}  db=${DB_NAME}  (not root, not mysql)"
echo "Identity API    http://${DROPLET_IP}:${API_PORT}/healthz"
echo "Config          http://${DROPLET_IP}:${API_PORT}/v1/config"
echo "DB viewer       http://127.0.0.1:${STUDIO_PORT}/  (nginx db.* → basic auth)"
echo "pgweb login     user=${PGWEB_USER}  pass=${PGWEB_PASS}"
if [ "${PGWEB_PASS_GENERATED:-0}" = "1" ]; then
  echo "                (generated — save it; override next time with PGWEB_PASS=...)"
fi
echo
systemctl --no-pager --full status xani-identity xani-pgweb postgresql || true

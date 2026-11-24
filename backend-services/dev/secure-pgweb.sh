#!/usr/bin/env bash
# Lock down a live xani-pgweb unit: HTTP basic auth + localhost bind + close public :5050.
# Does not touch identity, Postgres, or nginx sites.
#
#   sudo PGWEB_USER=admin PGWEB_PASS='YourStrongPass' bash secure-pgweb.sh
#
# Defaults: user=admin, random 20-char password (printed once).

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "sudo bash $0" >&2
  exit 1
fi

UNIT=/etc/systemd/system/xani-pgweb.service
if [ ! -f "$UNIT" ]; then
  echo "ERROR: ${UNIT} missing — is pgweb installed on this droplet?" >&2
  exit 1
fi

PGWEB_BIN="$(awk -F= '/^ExecStart=/{print $2; exit}' "$UNIT" | awk '{print $1}')"
if [ -z "$PGWEB_BIN" ] || [ ! -x "$PGWEB_BIN" ]; then
  PGWEB_BIN=/usr/local/bin/pgweb
fi
if [ ! -x "$PGWEB_BIN" ]; then
  echo "ERROR: pgweb binary not found" >&2
  exit 1
fi

# Keep the existing Postgres URL from the unit (do not rewrite DB credentials).
DB_URL="$(grep -oE -- '--url=[^[:space:]]+' "$UNIT" | head -n1 | sed 's/^--url=//')"
if [ -z "$DB_URL" ]; then
  echo "ERROR: could not read --url= from ${UNIT}" >&2
  exit 1
fi

PGWEB_USER="${PGWEB_USER:-admin}"
if [ -z "${PGWEB_PASS:-}" ]; then
  PGWEB_PASS="$(openssl rand -base64 18 | tr -d '=+/' | head -c 20)"
  GENERATED=1
else
  GENERATED=0
fi

STUDIO_BIND="${STUDIO_BIND:-127.0.0.1}"
STUDIO_PORT="${STUDIO_PORT:-5050}"

# Escape systemd-sensitive chars in password for the unit file (%, \, ").
esc_pass="$(printf '%s' "$PGWEB_PASS" | sed 's/\\/\\\\/g; s/%/%%/g; s/"/\\"/g')"

cat > "$UNIT" <<EOF
[Unit]
Description=Xani Postgres viewer (pgweb)
After=network.target postgresql.service postgresql@16-main.service

[Service]
Type=simple
User=xani
Group=xani
ExecStart=${PGWEB_BIN} --bind=${STUDIO_BIND} --listen=${STUDIO_PORT} --skip-open --auth-user=${PGWEB_USER} --auth-pass=${esc_pass} --url=${DB_URL}
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl restart xani-pgweb

if command -v ufw >/dev/null 2>&1 && ufw status | grep -q 'Status: active'; then
  ufw delete allow ${STUDIO_PORT}/tcp >/dev/null 2>&1 || true
  ufw delete allow ${STUDIO_PORT} >/dev/null 2>&1 || true
fi

sleep 1
if ! systemctl is-active --quiet xani-pgweb; then
  echo "ERROR: xani-pgweb failed to start" >&2
  systemctl --no-pager --full status xani-pgweb || true
  exit 1
fi

echo
echo "pgweb locked"
echo "  bind     ${STUDIO_BIND}:${STUDIO_PORT}  (nginx db.* only)"
echo "  user     ${PGWEB_USER}"
echo "  password ${PGWEB_PASS}"
if [ "$GENERATED" = "1" ]; then
  echo "  (generated — save it now)"
fi
echo
echo "Open your db.* URL; the browser will ask for this login."
echo "Check: curl -sI -u '${PGWEB_USER}:${PGWEB_PASS}' http://127.0.0.1:${STUDIO_PORT}/ | head -n1"

#!/usr/bin/env bash
# Append smilee.online to the existing xani-identity file.
# Does not change api.smilee.online or db.smilee.online.

set -euo pipefail

CONF=/etc/nginx/sites-available/xani-identity

if [ "$(id -u)" -ne 0 ]; then
  echo "sudo bash $0" >&2
  exit 1
fi

if [ ! -f "$CONF" ]; then
  echo "ERROR: $CONF missing" >&2
  exit 1
fi

if grep -q 'server_name smilee.online' "$CONF"; then
  echo "smilee.online already in $CONF — nothing changed"
  exit 0
fi

cat >> "$CONF" <<'NGINX'

# --- apex: same identity API as api.smilee.online (api/db blocks unchanged) ---
server {
    listen 80;
    listen [::]:80;
    server_name smilee.online;

    client_max_body_size 1m;

    location / {
        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Connection        "";
        proxy_read_timeout 30s;
        proxy_pass http://xani_identity_8081;
    }
}
NGINX

nginx -t
systemctl reload nginx
echo "Added smilee.online. Then: sudo python3 -m certbot --nginx -d smilee.online"

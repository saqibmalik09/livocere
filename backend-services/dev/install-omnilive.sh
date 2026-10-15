#!/usr/bin/env bash
# Zevolive / omnilive.online — nginx for api + db on the Zevolive droplet.
# Adds ONLY api + db. Does not rewrite other sites. Certbot adds TLS after.
#
# DNS (all → 139.59.72.116):
#   api.omnilive.online  admin.omnilive.online  db.omnilive.online
#   sfu.omnilive.online  turn.omnilive.online
#
# First-time stack on a fresh Ubuntu 24.04 droplet:
#   1) git clone … && git checkout zevolive
#   2) sudo bash backend-services/dev/deploy-server.sh
#   3) sudo bash backend-services/dev/install-omnilive.sh
#   4) sudo python3 -m certbot --nginx -d api.omnilive.online -d db.omnilive.online
#   5) sudo DOMAIN=admin.omnilive.online VITE_APP_NAME=Zevolive \
#        bash client-apps/admin-web/install-admin.sh
#   6) sudo RTC_PUBLIC_IP=139.59.72.116 \
#        RTC_TURN_HOST=turn.omnilive.online RTC_SFU_HOST=sfu.omnilive.online \
#        bash infra/rtc/deploy.sh
#   7) sudo bash backend-services/dev/update-server.sh
#
# Check: curl -fsS https://api.omnilive.online/healthz

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "sudo bash $0" >&2
  exit 1
fi

# Fresh Zevolive droplet: install nginx (+ certbot for the next step). Does not
# replace existing sites; only ensures the packages and directory layout exist.
if ! command -v nginx >/dev/null 2>&1 || [ ! -d /etc/nginx/sites-available ]; then
  echo "==> installing nginx (and certbot for TLS later)"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -y
  apt-get install -y --no-install-recommends nginx certbot python3-certbot-nginx
  mkdir -p /etc/nginx/sites-available /etc/nginx/sites-enabled
  systemctl enable --now nginx
fi

CONF=/etc/nginx/sites-available/xani-identity
LINK=/etc/nginx/sites-enabled/xani-identity

if [ -e "$CONF" ] || [ -e "$LINK" ]; then
  echo "ERROR: $CONF already exists. Not overwriting. Other sites are untouched." >&2
  exit 1
fi

cat > "$CONF" <<'NGINX'
upstream xani_identity_8081 {
    server 127.0.0.1:8081;
    keepalive 32;
}

upstream xani_pgweb_5050 {
    server 127.0.0.1:5050;
}

server {
    listen 80;
    listen [::]:80;
    server_name api.omnilive.online;

    client_max_body_size 1m;
    include /opt/xani/backend-services/dev/nginx-xani-media.conf;

    # Server-Sent Events (live profile + balances).
    location = /v1/profile/stream {
        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Connection        "";
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 15m;
        proxy_send_timeout 15m;
        proxy_pass http://xani_identity_8081;
    }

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

server {
    listen 80;
    listen [::]:80;
    server_name db.omnilive.online;

    location / {
        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade           $http_upgrade;
        proxy_set_header Connection        "upgrade";
        proxy_pass http://xani_pgweb_5050;
    }
}
NGINX

ln -s "$CONF" "$LINK"
nginx -t
systemctl reload nginx

echo "HTTP api + db are up for omnilive.online."
echo "  sudo python3 -m certbot --nginx -d api.omnilive.online -d db.omnilive.online"
echo "  sudo DOMAIN=admin.omnilive.online VITE_APP_NAME=Zevolive bash client-apps/admin-web/install-admin.sh"
echo
echo "Check: curl -sI http://api.omnilive.online/v1/config"

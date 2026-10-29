#!/usr/bin/env bash
# Zevolive / zevolive.com — nginx for api + db on the Zevolive droplet.
# Creates the site on first run, or migrates server_name from the old
# omnilive.online hostnames when the site already exists.
#
# Override the base domain if needed:
#   DOMAIN_BASE=zevolive.com sudo bash backend-services/dev/install-omnilive.sh
#
# DNS (all A → 139.59.72.116) — include api.:
#   api.zevolive.com  admin.zevolive.com  db.zevolive.com
#   sfu.zevolive.com  turn.zevolive.com
#
# First-time stack on a fresh Ubuntu 24.04 droplet:
#   1) git clone … && git checkout zevolive
#   2) sudo bash backend-services/dev/deploy-server.sh
#   3) sudo bash backend-services/dev/install-omnilive.sh
#   4) sudo python3 -m certbot --nginx -d api.zevolive.com -d db.zevolive.com
#   5) sudo DOMAIN=admin.zevolive.com VITE_APP_NAME=Zevolive \
#        bash client-apps/admin-web/install-admin.sh
#   6) sudo RTC_PUBLIC_IP=139.59.72.116 \
#        RTC_TURN_HOST=turn.zevolive.com RTC_SFU_HOST=sfu.zevolive.com \
#        bash infra/rtc/deploy.sh
#   7) sudo bash backend-services/dev/update-server.sh
#
# Check: curl -fsS https://api.zevolive.com/healthz

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "sudo bash $0" >&2
  exit 1
fi

DOMAIN_BASE="${DOMAIN_BASE:-zevolive.com}"
API_HOST="api.${DOMAIN_BASE}"
DB_HOST="db.${DOMAIN_BASE}"
OLD_BASE="omnilive.online"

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

write_http_conf() {
  cat > "$CONF" <<NGINX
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
    server_name ${API_HOST};

    client_max_body_size 1m;
    include /opt/xani/backend-services/dev/nginx-xani-media.conf;

    # Server-Sent Events (live profile + balances).
    location = /v1/profile/stream {
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Connection        "";
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 15m;
        proxy_send_timeout 15m;
        proxy_pass http://xani_identity_8081;
    }

    location / {
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Connection        "";
        proxy_read_timeout 30s;
        proxy_pass http://xani_identity_8081;
    }
}

server {
    listen 80;
    listen [::]:80;
    server_name ${DB_HOST};

    location / {
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade           \$http_upgrade;
        proxy_set_header Connection        "upgrade";
        proxy_pass http://xani_pgweb_5050;
    }
}
NGINX
}

if [ -e "$CONF" ] || [ -e "$LINK" ]; then
  # Migrate an existing site (HTTP or certbot-managed TLS) to the new base
  # domain. Only rewrites hostnames — never drops other sites.
  if [ ! -f "$CONF" ]; then
    echo "ERROR: $LINK exists but $CONF is missing." >&2
    exit 1
  fi
  if grep -qE "${OLD_BASE}|${DOMAIN_BASE}" "$CONF"; then
    echo "==> migrating nginx hostnames → *.${DOMAIN_BASE}"
    # Rewrite every omnilive.online occurrence (server_name + any leftover
    # certbot paths that still embed the old host). New certs are issued next.
    sed -i "s/${OLD_BASE}/${DOMAIN_BASE}/g" "$CONF"
    # Ensure api/db server_name lines are the current hosts even if the file
    # was hand-edited with a different subdomain layout.
    sed -i -E "s/server_name[[:space:]]+api\\.[^;]+;/server_name ${API_HOST};/g" "$CONF"
    sed -i -E "s/server_name[[:space:]]+db\\.[^;]+;/server_name ${DB_HOST};/g" "$CONF"
  else
    echo "ERROR: $CONF already exists and is not a Zevolive identity site. Not overwriting." >&2
    exit 1
  fi
else
  echo "==> writing nginx HTTP site for ${API_HOST} + ${DB_HOST}"
  write_http_conf
  ln -s "$CONF" "$LINK"
fi

if nginx -t; then
  systemctl reload nginx
else
  echo "WARN: nginx -t failed after hostname rewrite." >&2
  echo "  Cert paths may still point at missing /etc/letsencrypt/live/${API_HOST}/." >&2
  echo "  Issue TLS next, then: sudo nginx -t && sudo systemctl reload nginx" >&2
fi

echo
echo "HTTP api + db target *.${DOMAIN_BASE}."
echo "  1) DNS: A records for ${API_HOST} ${DB_HOST} admin.${DOMAIN_BASE} sfu.${DOMAIN_BASE} turn.${DOMAIN_BASE} → this droplet"
echo "  2) TLS:  sudo python3 -m certbot --nginx -d ${API_HOST} -d ${DB_HOST}"
echo "  3) Admin: sudo DOMAIN=admin.${DOMAIN_BASE} VITE_APP_NAME=Zevolive bash client-apps/admin-web/install-admin.sh"
echo "  4) RTC:   sudo RTC_PUBLIC_IP=139.59.72.116 RTC_TURN_HOST=turn.${DOMAIN_BASE} RTC_SFU_HOST=sfu.${DOMAIN_BASE} bash infra/rtc/deploy.sh"
echo "  5) App:   sudo bash backend-services/dev/update-server.sh"
echo
echo "Check: curl -sI http://${API_HOST}/v1/config"

#!/usr/bin/env bash
# Zevolive / zevolive.com — nginx for api + db on the Zevolive droplet.
# Creates the site on first run, or migrates server_name from the old
# omnilive.online hostnames when the site already exists.
#
# Domain migration keeps nginx loadable: server_name moves to the new host,
# but ssl_certificate paths stay on the OLD live cert until certbot issues
# the new ones (otherwise nginx -t fails and certbot cannot run).
#
# Override the base domain if needed:
#   DOMAIN_BASE=zevolive.com sudo bash backend-services/dev/install-omnilive.sh
#
# DNS (all A → 139.59.72.116) — include api.:
#   api.zevolive.com  admin.zevolive.com  db.zevolive.com
#   sfu.zevolive.com  turn.zevolive.com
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
OLD_API="api.${OLD_BASE}"
OLD_DB="db.${OLD_BASE}"

# Fresh Zevolive droplet: install nginx (+ certbot for the next step).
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

# Point ssl_certificate* lines at a live dir that actually exists, so nginx -t
# can pass and certbot --nginx can issue the new hostnames.
fix_ssl_paths() {
  local file="$1"
  [ -f "$file" ] || return 0
  # Prefer brand-new certs when present.
  if [ -f "/etc/letsencrypt/live/${API_HOST}/fullchain.pem" ]; then
    sed -i "s|/etc/letsencrypt/live/api\\.[^/]*/|/etc/letsencrypt/live/${API_HOST}/|g" "$file"
  elif [ -f "/etc/letsencrypt/live/${OLD_API}/fullchain.pem" ]; then
    echo "    ssl paths: keeping ${OLD_API} certs until ${API_HOST} is issued"
    sed -i "s|/etc/letsencrypt/live/api\\.[^/]*/|/etc/letsencrypt/live/${OLD_API}/|g" "$file"
  fi
  if [ -f "/etc/letsencrypt/live/${DB_HOST}/fullchain.pem" ]; then
    sed -i "s|/etc/letsencrypt/live/db\\.[^/]*/|/etc/letsencrypt/live/${DB_HOST}/|g" "$file"
  elif [ -f "/etc/letsencrypt/live/${OLD_DB}/fullchain.pem" ]; then
    sed -i "s|/etc/letsencrypt/live/db\\.[^/]*/|/etc/letsencrypt/live/${OLD_DB}/|g" "$file"
  fi
}

# Any site that was sed-rewritten to *.zevolive.com but still has missing
# cert paths (admin / sfu) gets the same treatment.
repair_broken_ssl_refs() {
  local f
  for f in /etc/nginx/sites-available/xani-identity \
           /etc/nginx/sites-available/xani-admin \
           /etc/nginx/sites-available/xani-sfu; do
    [ -f "$f" ] || continue
    if grep -q "letsencrypt/live/.*${DOMAIN_BASE}" "$f" 2>/dev/null; then
      # Identity api/db
      fix_ssl_paths "$f"
      # Admin
      if [ -f "/etc/letsencrypt/live/admin.${DOMAIN_BASE}/fullchain.pem" ]; then
        sed -i "s|/etc/letsencrypt/live/admin\\.[^/]*/|/etc/letsencrypt/live/admin.${DOMAIN_BASE}/|g" "$f"
      elif [ -f "/etc/letsencrypt/live/admin.${OLD_BASE}/fullchain.pem" ]; then
        sed -i "s|/etc/letsencrypt/live/admin\\.[^/]*/|/etc/letsencrypt/live/admin.${OLD_BASE}/|g" "$f"
      fi
      # SFU / TURN
      if [ -f "/etc/letsencrypt/live/sfu.${DOMAIN_BASE}/fullchain.pem" ]; then
        sed -i "s|/etc/letsencrypt/live/sfu\\.[^/]*/|/etc/letsencrypt/live/sfu.${DOMAIN_BASE}/|g" "$f"
      elif [ -f "/etc/letsencrypt/live/sfu.${OLD_BASE}/fullchain.pem" ]; then
        sed -i "s|/etc/letsencrypt/live/sfu\\.[^/]*/|/etc/letsencrypt/live/sfu.${OLD_BASE}/|g" "$f"
      fi
      if [ -f "/etc/letsencrypt/live/turn.${DOMAIN_BASE}/fullchain.pem" ]; then
        sed -i "s|/etc/letsencrypt/live/turn\\.[^/]*/|/etc/letsencrypt/live/turn.${DOMAIN_BASE}/|g" "$f"
      elif [ -f "/etc/letsencrypt/live/turn.${OLD_BASE}/fullchain.pem" ]; then
        sed -i "s|/etc/letsencrypt/live/turn\\.[^/]*/|/etc/letsencrypt/live/turn.${OLD_BASE}/|g" "$f"
      fi
    fi
  done
}

if [ -e "$CONF" ] || [ -e "$LINK" ]; then
  if [ ! -f "$CONF" ]; then
    echo "ERROR: $LINK exists but $CONF is missing." >&2
    exit 1
  fi
  if grep -qE "${OLD_BASE}|${DOMAIN_BASE}" "$CONF"; then
    echo "==> migrating nginx hostnames → *.${DOMAIN_BASE}"
    # 1) server_name → new host
    sed -i -E "s/server_name[[:space:]]+api\\.[^;]+;/server_name ${API_HOST};/g" "$CONF"
    sed -i -E "s/server_name[[:space:]]+db\\.[^;]+;/server_name ${DB_HOST};/g" "$CONF"
    # 2) Any leftover hostname text (comments, etc.) — but NOT ssl paths yet
    #    if that would point at missing cert dirs. Rewrite non-ssl lines only
    #    by first fixing ssl back to a live dir after a full replace.
    sed -i "s/${OLD_BASE}/${DOMAIN_BASE}/g" "$CONF"
    fix_ssl_paths "$CONF"
  else
    echo "ERROR: $CONF already exists and is not a Zevolive identity site. Not overwriting." >&2
    exit 1
  fi
else
  echo "==> writing nginx HTTP site for ${API_HOST} + ${DB_HOST}"
  write_http_conf
  ln -s "$CONF" "$LINK"
fi

# Repair sibling sites that hit the same missing-cert trap.
repair_broken_ssl_refs

if nginx -t; then
  systemctl reload nginx
  echo "==> nginx reloaded (api/db server_name = ${API_HOST} / ${DB_HOST})"
else
  echo "WARN: nginx -t still failing — falling back to HTTP-only api+db so ACME can run." >&2
  write_http_conf
  ln -sfn "$CONF" "$LINK"
  repair_broken_ssl_refs
  if nginx -t; then
    systemctl reload nginx
  else
    echo "ERROR: nginx still invalid. Inspect: nginx -t" >&2
    nginx -t >&2 || true
    exit 1
  fi
fi

# Apex (zevolive.com): public web_base_url host — same SPA + /v1 proxy as
# admin, NOT a redirect. Share links / App Links use this host. admin.* stays
# the console URL; both serve the same dist.
APEX_CONF=/etc/nginx/sites-available/xani-apex
APEX_LINK=/etc/nginx/sites-enabled/xani-apex
ADMIN_HOST="admin.${DOMAIN_BASE}"
TURN_HOST="turn.${DOMAIN_BASE}"
# Prefer the live admin dist (updated by update-server / install-admin).
APEX_DIST=""
for d in /root/Xani/client-apps/admin-web/dist /opt/xani/client-apps/admin-web/dist; do
  if [ -f "$d/index.html" ]; then APEX_DIST="$d"; break; fi
done
if [ -z "$APEX_DIST" ]; then
  APEX_DIST="/root/Xani/client-apps/admin-web/dist"
fi
APEX_NAMES="${DOMAIN_BASE}"
if getent hosts "www.${DOMAIN_BASE}" >/dev/null 2>&1; then
  APEX_NAMES="${DOMAIN_BASE} www.${DOMAIN_BASE}"
fi
echo "==> apex ${APEX_NAMES} → SPA ${APEX_DIST} (public base URL, not redirect)"
write_apex_server() {
  local listen_tls="$1"
  cat >> "$APEX_CONF" <<NGINX

server {
${listen_tls}
    server_name ${APEX_NAMES};
    client_max_body_size 8m;

    location = /.well-known/assetlinks.json {
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_pass http://127.0.0.1:8081;
    }
    location /v1/ {
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Connection        "";
        proxy_pass http://127.0.0.1:8081;
    }
    location /assets/ {
        root ${APEX_DIST};
        access_log off;
        expires 30d;
        add_header Cache-Control "public, max-age=2592000, immutable";
        try_files \$uri =404;
    }
    location / {
        root ${APEX_DIST};
        try_files \$uri \$uri/ /index.html;
        add_header Cache-Control "no-cache";
    }
}
NGINX
}
: > "$APEX_CONF"
echo "# Managed by install-omnilive.sh — public brand host (web_base_url)." >> "$APEX_CONF"
cat >> "$APEX_CONF" <<NGINX
server {
    listen 80;
    listen [::]:80;
    server_name ${APEX_NAMES};
    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 301 https://\$host\$request_uri; }
}
NGINX
if [ -f "/etc/letsencrypt/live/${DOMAIN_BASE}/fullchain.pem" ]; then
  write_apex_server "    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    ssl_certificate     /etc/letsencrypt/live/${DOMAIN_BASE}/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/${DOMAIN_BASE}/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;"
fi
ln -sfn "$APEX_CONF" "$APEX_LINK"

# turn.* is UDP/TCP coturn (3478/5349), NOT a website. Without a stub on
# :80/:443, nginx's default SSL site (often admin) answers https://turn.…
# and the dashboard appears on the wrong hostname.
TURN_CONF=/etc/nginx/sites-available/xani-turn-stub
echo "==> turn stub ${TURN_HOST} (no dashboard — coturn owns 3478/5349)"
cat > "$TURN_CONF" <<NGINX
server {
    listen 80;
    listen [::]:80;
    server_name ${TURN_HOST};
    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / {
        default_type text/plain;
        return 200 'TURN only (ports 3478/5349). Not a website.\n';
    }
}
NGINX
# Prefer the latest turn cert dir (certbot may use turn.HOST-0001).
TURN_LIVE=""
for d in /etc/letsencrypt/live/${TURN_HOST} /etc/letsencrypt/live/${TURN_HOST}-0001; do
  if [ -f "$d/fullchain.pem" ]; then TURN_LIVE="$d"; break; fi
done
if [ -n "$TURN_LIVE" ]; then
  cat >> "$TURN_CONF" <<NGINX

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name ${TURN_HOST};
    ssl_certificate     ${TURN_LIVE}/fullchain.pem;
    ssl_certificate_key ${TURN_LIVE}/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;
    location / {
        default_type text/plain;
        return 200 'TURN only (ports 3478/5349). Not a website.\n';
    }
}
NGINX
fi
ln -sfn "$TURN_CONF" /etc/nginx/sites-enabled/xani-turn-stub

rm -f /etc/nginx/sites-enabled/default
if nginx -t; then
  systemctl reload nginx
else
  echo "WARN: apex/turn stub written but nginx -t failed" >&2
fi

CERTBOT_BIN=""
if command -v certbot >/dev/null 2>&1; then
  CERTBOT_BIN="certbot"
fi

echo
echo "HTTP/TLS api + db + apex target *.${DOMAIN_BASE}."
echo "  1) DNS A: ${API_HOST} ${DB_HOST} ${ADMIN_HOST} sfu.${DOMAIN_BASE} turn.${DOMAIN_BASE} ${DOMAIN_BASE} → this droplet"
if [ -n "$CERTBOT_BIN" ]; then
  echo "  2) TLS:  sudo ${CERTBOT_BIN} --nginx -d ${API_HOST} -d ${DB_HOST} -m YOUR@EMAIL --agree-tos --redirect"
  echo "           sudo ${CERTBOT_BIN} --nginx -d ${DOMAIN_BASE} -d www.${DOMAIN_BASE} -m YOUR@EMAIL --agree-tos --redirect"
else
  echo "  2) TLS:  sudo apt-get install -y certbot python3-certbot-nginx && sudo certbot --nginx ..."
fi
echo "  3) Admin: sudo DOMAIN=${ADMIN_HOST} VITE_APP_NAME=Zevolive bash client-apps/admin-web/install-admin.sh"
echo "  4) RTC:   sudo RTC_PUBLIC_IP=139.59.72.116 RTC_TURN_HOST=turn.${DOMAIN_BASE} RTC_SFU_HOST=sfu.${DOMAIN_BASE} bash infra/rtc/deploy.sh"
echo "  5) App:   sudo bash backend-services/dev/update-server.sh"
echo
echo "Check: curl -sI http://${API_HOST}/v1/config"

#!/usr/bin/env bash
# Paste on the droplet as root. Adds ONLY api + db. Does not rewrite Laravel / other sites.
# smilee.online stays on whatever site already owns it — TLS for the apex is the last command.

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "sudo bash $0" >&2
  exit 1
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
    server_name api.smilee.online;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name api.smilee.online;

    ssl_certificate     /etc/letsencrypt/live/api.smilee.online/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/api.smilee.online/privkey.pem;
    include             /etc/letsencrypt/options-ssl-nginx.conf;
    ssl_dhparam         /etc/letsencrypt/ssl-dhparams.pem;

    client_max_body_size 1m;
    include /opt/xani/backend-services/dev/nginx-xani-media.conf;

    # Server-Sent Events (live profile + balances). Buffering has to be off or
    # nginx holds frames until its buffer fills, and the read timeout has to
    # outlast the 20s heartbeat — the service rotates the connection itself.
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
    server_name db.smilee.online;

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

echo "HTTP/S api + HTTP db are up. Now TLS for db (and apex if you want it on the EXISTING site):"
echo "  sudo python3 -m certbot --nginx -d db.smilee.online"
echo "  sudo python3 -m certbot --nginx -d smilee.online"
echo
echo "Check: curl -sI https://api.smilee.online/v1/config"

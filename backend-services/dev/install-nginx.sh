#!/usr/bin/env bash
# Add an nginx vhost for the identity API on Ubuntu 24.04.
# Does not disable Laravel, phpMyAdmin, or the default site.
#
# DNS first (DigitalOcean Networking → Domains):
#   A  api.YOUR_DOMAIN   168.144.65.62
#   A  db.YOUR_DOMAIN    168.144.65.62    # optional
#
# Then on the droplet:
#   sudo DOMAIN=api.yourdomain.com STUDIO_DOMAIN=db.yourdomain.com \
#     bash /opt/xani/backend-services/dev/install-nginx.sh
#
# HTTPS after DNS resolves:
#   sudo certbot --nginx -d api.yourdomain.com -d db.yourdomain.com

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "run as root: sudo DOMAIN=api.example.com bash $0" >&2
  exit 1
fi

DOMAIN="${DOMAIN:-}"
STUDIO_DOMAIN="${STUDIO_DOMAIN:-}"
if [ -z "$DOMAIN" ]; then
  echo "ERROR: set DOMAIN=api.yourdomain.com" >&2
  exit 1
fi

SRC="$(cd "$(dirname "$0")" && pwd)/nginx-xani.conf.template"
if [ ! -f "$SRC" ]; then
  echo "ERROR: missing $SRC" >&2
  exit 1
fi

export DEBIAN_FRONTEND=noninteractive
if ! command -v nginx >/dev/null 2>&1; then
  apt-get update -y
  apt-get install -y nginx
fi

CONF=/etc/nginx/sites-available/xani-identity
sed -e "s/DOMAIN_API/${DOMAIN}/g" \
    -e "s/DOMAIN_STUDIO/${STUDIO_DOMAIN:-unused-studio.invalid}/g" \
    "$SRC" > "$CONF"

if [ -z "$STUDIO_DOMAIN" ]; then
  # drop the unused studio server block
  awk '
    /server_name unused-studio.invalid/ {skip=1}
    skip && /^}/ {skip=0; next}
    !skip {print}
  ' "$CONF" > "${CONF}.tmp" && mv "${CONF}.tmp" "$CONF"
fi

ln -sfn "$CONF" /etc/nginx/sites-enabled/xani-identity
nginx -t
systemctl reload nginx

if command -v ufw >/dev/null 2>&1 && ufw status | grep -q 'Status: active'; then
  ufw allow 'Nginx Full' || true
fi

echo
echo "HTTP:  http://${DOMAIN}/v1/config"
echo "Still on port: http://168.144.65.62:8081/v1/config"
if [ -n "$STUDIO_DOMAIN" ]; then
  echo "Viewer: http://${STUDIO_DOMAIN}/"
fi
echo
echo "After DNS A records point at 168.144.65.62, add TLS:"
if [ -n "$STUDIO_DOMAIN" ]; then
  echo "  sudo certbot --nginx -d ${DOMAIN} -d ${STUDIO_DOMAIN}"
else
  echo "  sudo certbot --nginx -d ${DOMAIN}"
fi

#!/usr/bin/env bash
# Add ONE new nginx site for Xani identity.
# Never apt-installs nginx/certbot. Never edits or replaces existing vhosts.
#
#   sudo DOMAIN=api.yourdomain.com bash /opt/xani/backend-services/dev/install-nginx.sh
#   sudo python3 -m certbot --nginx -d api.yourdomain.com
#
# Optional viewer hostname:
#   sudo DOMAIN=api.yourdomain.com STUDIO_DOMAIN=db.yourdomain.com \
#     bash /opt/xani/backend-services/dev/install-nginx.sh

set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "run: sudo DOMAIN=api.yourdomain.com bash $0" >&2
  exit 1
fi

DOMAIN="${DOMAIN:-}"
STUDIO_DOMAIN="${STUDIO_DOMAIN:-}"
if [ -z "$DOMAIN" ]; then
  echo "ERROR: set DOMAIN=api.yourdomain.com (the hostname you pointed at 168.144.65.62)" >&2
  exit 1
fi

if ! command -v nginx >/dev/null 2>&1; then
  echo "ERROR: nginx is not on PATH. This script will not install it." >&2
  exit 1
fi

SRC="$(cd "$(dirname "$0")" && pwd)/nginx-xani.conf.template"
CONF=/etc/nginx/sites-available/xani-identity
LINK=/etc/nginx/sites-enabled/xani-identity

if [ -e "$CONF" ] || [ -e "$LINK" ]; then
  echo "ERROR: $CONF or $LINK already exists. Refusing to overwrite other nginx files." >&2
  echo "Remove only that file if you want to regenerate it. Other sites were not touched." >&2
  exit 1
fi

# Fail if this hostname is already used by another site (would steal traffic).
if grep -R --include='*.conf' -n "server_name.*${DOMAIN}" /etc/nginx/sites-enabled /etc/nginx/conf.d 2>/dev/null \
   | grep -v "xani-identity" | grep -q .; then
  echo "ERROR: ${DOMAIN} is already a server_name in an existing nginx site. Not adding a duplicate." >&2
  grep -R --include='*.conf' -n "server_name.*${DOMAIN}" /etc/nginx/sites-enabled /etc/nginx/conf.d || true
  exit 1
fi

if [ -n "$STUDIO_DOMAIN" ] && grep -R --include='*.conf' -n "server_name.*${STUDIO_DOMAIN}" /etc/nginx/sites-enabled /etc/nginx/conf.d 2>/dev/null | grep -q .; then
  echo "ERROR: ${STUDIO_DOMAIN} is already a server_name in an existing nginx site." >&2
  exit 1
fi

sed -e "s/DOMAIN_API/${DOMAIN}/g" \
    -e "s/DOMAIN_STUDIO/${STUDIO_DOMAIN:-unused-studio.invalid}/g" \
    "$SRC" > "$CONF"

if [ -z "$STUDIO_DOMAIN" ]; then
  awk '
    /server_name unused-studio.invalid/ {skip=1}
    skip && /^}/ {skip=0; next}
    !skip {print}
  ' "$CONF" > "${CONF}.tmp" && mv "${CONF}.tmp" "$CONF"
fi

ln -s "$CONF" "$LINK"

if ! nginx -t; then
  rm -f "$LINK" "$CONF"
  echo "ERROR: nginx -t failed. New site removed. Existing sites unchanged." >&2
  exit 1
fi

systemctl reload nginx

CERTBOT=""
if command -v certbot >/dev/null 2>&1; then
  CERTBOT="certbot"
elif python3 -m certbot --help >/dev/null 2>&1; then
  CERTBOT="python3 -m certbot"
fi

echo
echo "Added only: $CONF"
echo "Enabled:    $LINK"
echo "Other sites in /etc/nginx/sites-enabled were not modified."
echo
echo "HTTP check:  curl -s http://${DOMAIN}/v1/config"
echo
if [ -n "$CERTBOT" ]; then
  echo "TLS with the Certbot already installed (does not replace other certs):"
  if [ -n "$STUDIO_DOMAIN" ]; then
    echo "  sudo ${CERTBOT} --nginx -d ${DOMAIN} -d ${STUDIO_DOMAIN}"
  else
    echo "  sudo ${CERTBOT} --nginx -d ${DOMAIN}"
  fi
else
  echo "Certbot not found as certbot or python3 -m certbot. Install is not done by this script."
fi

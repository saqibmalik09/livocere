#!/usr/bin/env bash
# Deploy / refresh the Xani media plane (TURN + SFU).
#
# Smilee (maxlive):
#   TURN  → turn.smilee.online   SFU → sfu.smilee.online   IP 168.144.65.62
# Zevolive (zevolive branch / zevolive.com):
#   sudo RTC_PUBLIC_IP=139.59.72.116 \
#     RTC_TURN_HOST=turn.zevolive.com RTC_SFU_HOST=sfu.zevolive.com \
#     bash infra/rtc/deploy.sh
#
# First time OR after every pull:
#   sudo bash /root/Xani/infra/rtc/deploy.sh
#
# Does NOT touch identity / Postgres / MySQL / Laravel. Identity gets the same
# secrets via update-server.sh (xani-deploy), which reads /opt/xani/rtc/.env.

set -euo pipefail

need_root() {
  if [ "$(id -u)" -ne 0 ]; then
    echo "ERROR: run as root:  sudo bash $0" >&2
    exit 1
  fi
}
need_root

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# Git root is usually /root/Xani (…/infra/rtc → …/infra → …/Xani).
GIT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
RTC_LIVE="${RTC_LIVE:-/opt/xani/rtc}"
ENV_FILE="$RTC_LIVE/.env"
DEPLOY_BRANCH="$(git -C "$GIT_ROOT" rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)"
case "$DEPLOY_BRANCH" in
  zevolive)
    DEFAULT_PUBLIC_IP="139.59.72.116"
    DEFAULT_TURN_HOST="turn.zevolive.com"
    DEFAULT_SFU_HOST="sfu.zevolive.com"
    ;;
  *)
    DEFAULT_PUBLIC_IP="168.144.65.62"
    DEFAULT_TURN_HOST="turn.smilee.online"
    DEFAULT_SFU_HOST="sfu.smilee.online"
    ;;
esac
PUBLIC_IP="${RTC_PUBLIC_IP:-$DEFAULT_PUBLIC_IP}"
TURN_HOST="${RTC_TURN_HOST:-$DEFAULT_TURN_HOST}"
SFU_HOST="${RTC_SFU_HOST:-$DEFAULT_SFU_HOST}"
HLS_DIR="${RTC_HLS_DIR:-/var/lib/xani/live}"
TLS_DIR="/etc/letsencrypt/live/${TURN_HOST}"

echo "==> Xani RTC  branch=${DEPLOY_BRANCH}  turn=${TURN_HOST}  sfu=${SFU_HOST}  ip=${PUBLIC_IP}"

# ─── 1) pull ─────────────────────────────────────────────────────────────────
if [ -d "$GIT_ROOT/.git" ]; then
  echo "==> git pull  (${GIT_ROOT})"
  (
    cd "$GIT_ROOT"
    git fetch --prune origin
    BRANCH="$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)"
    if git show-ref --verify --quiet "refs/remotes/origin/${BRANCH}"; then
      git pull --ff-only origin "$BRANCH" || true
    elif git show-ref --verify --quiet refs/remotes/origin/main; then
      git pull --ff-only origin main || true
    else
      git pull --ff-only || true
    fi
    echo "    HEAD $(git rev-parse --short HEAD)  $(git log -1 --pretty=%s)"
  )
else
  echo "==> no .git at ${GIT_ROOT} — using local files"
fi

# ─── 2) sync compose tree into the live dir ──────────────────────────────────
echo "==> syncing  ${SCRIPT_DIR}  →  ${RTC_LIVE}"
mkdir -p "$RTC_LIVE" "$HLS_DIR"
rsync -a --delete \
  --exclude '.env' \
  --exclude '.env.*' \
  --exclude '*.pem' \
  "$SCRIPT_DIR/" "$RTC_LIVE/"

# ─── 3) secrets (generate once; hostnames refresh on every run) ──────────────
# Secrets stay put so TURN/SFU credentials never rotate under clients. Host /
# IP / TLS dir keys are rewritten so a domain migration (omnilive.online →
# zevolive.com) takes effect on the next deploy without hand-editing .env.
set_rtc_env() {
  local key="$1" val="$2"
  if grep -qE "^${key}=" "$ENV_FILE" 2>/dev/null; then
    sed -i "s|^${key}=.*|${key}=${val}|" "$ENV_FILE"
  else
    printf '%s=%s\n' "$key" "$val" >> "$ENV_FILE"
  fi
}

umask 077
if [ ! -s "$ENV_FILE" ]; then
  echo "==> writing ${ENV_FILE} (first run)"
  cat > "$ENV_FILE" <<EOF
RTC_PUBLIC_IP=${PUBLIC_IP}
RTC_TURN_HOST=${TURN_HOST}
RTC_SFU_HOST=${SFU_HOST}
RTC_TURN_SECRET=$(openssl rand -hex 32)
RTC_SFU_KEY=$(openssl rand -hex 16)
RTC_SFU_SECRET=$(openssl rand -hex 32)
RTC_TLS_DIR=${TLS_DIR}
RTC_HLS_DIR=${HLS_DIR}
EOF
  chmod 600 "$ENV_FILE"
else
  echo "==> refreshing hosts in ${ENV_FILE} (secrets kept)"
  set_rtc_env RTC_PUBLIC_IP "$PUBLIC_IP"
  set_rtc_env RTC_TURN_HOST "$TURN_HOST"
  set_rtc_env RTC_SFU_HOST "$SFU_HOST"
  set_rtc_env RTC_TLS_DIR "$TLS_DIR"
  set_rtc_env RTC_HLS_DIR "$HLS_DIR"
fi

# shellcheck disable=SC1090
set -a; . "$ENV_FILE"; set +a
# Prefer the hosts this run was asked for (branch defaults / env overrides)
# over whatever older values the file still held mid-migration.
TURN_HOST="${RTC_TURN_HOST:-$TURN_HOST}"
SFU_HOST="${RTC_SFU_HOST:-$SFU_HOST}"
PUBLIC_IP="${RTC_PUBLIC_IP:-$PUBLIC_IP}"
TLS_DIR="/etc/letsencrypt/live/${TURN_HOST}"

# ─── 4) Docker ───────────────────────────────────────────────────────────────
if ! command -v docker >/dev/null 2>&1; then
  echo "ERROR: docker not installed. Run: curl -fsSL https://get.docker.com | sh" >&2
  exit 1
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "ERROR: docker compose plugin missing." >&2
  exit 1
fi

# ─── 5) TLS for TURN (and shared by SFU nginx if same box) ───────────────────
# Ensure an HTTP :80 ACME site exists for the new hosts BEFORE certbot runs,
# even when the previous TLS block pointed at a missing cert path (domain
# migration). Without this, webroot challenges 404 and nginx -t stays broken.
ensure_acme_http() {
  local host="$1" site="/etc/nginx/sites-available/xani-acme-${1//./_}"
  mkdir -p /var/www/html
  cat > "$site" <<EOF
server {
    listen 80;
    listen [::]:80;
    server_name ${host};
    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 200 'ok'; add_header Content-Type text/plain; }
}
EOF
  ln -sfn "$site" "/etc/nginx/sites-enabled/$(basename "$site")"
}

# If nginx is currently invalid because ssl paths were rewritten to a host
# that has no cert yet, point them at any still-present omnilive cert so
# nginx -t can pass long enough for certbot to run.
for f in /etc/nginx/sites-available/xani-identity \
         /etc/nginx/sites-available/xani-admin \
         /etc/nginx/sites-available/xani-sfu; do
  [ -f "$f" ] || continue
  if [ -f /etc/letsencrypt/live/sfu.omnilive.online/fullchain.pem ]; then
    sed -i 's|/etc/letsencrypt/live/sfu\.zevolive\.com/|/etc/letsencrypt/live/sfu.omnilive.online/|g' "$f"
  fi
  if [ -f /etc/letsencrypt/live/api.omnilive.online/fullchain.pem ]; then
    sed -i 's|/etc/letsencrypt/live/api\.zevolive\.com/|/etc/letsencrypt/live/api.omnilive.online/|g' "$f"
  fi
  if [ -f /etc/letsencrypt/live/admin.omnilive.online/fullchain.pem ]; then
    sed -i 's|/etc/letsencrypt/live/admin\.zevolive\.com/|/etc/letsencrypt/live/admin.omnilive.online/|g' "$f"
  fi
done

if [ ! -f "${TLS_DIR}/fullchain.pem" ] || [ ! -f "${TLS_DIR}/privkey.pem" ]; then
  echo "==> certbot for ${TURN_HOST} and ${SFU_HOST}"
  if ! command -v certbot >/dev/null 2>&1; then
    DEBIAN_FRONTEND=noninteractive apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq certbot python3-certbot-nginx
  fi
  ensure_acme_http "$TURN_HOST"
  ensure_acme_http "$SFU_HOST"
  if nginx -t; then
    systemctl reload nginx
  else
    echo "WARN: nginx -t still failing before certbot; trying standalone." >&2
  fi
  # Prefer nginx plugin when config is valid; else webroot; else standalone.
  if nginx -t >/dev/null 2>&1; then
    certbot certonly --nginx -d "$TURN_HOST" -d "$SFU_HOST" \
      --non-interactive --agree-tos --register-unsafely-without-email \
      || certbot certonly --webroot -w /var/www/html \
           -d "$TURN_HOST" -d "$SFU_HOST" \
           --non-interactive --agree-tos --register-unsafely-without-email \
      || true
  else
    systemctl stop nginx 2>/dev/null || true
    certbot certonly --standalone \
      -d "$TURN_HOST" -d "$SFU_HOST" \
      --non-interactive --agree-tos --register-unsafely-without-email || true
    systemctl start nginx 2>/dev/null || true
  fi
fi
if [ ! -f "${TLS_DIR}/fullchain.pem" ]; then
  # Fall back to the previous brand's cert so nginx can load while DNS/ACME settle.
  if [ -f /etc/letsencrypt/live/turn.omnilive.online/fullchain.pem ]; then
    TLS_DIR="/etc/letsencrypt/live/turn.omnilive.online"
    echo "WARN: using temporary TLS from turn.omnilive.online — re-run after DNS for ${TURN_HOST} propagates." >&2
  elif [ -f /etc/letsencrypt/live/sfu.omnilive.online/fullchain.pem ]; then
    TLS_DIR="/etc/letsencrypt/live/sfu.omnilive.online"
    echo "WARN: using temporary TLS from sfu.omnilive.online — re-run after DNS for ${TURN_HOST} propagates." >&2
  else
    echo "ERROR: no cert at ${TLS_DIR}. Issue one, then re-run." >&2
    echo "  certbot certonly --nginx -d ${TURN_HOST} -d ${SFU_HOST}" >&2
    exit 1
  fi
fi

# If SFU has its own cert dir (certbot nginx mode often does), prefer it for nginx.
SFU_TLS="/etc/letsencrypt/live/${SFU_HOST}"
if [ ! -f "${SFU_TLS}/fullchain.pem" ]; then
  SFU_TLS="$TLS_DIR"
fi

# ─── 6) firewall ─────────────────────────────────────────────────────────────
if command -v ufw >/dev/null 2>&1; then
  ufw allow 3478/tcp comment 'xani-turn' || true
  ufw allow 3478/udp comment 'xani-turn' || true
  ufw allow 5349/tcp comment 'xani-turns' || true
  ufw allow 7880/tcp comment 'xani-sfu-local' || true
  ufw allow 7881/tcp comment 'xani-sfu-tcp' || true
  ufw allow 49152:65535/udp comment 'xani-turn-relay' || true
  ufw allow 50000:60000/udp comment 'xani-sfu-media' || true
fi

# ─── 7) nginx for wss://sfu.smilee.online → 127.0.0.1:7880 ───────────────────
# If another site already owns this hostname (e.g. smilee-webrtc), keep it and
# do not install a duplicate — nginx would ignore ours with "conflicting server name".
NGINX_SITE="/etc/nginx/sites-available/xani-sfu"
if command -v nginx >/dev/null 2>&1; then
  existing="$(
    grep -rlE "server_name[[:space:]]+${SFU_HOST}([[:space:;]]|$)" \
      /etc/nginx/sites-enabled /etc/nginx/conf.d 2>/dev/null \
      | grep -vE '/xani-sfu$' || true
  )"
  if [ -n "$existing" ]; then
    echo "==> nginx: ${SFU_HOST} already served by:"
    echo "$existing" | sed 's/^/    /'
    echo "    leaving it alone (remove /etc/nginx/sites-enabled/xani-sfu if present)"
    rm -f /etc/nginx/sites-enabled/xani-sfu
    # Keep sites-available copy for reference, but do not enable it.
  else
    echo "==> nginx ${SFU_HOST} → 127.0.0.1:7880"
    cat > "$NGINX_SITE" <<EOF
# Managed by infra/rtc/deploy.sh — wss:// for LiveKit.
map \$http_upgrade \$connection_upgrade {
    default upgrade;
    ''      close;
}

server {
    listen 80;
    listen [::]:80;
    server_name ${SFU_HOST};
    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 301 https://\$host\$request_uri; }
}

server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name ${SFU_HOST};

    ssl_certificate     ${SFU_TLS}/fullchain.pem;
    ssl_certificate_key ${SFU_TLS}/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;

    # LiveKit websocket + HTTP (health is GET /).
    location / {
        proxy_http_version 1.1;
        proxy_set_header Host              \$host;
        proxy_set_header X-Real-IP         \$remote_addr;
        proxy_set_header X-Forwarded-For   \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade           \$http_upgrade;
        proxy_set_header Connection        \$connection_upgrade;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_pass http://127.0.0.1:7880;
    }
}
EOF
    ln -sfn "$NGINX_SITE" /etc/nginx/sites-enabled/xani-sfu
  fi
  if nginx -t; then
    systemctl reload nginx
  else
    echo "WARN: nginx -t failed; not reloading." >&2
  fi
else
  echo "WARN: nginx not installed — phones need wss:// on 443. Install nginx and re-run." >&2
fi

# ─── 8) bring containers up ──────────────────────────────────────────────────
echo "==> docker compose up"
(
  cd "$RTC_LIVE"
  docker compose --env-file "$ENV_FILE" pull
  docker compose --env-file "$ENV_FILE" up -d
)

# ─── 9) install one-word command ─────────────────────────────────────────────
cat > /usr/local/bin/xani-rtc-deploy <<EOF
#!/usr/bin/env bash
exec bash "${GIT_ROOT}/infra/rtc/deploy.sh" "\$@"
EOF
chmod 755 /usr/local/bin/xani-rtc-deploy

# ─── 10) verify ──────────────────────────────────────────────────────────────
echo
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}' | grep -E 'NAMES|xani-' || docker ps
echo
sleep 2
if curl -fsS --max-time 3 "http://127.0.0.1:7880/" >/dev/null 2>&1; then
  echo "OK  SFU local  http://127.0.0.1:7880/"
else
  echo "WARN: SFU not answering on 7880 yet — check: docker logs xani-sfu" >&2
fi
if curl -fsSk --max-time 5 "https://${SFU_HOST}/" >/dev/null 2>&1; then
  echo "OK  SFU public https://${SFU_HOST}/"
else
  echo "WARN: https://${SFU_HOST}/ not reachable yet (nginx / DNS / cert)." >&2
fi

echo
echo "Secrets live in ${ENV_FILE} (chmod 600)."
echo "Next: wire identity with the same secrets:"
echo "  sudo bash ${GIT_ROOT}/backend-services/dev/update-server.sh"
echo "  # or: sudo xani-deploy"
echo
echo "Next time RTC-only:  sudo xani-rtc-deploy"

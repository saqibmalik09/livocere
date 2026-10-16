#!/usr/bin/env bash
# xani-face sidecar install — Ubuntu 24.04. Idempotent; safe to re-run.
#
#   sudo bash /opt/xani/backend-services/face/install.sh
#
# Creates a venv, downloads the models (licences: MODELS.md), records/verifies
# SHA-256 pins, and installs the systemd unit on 127.0.0.1:7810.
set -euo pipefail

FACE_DIR="${FACE_DIR:-/opt/xani/backend-services/face}"
PORT="${FACE_PORT:-7810}"
VENV="$FACE_DIR/venv"
MODELS="$FACE_DIR/models"
PINS="$MODELS/MODELS.sha256"

YUNET_URL="https://github.com/opencv/opencv_zoo/raw/main/models/face_detection_yunet/face_detection_yunet_2023mar.onnx"
AURAFACE_URL="https://huggingface.co/fal/AuraFace-v1/resolve/main/glintr100.onnx"

mkdir -p "$MODELS"

fetch() { # fetch <url> <dest>
  local url="$1" dest="$2" name
  name="$(basename "$dest")"
  if [ ! -s "$dest" ]; then
    echo "==> downloading $name"
    curl -fL --retry 3 -o "$dest.tmp" "$url"
    mv "$dest.tmp" "$dest"
  fi
  local sum
  sum="$(sha256sum "$dest" | awk '{print $1}')"
  if [ -f "$PINS" ] && grep -q " $name\$" "$PINS"; then
    if ! grep -q "^$sum  $name\$" "$PINS"; then
      echo "ERROR: $name SHA-256 changed since first install — refusing." >&2
      echo "  pinned: $(grep " $name\$" "$PINS")" >&2
      echo "  actual: $sum  $name" >&2
      exit 1
    fi
  else
    echo "$sum  $name" >> "$PINS"
    echo "==> pinned $name $sum"
  fi
}

fetch "$YUNET_URL" "$MODELS/yunet.onnx"
fetch "$AURAFACE_URL" "$MODELS/auraface.onnx"
# Optional anti-spoof model: place models/antispoof.onnx yourself (MODELS.md).

apt-get install -y --no-install-recommends python3-venv python3-pip >/dev/null

if [ ! -x "$VENV/bin/python" ]; then
  python3 -m venv "$VENV"
fi
"$VENV/bin/pip" install --quiet --upgrade pip
"$VENV/bin/pip" install --quiet -r "$FACE_DIR/requirements.txt"

id xani >/dev/null 2>&1 || useradd --system --home /opt/xani --shell /usr/sbin/nologin xani
chown -R xani:xani "$FACE_DIR"

cat > /etc/systemd/system/xani-face.service <<EOF
[Unit]
Description=Xani face verification sidecar
After=network.target

[Service]
Type=simple
User=xani
Group=xani
WorkingDirectory=${FACE_DIR}
Environment=FACE_MODEL_DIR=${MODELS}
ExecStart=${VENV}/bin/uvicorn app:app --host 127.0.0.1 --port ${PORT} --workers 2
Restart=on-failure
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now xani-face

sleep 1
curl -fsS "http://127.0.0.1:${PORT}/healthz" && echo && echo "xani-face OK on 127.0.0.1:${PORT}"
echo "Set FACE_SVC_URL=http://127.0.0.1:${PORT} in the identity .env, then flip face.enabled in the dashboard."

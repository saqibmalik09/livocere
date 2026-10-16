#!/usr/bin/env bash
# Thin alias — same as update-server.sh (identity + face sidecar + admin-web).
# Always invoke via bash (no +x needed).
#   cd ~/Xani && git pull --ff-only && sudo bash backend-services/dev/deploy.sh
#   # or after first successful update-server.sh:
#   sudo xani-deploy
DIR="$(cd "$(dirname "$0")" && pwd)"
exec bash "$DIR/update-server.sh" "$@"

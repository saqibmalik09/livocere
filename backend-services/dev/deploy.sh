#!/usr/bin/env bash
# Thin alias — same as update-server.sh. Always invoke via bash (no +x needed).
#   sudo bash /root/Xani/backend-services/dev/deploy.sh
DIR="$(cd "$(dirname "$0")" && pwd)"
exec bash "$DIR/update-server.sh" "$@"

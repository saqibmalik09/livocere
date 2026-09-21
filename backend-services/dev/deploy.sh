#!/usr/bin/env bash
# Thin alias — same as update-server.sh.
#   sudo bash /root/Xani/backend-services/dev/deploy.sh
exec "$(cd "$(dirname "$0")" && pwd)/update-server.sh" "$@"

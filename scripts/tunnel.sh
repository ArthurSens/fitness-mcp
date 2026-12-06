#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
if [[ ! -f .tunnel.env ]]; then
  echo 'Execute bash scripts/configure-tunnel.sh antes de iniciar.' >&2
  exit 1
fi
exec docker compose --env-file .tunnel.env -f compose.yaml -f compose.tunnel.yaml "$@"

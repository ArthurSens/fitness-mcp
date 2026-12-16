#!/bin/sh
set -eu
umask 077
case "${1:-tunnel}" in
  local)
    shift
    exec fitness-mcp "$@"
    ;;
  tunnel|doctor)
    mode="${1:-tunnel}"
    : "${CONTROL_PLANE_TUNNEL_ID:?Defina CONTROL_PLANE_TUNNEL_ID}"
    test -s /run/secrets/tunnel_api_key || { echo 'Chave runtime do túnel ausente.' >&2; exit 1; }
    tunnel-client init --force --sample sample_mcp_stdio_local \
      --profile fitness --profile-dir /tmp/fitness-tunnel \
      --tunnel-id "$CONTROL_PLANE_TUNNEL_ID" \
      --control-plane-api-key-ref file:/run/secrets/tunnel_api_key \
      --health-listen-addr 0.0.0.0:8080 \
      --mcp-command "env -u CONTROL_PLANE_API_KEY -u OPENAI_API_KEY fitness-mcp" >/dev/null
    if [ "$mode" = doctor ]; then
      exec tunnel-client doctor --profile fitness --profile-dir /tmp/fitness-tunnel --health.listen-addr 127.0.0.1:0 --explain
    fi
    exec tunnel-client run --profile fitness --profile-dir /tmp/fitness-tunnel
    ;;
  *) exec "$@" ;;
esac

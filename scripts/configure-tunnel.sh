#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
umask 077
tunnel_id="${1:-}"
key_file="${2:-$PWD/.secrets/tunnel_api_key}"
if [[ -z "$tunnel_id" ]]; then
  printf 'Tunnel ID do Fitness: '
  IFS= read -r tunnel_id
fi
if [[ ! "$tunnel_id" =~ ^tunnel_[a-z0-9]{32}$ ]]; then
  echo 'Tunnel ID inválido.' >&2
  exit 1
fi
if [[ ! -s "$key_file" ]]; then
  if [[ $# -ge 2 ]]; then
    echo 'Arquivo da chave runtime não existe ou está vazio.' >&2
    exit 1
  fi
  mkdir -p .secrets
  chmod 700 .secrets
  printf 'Chave runtime OpenAI (entrada oculta): '
  IFS= read -rs tunnel_key
  printf '\n'
  if [[ -z "$tunnel_key" || "$tunnel_key" == *[[:space:]]* ]]; then
    echo 'Chave vazia ou com espaços.' >&2
    exit 1
  fi
  printf '%s' "$tunnel_key" > "$key_file"
  chmod 600 "$key_file"
  unset tunnel_key
fi
# Serialize only metadata and a file reference; never the credential value.
python3 - "$tunnel_id" "$key_file" <<'PY'
import json,sys
from pathlib import Path
key=Path(sys.argv[2]).resolve()
Path('.tunnel.env').write_text('CONTROL_PLANE_TUNNEL_ID='+sys.argv[1]+'\nTUNNEL_API_KEY_FILE='+json.dumps(str(key))+'\n')
Path('.tunnel.env').chmod(0o600)
PY
echo 'Configuração salva. Execute: bash scripts/tunnel.sh up --build -d'

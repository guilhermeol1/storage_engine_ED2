#!/usr/bin/env bash
# Uso: ./run.sh --data-dir CAMINHO --input CAMINHO --output CAMINHO
# Compila o engine em bin/engine e roda o workload.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN="$ROOT/bin/engine"

if ! command -v go >/dev/null 2>&1; then
    echo "erro: Go não encontrado no PATH (é necessário Go >= 1.18, ver README.md)" >&2
    exit 1
fi

# sem HOME, o Go precisa de um lugar para o cache
if [ -z "${GOCACHE:-}" ] && [ -z "${HOME:-}" ] && [ -z "${XDG_CACHE_HOME:-}" ]; then
    export GOCACHE="$ROOT/.gocache"
fi

(cd "$ROOT" && go build -o "$BIN" ./src/cmd/engine) >&2

exec "$BIN" run "$@"

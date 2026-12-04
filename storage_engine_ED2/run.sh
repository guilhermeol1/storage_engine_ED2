#!/usr/bin/env bash
# Contrato de execução:
#   ./run.sh --data-dir CAMINHO --input CAMINHO --output CAMINHO
#
# 1. Compila o engine (Go >= 1.18) em ./bin/engine. O "go build" é
#    incremental: só recompila se o código mudou.
# 2. Executa o workload. O diretório de dados é criado se não existir e é
#    reaproveitado entre execuções com o mesmo --data-dir.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN="$ROOT/bin/engine"

if ! command -v go >/dev/null 2>&1; then
    echo "erro: Go não encontrado no PATH (é necessário Go >= 1.18, ver README.md)" >&2
    exit 1
fi

# Em ambientes sem HOME definido o Go não tem onde guardar o cache de build.
if [ -z "${GOCACHE:-}" ] && [ -z "${HOME:-}" ] && [ -z "${XDG_CACHE_HOME:-}" ]; then
    export GOCACHE="$ROOT/.gocache"
fi

(cd "$ROOT" && go build -o "$BIN" ./src/cmd/engine) >&2

exec "$BIN" run "$@"

#!/usr/bin/env bash
# Roda todos os testes do grupo a partir da raiz do projeto:
#   1. testes automatizados em Go (tests/engine_test.go);
#   2. workloads do grupo via run.sh, em sequência no mesmo diretório de dados;
#   3. workloads públicos da disciplina via run.sh, do mesmo jeito.
# Os passos 2 e 3 usam o verificador oficial scripts/check_results.py.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PYTHON=""
for candidate in python3 python; do
    if "$candidate" -c "import sys; sys.exit(sys.version_info < (3, 8))" >/dev/null 2>&1; then
        PYTHON="$candidate"; break
    fi
done
if [ -z "$PYTHON" ]; then
    echo "erro: Python 3.8+ não encontrado (necessário para scripts/check_results.py)" >&2
    exit 1
fi
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "== 1. testes automatizados (go test)"
go test ./tests/ -count=1

# run_pair NOME DIR_DOS_WORKLOADS PREFIXO_SETUP PREFIXO_RESTART
run_pair() {
    local name="$1" dir="$2" setup="$3" restart="$4"
    local data="$TMP/data-$name"
    echo "== $name: $setup (diretório de dados vazio)"
    bash ./run.sh --data-dir "$data" --input "$dir/$setup.jsonl" --output "$TMP/$name-setup.jsonl"
    "$PYTHON" scripts/check_results.py "$dir/$setup.expected.jsonl" "$TMP/$name-setup.jsonl"
    echo "== $name: $restart (novo processo, mesmo diretório de dados)"
    bash ./run.sh --data-dir "$data" --input "$dir/$restart.jsonl" --output "$TMP/$name-restart.jsonl"
    "$PYTHON" scripts/check_results.py "$dir/$restart.expected.jsonl" "$TMP/$name-restart.jsonl"
}

echo "== 2. workloads do grupo"
run_pair grupo tests/workloads grupo-setup grupo-restart

echo "== 3. workloads públicos"
run_pair publico workloads/public persistence-setup persistence-restart

echo
echo "Todos os testes passaram."

# storage-engine — Entrega 1 (Persistent Storage Engine)

## Estrutura

```
cmd/engine/main.go          -> CLI (init, run, verify, describe)
internal/storage/record.go  -> serialização binária de cada registro + checksum
internal/storage/file.go    -> escrita append-only e leitura do arquivo de dados
internal/index/memindex.go  -> interface Index + implementação em memória (map)
internal/engine/engine.go   -> Put/Get/Delete/Scan + reconstrução do índice no boot
internal/protocol/workload.go -> parsing do workload.jsonl e escrita do results.jsonl
```

## Build

```
go build -o engine ./cmd/engine
```

## Uso

```
./engine init   --data-dir ./data
./engine run    --data-dir ./data --input workload.jsonl --output results.jsonl
./engine verify --data-dir ./data
./engine describe
```

## Testando persistência manualmente

```
./engine init --data-dir ./data
echo '{"id":1,"op":"put","key":91,"value":"abc"}' > w.jsonl
echo '{"id":2,"op":"get","key":91}' >> w.jsonl
./engine run --data-dir ./data --input w.jsonl --output r.jsonl
cat r.jsonl

# simula reinício do processo: não precisa fazer nada especial,
# o próximo "run" já reabre o arquivo e reconstrói o índice sozinho
echo '{"id":3,"op":"get","key":91}' > w2.jsonl
./engine run --data-dir ./data --input w2.jsonl --output r2.jsonl
cat r2.jsonl   # deve continuar retornando "abc"
```

## O que falta para completar a Entrega 1

- [ ] Testes automatizados (ex: `go test ./...`) cobrindo put/get/delete/scan e reinício
- [ ] Teste de recuperação após crash "de verdade" (ex: matar o processo no meio de um `run` grande e conferir que `verify` ainda passa)
- [ ] Documentar, no relatório, a decisão de usar append-only + índice em memória e por quê
- [ ] Medir uso de memória com datasets maiores que a RAM disponível (ainda não é o foco da Entrega 1, mas vale já anotar o comportamento atual)

## Pensando na Entrega 2

Quando forem implementar o índice em disco (B+ Tree, hashing extensível etc.),
criem um novo tipo em `internal/index/` que implemente a interface `Index`
definida em `memindex.go`. `engine.go` não deve precisar mudar além de trocar
qual implementação é instanciada em `Open()`.

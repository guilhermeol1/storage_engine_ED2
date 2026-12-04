# Persistent Storage Engine — Estrutura de Dados II

Mecanismo de armazenamento chave-valor persistente (*storage engine*),
desenvolvido para o trabalho semestral *Adaptive Storage Engine Challenge*
(Estrutura de Dados II, 2026/2).

O engine guarda pares `(chave uint64, valor de tamanho variável)` em arquivos
próprios, recebe as operações `PUT`, `GET`, `DELETE` e `VERIFY` em JSON Lines
e mantém os dados após o programa ser encerrado e iniciado de novo.

## Integrantes

- Guilherme Oliveira Figueiredo
- Maria Eduarda Oliveira de Amorim Meneses

## Linguagem e pré-requisitos

| Ferramenta | Versão | Para quê |
|---|---|---|
| Go | **1.18 ou superior** (desenvolvido e testado com Go 1.27.2) | compilar o engine e rodar os testes automatizados |
| Bash | qualquer versão recente | executar `run.sh` e `tests/run_tests.sh` |
| Python | 3.8 ou superior | apenas para o verificador `scripts/check_results.py` |

O projeto usa **somente a biblioteca padrão do Go**: não há dependências
externas para baixar. Nenhum SGBD ou storage engine pronto é utilizado.

Instalação do Go no Linux (Ubuntu/Debian):

```bash
sudo apt-get install -y golang-go     # ou: https://go.dev/doc/install
go version                            # deve mostrar go1.18 ou superior
```

## Como executar

Contrato de execução da disciplina:

```bash
./run.sh --data-dir CAMINHO --input CAMINHO --output CAMINHO
```

O `run.sh` faz duas coisas:

1. **Compila** o engine com `go build -o bin/engine ./src/cmd/engine`. A
   compilação é incremental: a primeira execução leva alguns segundos e as
   seguintes só recompilam se o código mudar.
2. **Executa** o workload: lê as operações de `--input` em ordem e grava uma
   resposta JSON por operação em `--output`. O diretório de `--data-dir` é
   criado se não existir e é reaproveitado entre execuções.

> Se o arquivo perder a permissão de execução ao ser extraído do `.zip`, use
> `chmod +x run.sh` ou rode `bash run.sh ...`.

### Validação pública

Os dois workloads públicos rodam em sequência, no mesmo diretório de dados,
em dois processos separados:

```bash
./run.sh --data-dir ./data-publica --input workloads/public/persistence-setup.jsonl --output setup-results.jsonl
python3 scripts/check_results.py workloads/public/persistence-setup.expected.jsonl setup-results.jsonl

./run.sh --data-dir ./data-publica --input workloads/public/persistence-restart.jsonl --output restart-results.jsonl
python3 scripts/check_results.py workloads/public/persistence-restart.expected.jsonl restart-results.jsonl
```

Saída esperada: `PASS: 8 respostas conferidas.` e `PASS: 5 respostas conferidas.`

## Como rodar os testes do grupo

Tudo de uma vez (testes em Go + workloads do grupo + workloads públicos):

```bash
bash tests/run_tests.sh
```

Só os testes automatizados em Go, com o nome de cada teste:

```bash
go test ./tests/ -v
```

O que os testes cobrem:

| Teste | O que verifica |
|---|---|
| `TestPutGetOverwrite` | inserção, busca e sobrescrita de valores |
| `TestDeleteAndReinsert` | remoção, remoção de chave inexistente e reinserção |
| `TestVariableSizeValuesAndExtremeKeys` | valor vazio, 1 byte, ~300 KB, acentos e emoji; chaves `0` e `18446744073709551615` |
| `TestPersistenceAcrossRestart` | dados, sobrescritas e remoções continuam valendo após fechar e reabrir |
| `TestManyKeysAcrossSeveralRestarts` | 5.000 chaves, 3 reinícios seguidos, com remoções, seguidos de `Verify` |
| `TestVerifyDetectsCorruption` | um byte alterado no arquivo é detectado, com erro claro e sem modificar o arquivo |
| `TestIncompleteTailIsDiscarded` | um registro incompleto no final é descartado e as escritas seguintes persistem |
| `TestProtocolErrorsKeepOneResponsePerLine` | JSON inválido, tipos errados, campos ausentes e operação desconhecida geram `status: "error"` com `message`, e o processamento continua |
| `TestGroupWorkloadsInSequence` | `tests/workloads/grupo-setup.jsonl` e depois `grupo-restart.jsonl`, no mesmo diretório |
| `TestPublicWorkloadsInSequence` | os workloads públicos da disciplina, do mesmo jeito |

## Protocolo (JSON Lines)

Uma operação por linha de entrada e exatamente uma resposta por operação, na
mesma ordem e com o mesmo `id`.

| Operação | Entrada | Respostas possíveis |
|---|---|---|
| PUT | `{"id":1,"op":"put","key":91,"value":"abc"}` | `{"id":1,"status":"ok"}` |
| GET | `{"id":2,"op":"get","key":91}` | `{"id":2,"status":"ok","value":"abc"}` ou `{"id":2,"status":"not_found"}` |
| DELETE | `{"id":3,"op":"delete","key":91}` | `{"id":3,"status":"ok"}` ou `{"id":3,"status":"not_found"}` |
| VERIFY | `{"id":4,"op":"verify"}` | `{"id":4,"status":"ok"}` |

Qualquer falha gera `{"id": ..., "status": "error", "message": "..."}`. Isso
inclui chave negativa ou não inteira, `value` ausente ou que não seja string,
operação desconhecida e linha que não é JSON (nesse caso, `id` é `null` se
não puder ser lido). Uma linha com erro **não interrompe** as demais. Linhas
em branco são ignoradas.

## Arquitetura

```
run.sh                       -> compila e executa o engine (contrato da disciplina)
src/cmd/engine/main.go       -> CLI: run, verify, init, describe
src/protocol/workload.go     -> leitura do JSONL, validação dos campos, escrita das respostas
src/engine/engine.go         -> Put / Get / Delete / Verify e reconstrução do índice ao abrir
src/index/memindex.go        -> interface Index + implementação (chave -> offset no arquivo)
src/storage/record.go        -> formato binário de um registro + checksum CRC32
src/storage/file.go          -> arquivo de dados append-only
tests/                       -> testes do grupo (Go + workloads JSONL + run_tests.sh)
workloads/public/, scripts/  -> workload público e verificador fornecidos pela disciplina
documentacao/                -> relatório (report.tex / report.pdf, modelo IEEE)
```

A organização é um **log append-only com índice**:

- **Todos os valores ficam em disco**, no arquivo `data.log`. Cada `PUT` ou
  `DELETE` acrescenta um registro novo ao final do arquivo. Nada é
  sobrescrito no lugar.
- **O índice** guarda, para cada chave viva, o *offset* (posição em bytes) do
  registro mais recente dela em `data.log`. Um `GET` consulta o índice e faz
  uma única leitura no disco, na posição indicada.
- **Sobrescrita:** o novo registro vai para o final e o índice passa a apontar
  para ele. A versão antiga fica no arquivo, mas não é mais alcançável.
- **Remoção:** é gravado um registro *tombstone* (marca de remoção) e a chave
  sai do índice. Uma reinserção posterior é só um novo `PUT`.
- **Reinicialização:** ao abrir, o engine lê `data.log` do início ao fim e
  reconstrói o índice. O último registro de cada chave vence e um tombstone
  remove a chave.

O engine só acessa o índice pela interface `Index`. Trocar a estrutura (por
exemplo, por um hash extensível ou uma B+ Tree em disco) não exige mudar o
restante do código.

## Formato dos arquivos persistentes

O diretório de dados contém um único arquivo, `data.log`, formado por
registros gravados um após o outro, sem cabeçalho global. Formato de cada
registro (*little-endian*):

| Campo | Tamanho | Conteúdo |
|---|---|---|
| `Key` | 8 bytes | chave (`uint64`) |
| `Deleted` | 1 byte | `0` = registro ativo, `1` = tombstone (remoção) |
| `ValueLen` | 4 bytes | tamanho do valor em bytes (`0` em tombstones) |
| `Value` | `ValueLen` bytes | valor (texto UTF-8) |
| `Checksum` | 4 bytes | CRC32 (IEEE) de todos os campos anteriores |

Exemplo: `PUT(91, "abc")` ocupa 8 + 1 + 4 + 3 + 4 = **20 bytes** no arquivo.

## Persistência e integridade

- As escritas vão direto para o arquivo, sem cache próprio em memória. No
  encerramento normal, o arquivo é sincronizado com o disco (`fsync`) antes de
  fechar.
- **Integridade na abertura:**
  - um registro incompleto no final do arquivo (escrita interrompida) é
    descartado e o arquivo é cortado no último registro válido;
  - um registro com checksum inválido no meio do arquivo faz o engine
    **recusar a abertura** com mensagem clara, sem alterar o arquivo.
- **VERIFY** relê o arquivo inteiro e confere:
  1. o checksum de todos os registros;
  2. se o arquivo termina exatamente no fim do último registro;
  3. se o índice aponta, para cada chave viva, exatamente para o registro
     mais recente dela, sem chaves a mais ou a menos.

  Também pode ser chamado pela linha de comando:
  `bin/engine verify --data-dir CAMINHO`.

## Limitações conhecidas

- **Índice em memória:** os valores ficam sempre em disco, mas o índice
  (chave → offset) é mantido em RAM, algumas dezenas de bytes por chave viva.
  Datasets com valores grandes ocupam pouca memória. Datasets com um número
  muito grande de chaves podem ficar limitados pela memória disponível.
- **O arquivo só cresce:** versões antigas e tombstones não são removidos,
  porque não há compactação. Um workload com muitas sobrescritas gera um
  `data.log` maior que os dados vivos.
- **Abertura proporcional ao tamanho do log:** a cada execução, o arquivo
  inteiro é lido para reconstruir o índice.
- **Sem garantia de recuperação após crash** (fora do escopo desta edição):
  não há `fsync` a cada operação. Ainda assim, um registro final incompleto é
  detectado e descartado na próxima abertura.
- Valores devem ser strings JSON e têm limite de 64 MiB cada.
- Um único processo por diretório de dados: não há trava contra dois
  processos abertos sobre o mesmo `--data-dir`.

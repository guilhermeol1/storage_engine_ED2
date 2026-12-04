// Testes automatizados do grupo. Rodar a partir da raiz do projeto:
//
//	go test ./tests/ -v
package tests

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"storage-engine/src/engine"
	"storage-engine/src/protocol"
)

// ---------------------------------------------------------------- helpers

func open(t *testing.T, dir string) *engine.Engine {
	t.Helper()
	e, err := engine.Open(dir)
	if err != nil {
		t.Fatalf("Open(%s): %v", dir, err)
	}
	return e
}

func mustPut(t *testing.T, e *engine.Engine, key uint64, value string) {
	t.Helper()
	if err := e.Put(key, []byte(value)); err != nil {
		t.Fatalf("Put(%d): %v", key, err)
	}
}

func expectValue(t *testing.T, e *engine.Engine, key uint64, want string) {
	t.Helper()
	got, err := e.Get(key)
	if err != nil {
		t.Fatalf("Get(%d): erro inesperado %v", key, err)
	}
	if string(got) != want {
		t.Fatalf("Get(%d) = %q, esperado %q", key, truncate(string(got)), truncate(want))
	}
}

func expectNotFound(t *testing.T, e *engine.Engine, key uint64) {
	t.Helper()
	if _, err := e.Get(key); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("Get(%d): esperado not_found, veio %v", key, err)
	}
}

func truncate(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

// ---------------------------------------------------------- PUT/GET/DELETE

func TestPutGetOverwrite(t *testing.T) {
	e := open(t, t.TempDir())
	defer e.Close()

	expectNotFound(t, e, 1)
	mustPut(t, e, 1, "a")
	expectValue(t, e, 1, "a")
	mustPut(t, e, 1, "b") // sobrescrita
	expectValue(t, e, 1, "b")
	mustPut(t, e, 2, "c")
	expectValue(t, e, 1, "b")
	expectValue(t, e, 2, "c")
}

func TestDeleteAndReinsert(t *testing.T) {
	e := open(t, t.TempDir())
	defer e.Close()

	mustPut(t, e, 10, "v1")
	if err := e.Delete(10); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	expectNotFound(t, e, 10)

	if err := e.Delete(10); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("Delete de chave já removida: esperado not_found, veio %v", err)
	}
	if err := e.Delete(12345); !errors.Is(err, engine.ErrNotFound) {
		t.Fatalf("Delete de chave inexistente: esperado not_found, veio %v", err)
	}

	mustPut(t, e, 10, "v2") // reinserção
	expectValue(t, e, 10, "v2")
}

func TestVariableSizeValuesAndExtremeKeys(t *testing.T) {
	e := open(t, t.TempDir())
	defer e.Close()

	values := map[uint64]string{
		0:                    "chave zero",
		1:                    "",
		2:                    "x",
		3:                    strings.Repeat("abc", 100000), // ~300 KB
		4:                    "acentuação, 日本語 e emoji 🚀",
		18446744073709551615: "maior uint64",
	}
	for k, v := range values {
		mustPut(t, e, k, v)
	}
	for k, v := range values {
		expectValue(t, e, k, v)
	}
}

// ---------------------------------------------------------- persistência

func TestPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()

	e := open(t, dir)
	mustPut(t, e, 1, "um")
	mustPut(t, e, 2, "dois")
	mustPut(t, e, 2, "dois-v2") // sobrescrita
	mustPut(t, e, 3, "tres")
	if err := e.Delete(3); err != nil { // remoção
		t.Fatal(err)
	}
	mustPut(t, e, 4, "quatro")
	if err := e.Delete(4); err != nil {
		t.Fatal(err)
	}
	mustPut(t, e, 4, "quatro-v2") // reinserção
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}

	// "Reinicia" o engine: novo Open no mesmo diretório.
	e = open(t, dir)
	defer e.Close()
	expectValue(t, e, 1, "um")
	expectValue(t, e, 2, "dois-v2")
	expectNotFound(t, e, 3)
	expectValue(t, e, 4, "quatro-v2")
	if err := e.Verify(); err != nil {
		t.Fatalf("Verify após reinício: %v", err)
	}
}

func TestManyKeysAcrossSeveralRestarts(t *testing.T) {
	dir := t.TempDir()
	const n = 5000

	for round := 0; round < 3; round++ {
		e := open(t, dir)
		for k := uint64(0); k < n; k++ {
			mustPut(t, e, k, valueFor(k, round))
		}
		// remove as chaves múltiplas de 7 nesta rodada
		for k := uint64(0); k < n; k += 7 {
			if err := e.Delete(k); err != nil {
				t.Fatal(err)
			}
		}
		e.Close()

		e = open(t, dir)
		for k := uint64(0); k < n; k++ {
			if k%7 == 0 {
				expectNotFound(t, e, k)
			} else {
				expectValue(t, e, k, valueFor(k, round))
			}
		}
		if err := e.Verify(); err != nil {
			t.Fatalf("Verify (rodada %d): %v", round, err)
		}
		e.Close()
	}
}

func valueFor(k uint64, round int) string {
	return strings.Repeat("v", int(k%50)) + "-" + string(rune('A'+round))
}

// ---------------------------------------------------------- integridade

func TestVerifyDetectsCorruption(t *testing.T) {
	dir := t.TempDir()
	e := open(t, dir)
	mustPut(t, e, 1, "valor original")
	mustPut(t, e, 2, "outro valor")
	e.Close()

	// Corrompe 1 byte dentro do valor do primeiro registro.
	path := filepath.Join(dir, "data.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[15] ^= 0xFF
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	// O engine deve recusar abrir com erro claro, sem "consertar" em
	// silêncio nem apagar dados.
	_, err = engine.Open(dir)
	if err == nil || !strings.Contains(err.Error(), "corrompido") {
		t.Fatalf("esperado erro de corrupção ao abrir, veio %v", err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(after, data) {
		t.Fatal("o engine alterou um arquivo corrompido; deveria só reportar o erro")
	}
}

func TestIncompleteTailIsDiscarded(t *testing.T) {
	dir := t.TempDir()
	e := open(t, dir)
	mustPut(t, e, 1, "ok")
	e.Close()

	// Simula uma escrita interrompida: bytes soltos no final do arquivo.
	path := filepath.Join(dir, "data.log")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	f.Write([]byte{1, 2, 3, 4, 5})
	f.Close()

	e = open(t, dir)
	expectValue(t, e, 1, "ok")
	mustPut(t, e, 2, "depois do corte")
	if err := e.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	e.Close()

	e = open(t, dir)
	defer e.Close()
	expectValue(t, e, 2, "depois do corte")
}

// ---------------------------------------------------------- protocolo JSONL

// runWorkload executa um arquivo JSONL num engine recém-aberto (= um novo
// processo) e compara com o arquivo .expected.jsonl correspondente.
func runWorkload(t *testing.T, dir, input, expected string) {
	t.Helper()
	e := open(t, dir)
	in, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var out bytes.Buffer
	if err := protocol.Run(e, in, &out); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	compareResults(t, readLines(t, expected), splitLines(out.Bytes()))
}

func TestGroupWorkloadsInSequence(t *testing.T) {
	dir := t.TempDir()
	runWorkload(t, dir, "workloads/grupo-setup.jsonl", "workloads/grupo-setup.expected.jsonl")
	runWorkload(t, dir, "workloads/grupo-restart.jsonl", "workloads/grupo-restart.expected.jsonl")
}

// Os workloads públicos da disciplina, se estiverem no projeto.
func TestPublicWorkloadsInSequence(t *testing.T) {
	setup := "../workloads/public/persistence-setup.jsonl"
	if _, err := os.Stat(setup); err != nil {
		t.Skip("workloads públicos não encontrados em ../workloads/public")
	}
	dir := t.TempDir()
	runWorkload(t, dir, setup, "../workloads/public/persistence-setup.expected.jsonl")
	runWorkload(t, dir, "../workloads/public/persistence-restart.jsonl", "../workloads/public/persistence-restart.expected.jsonl")
}

func TestProtocolErrorsKeepOneResponsePerLine(t *testing.T) {
	e := open(t, t.TempDir())
	defer e.Close()

	input := strings.Join([]string{
		`{"id": 1, "op": "put", "key": 5, "value": "ok"}`,
		`isto não é json`,
		`{"id": 3, "op": "put", "key": "cinco", "value": "x"}`,
		`{"id": 4, "op": "put", "key": 5, "value": 123}`,
		`{"id": 5, "op": "get"}`,
		`{"id": 6, "op": "voar", "key": 5}`,
		``, // linha em branco: não é operação, não gera resposta
		`{"id": 7, "op": "get", "key": 5}`,
	}, "\n")

	var out bytes.Buffer
	if err := protocol.Run(e, strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := splitLines(out.Bytes())
	if len(lines) != 7 {
		t.Fatalf("esperadas 7 respostas, vieram %d:\n%s", len(lines), out.String())
	}

	wantStatus := []string{"ok", "error", "error", "error", "error", "error", "ok"}
	wantID := []string{"1", "null", "3", "4", "5", "6", "7"}
	for i, line := range lines {
		var r map[string]json.RawMessage
		if err := json.Unmarshal(line, &r); err != nil {
			t.Fatalf("resposta %d não é JSON: %s", i, line)
		}
		var status string
		json.Unmarshal(r["status"], &status)
		if status != wantStatus[i] || string(r["id"]) != wantID[i] {
			t.Errorf("resposta %d = %s; esperado id=%s status=%s", i, line, wantID[i], wantStatus[i])
		}
		if status == "error" {
			var msg string
			json.Unmarshal(r["message"], &msg)
			if msg == "" {
				t.Errorf("resposta %d de erro sem campo message: %s", i, line)
			}
		}
	}
}

// ---------------------------------------------------------- comparação

func readLines(t *testing.T, path string) [][]byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return splitLines(data)
}

func splitLines(data []byte) [][]byte {
	var lines [][]byte
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		if l := bytes.TrimSpace(sc.Bytes()); len(l) > 0 {
			lines = append(lines, append([]byte(nil), l...))
		}
	}
	return lines
}

// compareResults compara resposta por resposta. Para status "error" só o
// status é comparado: o texto da mensagem é livre.
func compareResults(t *testing.T, want, got [][]byte) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("esperadas %d respostas, vieram %d", len(want), len(got))
	}
	for i := range want {
		var w, g map[string]any
		if err := json.Unmarshal(want[i], &w); err != nil {
			t.Fatalf("expected linha %d inválida: %v", i+1, err)
		}
		if err := json.Unmarshal(got[i], &g); err != nil {
			t.Fatalf("resposta linha %d inválida: %s", i+1, got[i])
		}
		if w["status"] == "error" {
			delete(w, "message")
			delete(g, "message")
		}
		wj, _ := json.Marshal(w)
		gj, _ := json.Marshal(g)
		if !bytes.Equal(wj, gj) {
			t.Errorf("linha %d:\n  esperado %s\n  obtido   %s", i+1, truncate(string(wj)), truncate(string(gj)))
		}
	}
}

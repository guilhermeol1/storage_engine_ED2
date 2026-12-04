package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"storage-engine/src/engine"
)

// Request espelha uma linha do workload de entrada. Os campos ficam como
// json.RawMessage para que um campo com tipo errado (ex: key negativa ou
// value numérico) gere uma resposta de erro para AQUELA operação, mantendo
// o id, em vez de abortar o processamento do arquivo inteiro.
type Request struct {
	ID    json.RawMessage `json:"id"`
	Op    string          `json:"op"`
	Key   json.RawMessage `json:"key"`
	Value json.RawMessage `json:"value"`
}

// Response espelha uma linha do arquivo de saída.
type Response struct {
	ID      json.RawMessage `json:"id"`     // devolvido exatamente como veio na entrada
	Status  string          `json:"status"` // "ok", "not_found" ou "error"
	Value   *string         `json:"value,omitempty"`
	Message string          `json:"message,omitempty"`
}

// Run lê o workload linha a linha de `input`, executa cada operação no
// engine, em ordem, e escreve exatamente uma resposta JSON por operação em
// `output`. Linhas em branco são ignoradas (não são operações).
//
// Só retorna erro se não for possível ler a entrada ou escrever a saída;
// erros de uma operação viram {"status":"error","message":...}.
func Run(e *engine.Engine, input io.Reader, output io.Writer) error {
	// bufio.Reader (e não Scanner) para não ter limite de tamanho de linha:
	// valores podem ser grandes.
	reader := bufio.NewReaderSize(input, 1<<20)
	writer := bufio.NewWriter(output)

	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)

	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil && readErr != io.EOF {
			return fmt.Errorf("falha ao ler o workload: %w", readErr)
		}

		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			resp := handleLine(e, line)
			if err := encoder.Encode(resp); err != nil {
				return fmt.Errorf("falha ao escrever o resultado: %w", err)
			}
		}

		if readErr == io.EOF {
			break
		}
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("falha ao escrever o resultado: %w", err)
	}
	return nil
}

func handleLine(e *engine.Engine, line []byte) Response {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return Response{ID: extractID(line), Status: "error", Message: "linha não é um objeto JSON válido: " + err.Error()}
	}
	if len(req.ID) == 0 {
		req.ID = json.RawMessage("null")
	}
	return handle(e, req)
}

// extractID tenta recuperar o id de uma linha que não pôde ser decodificada
// como request (por exemplo, porque algum campo tem tipo inesperado).
func extractID(line []byte) json.RawMessage {
	var probe map[string]json.RawMessage
	if json.Unmarshal(line, &probe) == nil {
		if id, ok := probe["id"]; ok {
			return id
		}
	}
	return json.RawMessage("null")
}

func errorResp(id json.RawMessage, format string, args ...any) Response {
	return Response{ID: id, Status: "error", Message: fmt.Sprintf(format, args...)}
}

func handle(e *engine.Engine, req Request) Response {
	op := strings.ToLower(strings.TrimSpace(req.Op))

	switch op {
	case "put":
		key, err := parseKey(req.Key)
		if err != nil {
			return errorResp(req.ID, "put: %v", err)
		}
		value, err := parseValue(req.Value)
		if err != nil {
			return errorResp(req.ID, "put: %v", err)
		}
		if err := e.Put(key, []byte(value)); err != nil {
			return errorResp(req.ID, "put: %v", err)
		}
		return Response{ID: req.ID, Status: "ok"}

	case "get":
		key, err := parseKey(req.Key)
		if err != nil {
			return errorResp(req.ID, "get: %v", err)
		}
		value, err := e.Get(key)
		if errors.Is(err, engine.ErrNotFound) {
			return Response{ID: req.ID, Status: "not_found"}
		}
		if err != nil {
			return errorResp(req.ID, "get: %v", err)
		}
		v := string(value)
		return Response{ID: req.ID, Status: "ok", Value: &v}

	case "delete":
		key, err := parseKey(req.Key)
		if err != nil {
			return errorResp(req.ID, "delete: %v", err)
		}
		err = e.Delete(key)
		if errors.Is(err, engine.ErrNotFound) {
			return Response{ID: req.ID, Status: "not_found"}
		}
		if err != nil {
			return errorResp(req.ID, "delete: %v", err)
		}
		return Response{ID: req.ID, Status: "ok"}

	case "verify":
		if err := e.Verify(); err != nil {
			return errorResp(req.ID, "%v", err)
		}
		return Response{ID: req.ID, Status: "ok"}

	case "":
		return errorResp(req.ID, "campo \"op\" ausente")

	default:
		return errorResp(req.ID, "operação desconhecida: %q", req.Op)
	}
}

// parseKey exige que a chave seja um inteiro JSON no intervalo de uint64.
// Decodificar direto para uint64 (e não para float64) preserva chaves
// grandes como 18446744073709551615 sem perda de precisão.
func parseKey(raw json.RawMessage) (uint64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("campo \"key\" ausente")
	}
	var key uint64
	if err := json.Unmarshal(raw, &key); err != nil {
		return 0, fmt.Errorf("campo \"key\" deve ser um inteiro entre 0 e 18446744073709551615, recebido %s", raw)
	}
	return key, nil
}

func parseValue(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", errors.New("campo \"value\" ausente")
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("campo \"value\" deve ser uma string, recebido %s", truncate(raw, 40))
	}
	return value, nil
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

package protocol

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"

	"storage-engine/internal/engine"
)

// Request espelha uma linha do workload.jsonl de entrada.
// Os campos são ponteiros/omitempty porque cada "op" usa um subconjunto
// diferente deles (put usa key+value, scan usa start+end, etc).
type Request struct {
	ID    int64   `json:"id"`
	Op    string  `json:"op"`
	Key   *uint64 `json:"key,omitempty"`
	Value *string `json:"value,omitempty"`
	Start *uint64 `json:"start,omitempty"`
	End   *uint64 `json:"end,omitempty"`
}

type ScanRecord struct {
	Key   uint64 `json:"key"`
	Value string `json:"value"`
}

// Response espelha uma linha do results.jsonl de saída.
type Response struct {
	ID      int64        `json:"id"`
	Status  string       `json:"status"` // "ok", "not_found", "error"
	Value   *string      `json:"value,omitempty"`
	Records []ScanRecord `json:"records,omitempty"`
	Error   string       `json:"error,omitempty"`
}

// Run lê o workload linha a linha de `input`, executa cada operação no
// engine e escreve a resposta correspondente em `output`, também em JSON
// Lines. Uma linha de input vira exatamente uma linha de output, na ordem
// em que foi processada (o "id" é o que liga pedido e resposta).
func Run(e *engine.Engine, input io.Reader, output io.Writer) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024) // linhas podem ser grandes (valores grandes)
	writer := bufio.NewWriter(output)
	defer writer.Flush()

	encoder := json.NewEncoder(writer)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var req Request
		if err := json.Unmarshal(line, &req); err != nil {
			return err
		}

		resp := handle(e, req)
		if err := encoder.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func handle(e *engine.Engine, req Request) Response {
	switch req.Op {
	case "put":
		if req.Key == nil || req.Value == nil {
			return Response{ID: req.ID, Status: "error", Error: "put requer key e value"}
		}
		if err := e.Put(*req.Key, []byte(*req.Value)); err != nil {
			return Response{ID: req.ID, Status: "error", Error: err.Error()}
		}
		return Response{ID: req.ID, Status: "ok"}

	case "get":
		if req.Key == nil {
			return Response{ID: req.ID, Status: "error", Error: "get requer key"}
		}
		value, err := e.Get(*req.Key)
		if errors.Is(err, engine.ErrNotFound) {
			return Response{ID: req.ID, Status: "not_found"}
		}
		if err != nil {
			return Response{ID: req.ID, Status: "error", Error: err.Error()}
		}
		v := string(value)
		return Response{ID: req.ID, Status: "ok", Value: &v}

	case "delete":
		if req.Key == nil {
			return Response{ID: req.ID, Status: "error", Error: "delete requer key"}
		}
		err := e.Delete(*req.Key)
		if errors.Is(err, engine.ErrNotFound) {
			return Response{ID: req.ID, Status: "not_found"}
		}
		if err != nil {
			return Response{ID: req.ID, Status: "error", Error: err.Error()}
		}
		return Response{ID: req.ID, Status: "ok"}

	case "scan":
		if req.Start == nil || req.End == nil {
			return Response{ID: req.ID, Status: "error", Error: "scan requer start e end"}
		}
		results, err := e.Scan(*req.Start, *req.End)
		if err != nil {
			return Response{ID: req.ID, Status: "error", Error: err.Error()}
		}
		records := make([]ScanRecord, 0, len(results))
		for _, r := range results {
			records = append(records, ScanRecord{Key: r.Key, Value: string(r.Value)})
		}
		return Response{ID: req.ID, Status: "ok", Records: records}

	default:
		return Response{ID: req.ID, Status: "error", Error: "operação desconhecida: " + req.Op}
	}
}

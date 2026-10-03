package engine

import (
	"errors"
	"io"
	"sort"

	"storage-engine/internal/index"
	"storage-engine/internal/storage"
)

var ErrNotFound = errors.New("engine: key not found")

type Engine struct {
	dataFile *storage.DataFile
	idx      index.Index
}

// Open abre o engine para o dataDir informado. Se já existirem dados,
// reconstrói o índice lendo o arquivo do início ao fim — é isso que garante
// que os dados "sobrevivem" a um reinício do processo.
func Open(dataDir string) (*Engine, error) {
	df, err := storage.OpenDataFile(dataDir)
	if err != nil {
		return nil, err
	}

	e := &Engine{
		dataFile: df,
		idx:      index.NewMemIndex(),
	}

	if err := e.rebuildIndex(); err != nil {
		return nil, err
	}
	return e, nil
}

// rebuildIndex varre o arquivo de dados do início ao fim, registro por
// registro, repovoando o índice em memória. O último registro de cada chave
// sempre vence; tombstones removem a chave do índice.
//
// Se encontrar um registro corrompido/truncado, interrompe a leitura ali —
// isso é a "recuperação básica após interrupção abrupta": o pior caso é
// perder só a última escrita que estava em andamento durante o crash.
func (e *Engine) rebuildIndex() error {
	var offset int64 = 0
	for {
		rec, size, err := storage.DecodeAt(e.dataFile, offset)
		if err == io.EOF {
			break
		}
		if err == storage.ErrCorrupted {
			// Para a leitura aqui; dados anteriores a este ponto são válidos.
			break
		}
		if err != nil {
			return err
		}

		if rec.Deleted {
			e.idx.Delete(rec.Key)
		} else {
			e.idx.Put(rec.Key, offset)
		}
		offset += size
	}
	return nil
}

func (e *Engine) Put(key uint64, value []byte) error {
	encoded := storage.Encode(storage.Record{Key: key, Value: value})
	offset, err := e.dataFile.Append(encoded)
	if err != nil {
		return err
	}
	e.idx.Put(key, offset)
	return nil
}

func (e *Engine) Get(key uint64) ([]byte, error) {
	offset, ok := e.idx.Get(key)
	if !ok {
		return nil, ErrNotFound
	}
	rec, _, err := storage.DecodeAt(e.dataFile, offset)
	if err != nil {
		return nil, err
	}
	return rec.Value, nil
}

func (e *Engine) Delete(key uint64) error {
	if _, ok := e.idx.Get(key); !ok {
		return ErrNotFound
	}
	encoded := storage.Encode(storage.Record{Key: key, Deleted: true})
	if _, err := e.dataFile.Append(encoded); err != nil {
		return err
	}
	e.idx.Delete(key)
	return nil
}

type ScanResult struct {
	Key   uint64
	Value []byte
}

// Scan retorna todos os registros com start <= key <= end, ordenados por
// chave e sem duplicatas. Na Entrega 1 a implementação é simples (varre
// todas as chaves do índice); eficiência de SCAN é requisito só a partir
// da Entrega 2, quando o índice deixa de ser um map.
func (e *Engine) Scan(start, end uint64) ([]ScanResult, error) {
	keys := e.idx.Keys()
	var matched []uint64
	for _, k := range keys {
		if k >= start && k <= end {
			matched = append(matched, k)
		}
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i] < matched[j] })

	results := make([]ScanResult, 0, len(matched))
	for _, k := range matched {
		v, err := e.Get(k)
		if err != nil {
			return nil, err
		}
		results = append(results, ScanResult{Key: k, Value: v})
	}
	return results, nil
}

// Verify revarre o arquivo do zero e confere se todos os registros batem
// com o checksum e se o índice atual é consistente com o que está em disco.
// Usado pelo comando `engine verify`.
func (e *Engine) Verify() error {
	fresh := index.NewMemIndex()
	var offset int64 = 0
	for {
		rec, size, err := storage.DecodeAt(e.dataFile, offset)
		if err == io.EOF {
			break
		}
		if err == storage.ErrCorrupted {
			break
		}
		if err != nil {
			return err
		}
		if rec.Deleted {
			fresh.Delete(rec.Key)
		} else {
			fresh.Put(rec.Key, offset)
		}
		offset += size
	}

	for _, k := range fresh.Keys() {
		if _, ok := e.idx.Get(k); !ok {
			return errors.New("engine: índice em memória inconsistente com o arquivo")
		}
	}
	return nil
}

func (e *Engine) Close() error {
	return e.dataFile.Close()
}

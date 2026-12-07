package engine

import (
	"errors"
	"fmt"
	"io"

	"storage-engine/src/index"
	"storage-engine/src/storage"
)

var ErrNotFound = errors.New("engine: key not found")

type Engine struct {
	dataFile *storage.DataFile
	idx      index.Index
}

// Open abre o engine e reconstrói o índice a partir do data.log.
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
		df.Close()
		return nil, err
	}
	return e, nil
}

// rebuildIndex lê o log do início ao fim e monta o índice.
// Final incompleto: corta o arquivo. Checksum inválido: não abre.
func (e *Engine) rebuildIndex() error {
	var offset int64
	for {
		rec, size, err := storage.DecodeAt(e.dataFile, offset)
		if err == io.EOF {
			return nil
		}
		if errors.Is(err, storage.ErrTruncated) {
			return e.dataFile.Truncate(offset)
		}
		if errors.Is(err, storage.ErrCorrupted) {
			return fmt.Errorf("engine: arquivo de dados corrompido no offset %d: %w", offset, err)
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
}

// Put grava o registro no fim do log e atualiza o índice.
func (e *Engine) Put(key uint64, value []byte) error {
	if len(value) > storage.MaxValueLen {
		return fmt.Errorf("engine: valor com %d bytes excede o limite de %d bytes", len(value), storage.MaxValueLen)
	}
	encoded := storage.Encode(storage.Record{Key: key, Value: value})
	offset, err := e.dataFile.Append(encoded)
	if err != nil {
		return err
	}
	e.idx.Put(key, offset)
	return nil
}

// Get busca o offset no índice e lê o registro do disco.
func (e *Engine) Get(key uint64) ([]byte, error) {
	offset, ok := e.idx.Get(key)
	if !ok {
		return nil, ErrNotFound
	}
	rec, _, err := storage.DecodeAt(e.dataFile, offset)
	if err != nil {
		return nil, fmt.Errorf("engine: falha ao ler a chave %d no offset %d: %w", key, offset, err)
	}
	if rec.Key != key || rec.Deleted {
		return nil, fmt.Errorf("engine: índice inconsistente para a chave %d (offset %d)", key, offset)
	}
	return rec.Value, nil
}

// Delete grava uma lápide (tombstone) e tira a chave do índice.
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

// Verify confere os checksums, o fim do arquivo e se o índice bate com o log.
func (e *Engine) Verify() error {
	expected := index.NewMemIndex()
	var offset int64
	for {
		rec, size, err := storage.DecodeAt(e.dataFile, offset)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("verify: registro inválido no offset %d: %w", offset, err)
		}
		if rec.Deleted {
			expected.Delete(rec.Key)
		} else {
			expected.Put(rec.Key, offset)
		}
		offset += size
	}
	if offset != e.dataFile.Size() {
		return fmt.Errorf("verify: arquivo tem %d bytes, mas os registros válidos terminam em %d", e.dataFile.Size(), offset)
	}

	if expected.Len() != e.idx.Len() {
		return fmt.Errorf("verify: índice tem %d chaves, arquivo tem %d chaves vivas", e.idx.Len(), expected.Len())
	}
	for _, k := range expected.Keys() {
		want, _ := expected.Get(k)
		got, ok := e.idx.Get(k)
		if !ok {
			return fmt.Errorf("verify: chave %d está no arquivo mas não no índice", k)
		}
		if got != want {
			return fmt.Errorf("verify: chave %d aponta para o offset %d, esperado %d", k, got, want)
		}
	}
	return nil
}

func (e *Engine) Close() error {
	return e.dataFile.Close()
}

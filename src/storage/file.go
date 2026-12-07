package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

const dataFileName = "data.log"

// DataFile é o arquivo de dados (só recebe escritas no fim).
type DataFile struct {
	f    *os.File
	size int64 // onde o próximo registro vai ser escrito
}

// OpenDataFile abre ou cria o data.log.
func OpenDataFile(dataDir string) (*DataFile, error) {
	if dataDir == "" {
		return nil, fmt.Errorf("storage: --data-dir não informado")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: não foi possível criar o diretório de dados %q: %w", dataDir, err)
	}
	path := filepath.Join(dataDir, dataFileName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("storage: não foi possível abrir %q: %w", path, err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &DataFile{f: f, size: st.Size()}, nil
}

// Append escreve no fim do arquivo e devolve o offset do registro.
// Sem fsync aqui, só no Close.
func (d *DataFile) Append(encoded []byte) (int64, error) {
	offset := d.size
	n, err := d.f.WriteAt(encoded, offset)
	if err != nil {
		return 0, fmt.Errorf("storage: falha ao escrever no arquivo de dados: %w", err)
	}
	d.size += int64(n)
	return offset, nil
}

// ReadAt é usado pelo DecodeAt.
func (d *DataFile) ReadAt(p []byte, off int64) (int, error) {
	return d.f.ReadAt(p, off)
}

// Size é o tamanho atual do arquivo em bytes.
func (d *DataFile) Size() int64 { return d.size }

// Truncate corta o arquivo (descarta um final incompleto).
func (d *DataFile) Truncate(size int64) error {
	if err := d.f.Truncate(size); err != nil {
		return fmt.Errorf("storage: falha ao truncar o arquivo de dados: %w", err)
	}
	d.size = size
	return nil
}

// Close sincroniza com o disco e fecha.
func (d *DataFile) Close() error {
	if err := d.f.Sync(); err != nil {
		d.f.Close()
		return fmt.Errorf("storage: falha ao sincronizar o arquivo de dados: %w", err)
	}
	return d.f.Close()
}

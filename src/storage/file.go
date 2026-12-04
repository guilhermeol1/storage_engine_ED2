package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

const dataFileName = "data.log"

// DataFile encapsula o arquivo append-only em disco.
type DataFile struct {
	f    *os.File
	size int64 // tamanho lógico do arquivo = offset onde o próximo registro será escrito
}

// OpenDataFile abre (ou cria) o arquivo de dados dentro de dataDir.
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

// Append escreve um registro já serializado no final do arquivo e devolve o
// offset onde ele começou (é esse offset que entra no índice).
//
// Não chamamos Sync() a cada escrita: recuperação após crash não é requisito
// desta edição, e o fsync por operação deixaria workloads grandes muito
// lentos. O Sync() acontece no Close(), no encerramento normal do processo.
func (d *DataFile) Append(encoded []byte) (int64, error) {
	offset := d.size
	n, err := d.f.WriteAt(encoded, offset)
	if err != nil {
		return 0, fmt.Errorf("storage: falha ao escrever no arquivo de dados: %w", err)
	}
	d.size += int64(n)
	return offset, nil
}

// ReadAt expõe o arquivo como io.ReaderAt para o storage.DecodeAt.
func (d *DataFile) ReadAt(p []byte, off int64) (int, error) {
	return d.f.ReadAt(p, off)
}

// Size devolve o tamanho atual do arquivo de dados em bytes.
func (d *DataFile) Size() int64 { return d.size }

// Truncate corta o arquivo em `size` bytes. Usado na abertura para descartar
// um registro final incompleto, para que as próximas escritas não fiquem
// "escondidas" atrás de bytes inválidos.
func (d *DataFile) Truncate(size int64) error {
	if err := d.f.Truncate(size); err != nil {
		return fmt.Errorf("storage: falha ao truncar o arquivo de dados: %w", err)
	}
	d.size = size
	return nil
}

// Close força os dados para o disco e fecha o arquivo.
func (d *DataFile) Close() error {
	if err := d.f.Sync(); err != nil {
		d.f.Close()
		return fmt.Errorf("storage: falha ao sincronizar o arquivo de dados: %w", err)
	}
	return d.f.Close()
}

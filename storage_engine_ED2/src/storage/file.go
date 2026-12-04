package storage

import (
	"io"
	"os"
	"path/filepath"
)

const dataFileName = "data.log"

// DataFile encapsula o arquivo append-only em disco.
type DataFile struct {
	f *os.File
}

// OpenDataFile abre (ou cria) o arquivo de dados dentro de dataDir.
func OpenDataFile(dataDir string) (*DataFile, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, dataFileName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	return &DataFile{f: f}, nil
}

// Append escreve um registro já serializado no final do arquivo e devolve o
// offset onde ele começou a ser escrito (é esse offset que entra no índice).
// Sync() é chamado para garantir que os bytes realmente foram para o disco
// antes de reportar sucesso — isso é o que torna a operação sobrevivente a
// um crash logo em seguida.
func (d *DataFile) Append(encoded []byte) (offset int64, err error) {
	offset, err = d.f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if _, err := d.f.Write(encoded); err != nil {
		return 0, err
	}
	if err := d.f.Sync(); err != nil {
		return 0, err
	}
	return offset, nil
}

// ReadAt expõe o arquivo como io.ReaderAt para o storage.DecodeAt.
func (d *DataFile) ReadAt(p []byte, off int64) (int, error) {
	return d.f.ReadAt(p, off)
}

func (d *DataFile) Close() error {
	return d.f.Close()
}

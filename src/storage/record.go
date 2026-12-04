package storage

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
)

// Formato de cada registro em disco (little-endian):
//
//	[8 bytes]  Key        uint64
//	[1 byte]   Deleted    0 = ativo, 1 = tombstone
//	[4 bytes]  ValueLen   uint32 (tamanho do Value, 0 se Deleted)
//	[N bytes]  Value
//	[4 bytes]  Checksum   CRC32 de (Key + Deleted + ValueLen + Value)
//
// O Checksum no final permite detectar registros truncados/corrompidos
// (ex: processo morto no meio de uma escrita).
const (
	headerSize = 8 + 1 + 4 // Key + Deleted + ValueLen
	footerSize = 4         // Checksum

	// MaxValueLen limita o tamanho de um valor. Além de evitar valores
	// absurdos, protege a leitura: se um ValueLen corrompido disser "4 GB",
	// tratamos como registro corrompido em vez de tentar alocar essa memória.
	MaxValueLen = 64 << 20 // 64 MiB
)

type Record struct {
	Key     uint64
	Deleted bool
	Value   []byte
}

// Encode serializa o Record para bytes, prontos para escrever no arquivo.
func Encode(rec Record) []byte {
	valueLen := uint32(len(rec.Value))
	buf := make([]byte, headerSize+len(rec.Value)+footerSize)

	binary.LittleEndian.PutUint64(buf[0:8], rec.Key)
	if rec.Deleted {
		buf[8] = 1
	} else {
		buf[8] = 0
	}
	binary.LittleEndian.PutUint32(buf[9:13], valueLen)
	copy(buf[headerSize:headerSize+len(rec.Value)], rec.Value)

	checksum := crc32.ChecksumIEEE(buf[:headerSize+len(rec.Value)])
	binary.LittleEndian.PutUint32(buf[headerSize+len(rec.Value):], checksum)

	return buf
}

// DecodeAt lê um único registro a partir de um io.ReaderAt, começando em offset.
// Retorna o registro, o número total de bytes que ele ocupa em disco (para o
// chamador avançar o offset) e um erro.
//
// Retorna ErrTruncated se o arquivo terminar no meio do registro e
// ErrCorrupted se o checksum não bater.
func DecodeAt(r io.ReaderAt, offset int64) (Record, int64, error) {
	header := make([]byte, headerSize)
	n, err := r.ReadAt(header, offset)
	if err == io.EOF && n == 0 {
		return Record{}, 0, io.EOF
	}
	if n < headerSize {
		return Record{}, 0, ErrTruncated
	}

	key := binary.LittleEndian.Uint64(header[0:8])
	deleted := header[8] == 1
	valueLen := binary.LittleEndian.Uint32(header[9:13])
	if valueLen > MaxValueLen || header[8] > 1 {
		return Record{}, 0, ErrCorrupted
	}

	totalSize := int64(headerSize) + int64(valueLen) + int64(footerSize)
	full := make([]byte, totalSize)
	n, err = r.ReadAt(full, offset)
	if err != nil && err != io.EOF {
		return Record{}, 0, err
	}
	if int64(n) < totalSize {
		// Registro incompleto: a última escrita foi interrompida antes de
		// terminar (ex: processo morto no meio da escrita).
		return Record{}, 0, ErrTruncated
	}

	value := full[headerSize : headerSize+int(valueLen)]
	storedChecksum := binary.LittleEndian.Uint32(full[headerSize+int(valueLen):])
	computed := crc32.ChecksumIEEE(full[:headerSize+int(valueLen)])

	if storedChecksum != computed {
		return Record{}, 0, ErrCorrupted
	}

	rec := Record{
		Key:     key,
		Deleted: deleted,
		Value:   append([]byte(nil), value...),
	}
	return rec, totalSize, nil
}

var (
	// ErrCorrupted: o registro está inteiro no arquivo, mas o conteúdo não
	// bate com o checksum (ou o cabeçalho tem valores impossíveis).
	ErrCorrupted = errors.New("storage: registro corrompido (checksum inválido)")

	// ErrTruncated: o arquivo acaba no meio de um registro.
	ErrTruncated = errors.New("storage: registro incompleto no final do arquivo")
)

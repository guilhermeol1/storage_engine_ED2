package index

// Index guarda, para cada chave, o offset do registro mais recente no data.log.
type Index interface {
	// offset da chave e se ela existe
	Get(key uint64) (offset int64, ok bool)

	// salva ou atualiza o offset da chave
	Put(key uint64, offset int64)

	// remove a chave
	Delete(key uint64)

	// quantidade de chaves
	Len() int

	// todas as chaves (usado pelo Verify)
	Keys() []uint64
}

// MemIndex é o índice em memória, usando map.
type MemIndex struct {
	m map[uint64]int64
}

func NewMemIndex() *MemIndex {
	return &MemIndex{m: make(map[uint64]int64)}
}

func (idx *MemIndex) Get(key uint64) (int64, bool) {
	offset, ok := idx.m[key]
	return offset, ok
}

func (idx *MemIndex) Put(key uint64, offset int64) {
	idx.m[key] = offset
}

func (idx *MemIndex) Delete(key uint64) {
	delete(idx.m, key)
}

func (idx *MemIndex) Len() int { return len(idx.m) }

func (idx *MemIndex) Keys() []uint64 {
	keys := make([]uint64, 0, len(idx.m))
	for k := range idx.m {
		keys = append(keys, k)
	}
	return keys
}

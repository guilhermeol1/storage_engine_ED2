package index

// Index é a interface que qualquer estrutura de índice precisa cumprir.
// Na Entrega 1, MemIndex (um map simples) é suficiente. Na Entrega 2, basta
// criar outro tipo (ex: BPlusTreeIndex) que implemente esta mesma interface
// — engine.go não precisa mudar nada.
type Index interface {
	// Get retorna o offset no arquivo de dados onde o registro mais
	// recente da chave está, e se a chave existe (e não foi deletada).
	Get(key uint64) (offset int64, ok bool)

	// Put registra/atualiza o offset do registro mais recente de uma chave.
	Put(key uint64, offset int64)

	// Delete remove a chave do índice.
	Delete(key uint64)

	// Keys retorna todas as chaves presentes no índice.
	// Usado pelo Scan — na Entrega 1 não precisa ser eficiente nem ordenado,
	// já que o próprio engine ordena o resultado antes de responder.
	Keys() []uint64
}

// MemIndex é um índice simples em memória (map). Precisa ser reconstruído
// inteiro toda vez que o engine é reaberto — ver engine.rebuildIndex().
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

func (idx *MemIndex) Keys() []uint64 {
	keys := make([]uint64, 0, len(idx.m))
	for k := range idx.m {
		keys = append(keys, k)
	}
	return keys
}

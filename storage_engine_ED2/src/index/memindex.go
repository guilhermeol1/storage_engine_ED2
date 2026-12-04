package index

// Index é a interface que qualquer estrutura de índice precisa cumprir.
// O engine só conversa com o índice por esta interface, então trocar a
// implementação (map em memória, hash em disco, B+ Tree...) não exige mudar
// engine.go além da linha que instancia o índice em Open().
type Index interface {
	// Get retorna o offset no arquivo de dados onde está o registro mais
	// recente da chave, e se a chave existe (e não foi deletada).
	Get(key uint64) (offset int64, ok bool)

	// Put registra/atualiza o offset do registro mais recente de uma chave.
	Put(key uint64, offset int64)

	// Delete remove a chave do índice.
	Delete(key uint64)

	// Len retorna quantas chaves vivas existem no índice.
	Len() int

	// Keys retorna todas as chaves presentes no índice, em qualquer ordem.
	// Usado apenas pelo Verify.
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

func (idx *MemIndex) Len() int { return len(idx.m) }

func (idx *MemIndex) Keys() []uint64 {
	keys := make([]uint64, 0, len(idx.m))
	for k := range idx.m {
		keys = append(keys, k)
	}
	return keys
}

package explain

import "sync"

// textMemoMax bounds the answers one memo keeps. Past it the memo starts
// over: the texts of the failures at hand fill it again in one solve.
const textMemoMax = 4096

// textMemo remembers what a pure reading of a text answered. Every row of
// the table asks the same questions of the same error line, and a storm
// solves the same lines again on each of its steps; the patterns behind
// the answers cost far more than the lookup.
type textMemo[K comparable, V any] struct {
	mu   sync.Mutex
	seen map[K]V
}

// of is the answer for key, read now or before.
func (m *textMemo[K, V]) of(key K, read func(K) V) V {
	m.mu.Lock()
	answer, ok := m.seen[key]
	m.mu.Unlock()
	if ok {
		return answer
	}
	answer = read(key)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil || len(m.seen) >= textMemoMax {
		m.seen = make(map[K]V)
	}
	m.seen[key] = answer
	return answer
}

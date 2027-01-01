package inventory

import "sync"

// nameIndex counts the records, present or tombstones, whose name pick
// selects (Options.IndexName), so KnowsName answers without walking the
// model. It has its own lock: redaction asks it from any goroutine,
// also one that may hold the model's lock. Only the model writes it,
// under its own lock, so the order is always the model's lock first.
type nameIndex struct {
	mu     sync.RWMutex
	pick   func(string) bool
	counts map[string]int
}

// newNameIndex is the index of the names pick selects, nil without
// pick: a nil index knows no name and costs nothing.
func newNameIndex(pick func(string) bool) *nameIndex {
	if pick == nil {
		return nil
	}
	return &nameIndex{pick: pick, counts: map[string]int{}}
}

func (x *nameIndex) add(name string) {
	if x == nil || !x.pick(name) {
		return
	}
	x.mu.Lock()
	x.counts[name]++
	x.mu.Unlock()
}

func (x *nameIndex) remove(name string) {
	if x == nil {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if n := x.counts[name]; n > 1 {
		x.counts[name] = n - 1
	} else {
		delete(x.counts, name)
	}
}

func (x *nameIndex) has(name string) bool {
	if x == nil {
		return false
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.counts[name] > 0
}

// KnowsName reports whether a record of the model, a present entity or
// a tombstone, has name, among the names Options.IndexName selects.
// Safe to call from any goroutine, also while holding the model's lock.
func (m *Model) KnowsName(name string) bool {
	return m.names.has(name)
}

// dropRecord deletes a record and unindexes its name. The caller holds
// the lock.
func (m *Model) dropRecord(id EntityID) {
	delete(m.records, id)
	m.names.remove(id.Name)
}

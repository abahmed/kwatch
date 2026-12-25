package delivery

import (
	"context"
)

// VerifyAll checks every provider and returns the failures by name.
func (m *Manager) VerifyAll(ctx context.Context) map[string]error {
	result := make(map[string]error)
	m.mu.Lock()
	generation := m.currentGenerationLocked()
	providers := make([]providerEntry, 0)
	if generation != nil {
		providers = make([]providerEntry, 0, len(generation.order))
		for _, name := range generation.order {
			providers = append(providers, generation.entries[name])
		}
	}
	m.mu.Unlock()
	for _, entry := range providers {
		if v, ok := entry.provider.(Verifier); ok {
			result[entry.label()] = v.Verify(ctx)
		} else {
			result[entry.label()] = nil // no verifier = skip
		}
	}
	return result
}

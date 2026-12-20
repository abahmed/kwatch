package issues

import (
	"context"

	"github.com/abahmed/kwatch/internal/delivery/transport"
)

// confirm adds the fix confirmation as one comment on the incident's
// issue. It only ever comments: it never creates an issue, never
// reopens a closed one, and does nothing for an incident whose issue is
// not known (or cannot be addressed). Comments are allowed on a closed
// issue, which is where a recovered incident's issue is.
func (m *Map) confirm(
	ctx context.Context, tracker Tracker, key, id, body string,
) error {
	if id == "" || id == untracked || m.hasConfirmed(key) {
		return nil
	}
	err := tracker.Comment(ctx, id, body)
	if err != nil && !transport.IsNotFound(err) {
		return err
	}
	m.markConfirmed(key)
	return nil
}

func (m *Map) hasConfirmed(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, done := m.confirmed[key]
	return done
}

func (m *Map) markConfirmed(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.confirmed[key] = struct{}{}
}

package scenarios

import "testing"

// TestDeletionHeldIsAStuckDeletion keeps the deletionHeld label honest:
// a scenario may carry it only when its first message is its root's own
// stuck deletion, one that began while kwatch watched. Any other first
// message is measured by the page and notify gates.
func TestDeletionHeldIsAStuckDeletion(t *testing.T) {
	for _, s := range library() {
		e := s.expect
		if !e.DeletionHeld {
			continue
		}
		log, _, result := replayScenario(t, labelledDir, e.Name)
		m, ok := timeToFirstMessage(e.Name, log, result)
		switch {
		case !ok:
			t.Errorf("%s is labelled deletionHeld but sends no "+
				"notify or page message", e.Name)
		case !m.stuckDeletion:
			t.Errorf("%s is labelled deletionHeld but its first "+
				"message is not a stuck deletion that began while "+
				"kwatch watched", e.Name)
		}
	}
}

// The check tells a stuck deletion kwatch saw begin from one that was
// already stuck when it started watching, and from any other failure.
func TestStuckDeletionSinceTellsTheDeletionGraceApart(t *testing.T) {
	for name, want := range map[string]bool{
		"claim-deleting-beside-own-crash": true,
		"claim-stuck-deleting":            false,
		"bad-rollout":                     false,
	} {
		log, _, result := replayScenario(t, labelledDir, name)
		m, ok := timeToFirstMessage(name, log, result)
		if !ok || m.stuckDeletion != want {
			t.Errorf("%s: stuck deletion %v, want %v", name,
				m.stuckDeletion, want)
		}
	}
}

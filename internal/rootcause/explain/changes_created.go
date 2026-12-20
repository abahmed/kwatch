package explain

import "github.com/abahmed/kwatch/internal/inventory"

// createdToFail reports the creation of root when root reports its own
// failure in a condition: a tool object that says why it fails (an order
// a certificate authority refused) failed for that, not for having been
// made. Its creation is no change made to it: neither a cause nor proof
// of one, and a restart, which sees only the object, would not know it.
func (s Snapshot) createdToFail(
	root inventory.EntityID, change inventory.Change,
) bool {
	if !change.Created || change.Entity != root {
		return false
	}
	for _, f := range s.Findings[root] {
		if unhealthy(f) && !f.Symptom &&
			anyModeMatches(toolFailModes, f.Mode) {
			return true
		}
	}
	return false
}

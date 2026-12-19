package servicenow

import "testing"

// The fix confirmation is one comment on the incident's issue (see
// issues.Map), so the tracker takes it.
func TestServiceNowTakesFixConfirmations(t *testing.T) {
	if !(&ServiceNow{}).TakesConfirmations() {
		t.Fatal("servicenow must take fix confirmations")
	}
}

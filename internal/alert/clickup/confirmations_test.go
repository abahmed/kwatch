package clickup

import "testing"

// The fix confirmation is one comment on the incident's issue (see
// issues.Map), so the tracker takes it.
func TestClickupTakesFixConfirmations(t *testing.T) {
	if !(&Clickup{}).TakesConfirmations() {
		t.Fatal("clickup must take fix confirmations")
	}
}

package jira

import "testing"

// The fix confirmation is one comment on the incident's issue (see
// issues.Map), so the tracker takes it.
func TestJiraTakesFixConfirmations(t *testing.T) {
	if !(&Jira{}).TakesConfirmations() {
		t.Fatal("jira must take fix confirmations")
	}
}

package github

import "testing"

// The fix confirmation is one comment on the incident's issue (see
// issues.Map), so the tracker takes it.
func TestGithubTakesFixConfirmations(t *testing.T) {
	if !(&Github{}).TakesConfirmations() {
		t.Fatal("github must take fix confirmations")
	}
}

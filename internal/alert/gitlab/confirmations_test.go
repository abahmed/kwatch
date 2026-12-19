package gitlab

import "testing"

// The fix confirmation is one comment on the incident's issue (see
// issues.Map), so the tracker takes it.
func TestGitlabTakesFixConfirmations(t *testing.T) {
	if !(&Gitlab{}).TakesConfirmations() {
		t.Fatal("gitlab must take fix confirmations")
	}
}

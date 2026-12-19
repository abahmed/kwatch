package gitea

import "testing"

// The fix confirmation is one comment on the incident's issue (see
// issues.Map), so the tracker takes it.
func TestGiteaTakesFixConfirmations(t *testing.T) {
	if !(&Gitea{}).TakesConfirmations() {
		t.Fatal("gitea must take fix confirmations")
	}
}

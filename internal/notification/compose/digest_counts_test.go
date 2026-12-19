package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// A problem that returned in the window is one the reader was already
// told: the lead counts it as still open, not as new, as the audit does.
func TestDigestLeadCountsAReturnAsStillOpen(t *testing.T) {
	now := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	back := podDecision("back", incident.Notify)
	back.Action, back.Reason = incident.Update, incident.ReasonFailingAgain
	fresh := podDecision("fresh", incident.Notify)

	only := Writer{}.Digest([]incident.Decision{back}, nil, nil, now)
	if !strings.Contains(only.Note, "one problem still open.") ||
		strings.Contains(only.Note, "new low-priority") {
		t.Errorf("a return must not read as new: %q", only.Note)
	}
	both := Writer{}.Digest(
		[]incident.Decision{back, fresh}, nil, nil, now)
	want := "one new low-priority problem and one problem still open."
	if !strings.Contains(both.Note, want) {
		t.Errorf("lead = %q, want %q", both.Note, want)
	}
	if got := NewProblems([]incident.Decision{back, fresh}); got != 1 {
		t.Errorf("NewProblems = %d, want 1", got)
	}
}

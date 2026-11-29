package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

// gaveUpJob is a new Job past its backoff limit whose two pods exited
// with code 1, and the decision that announces it with the Job's own
// creation among the recent changes.
func gaveUpJob() incident.Decision {
	job := inventory.CoreID(kube.KindJob, "batch", "migrate")
	gaveUp := detection.Finding{Entity: job,
		Reason: reasons.JobBackoffLimitExceeded, Severity: detection.Warning,
		Since: at(0, 40), Summary: "Job failed after 2 pod failures"}
	found := []detection.Finding{gaveUp}
	for _, name := range []string{"migrate-a/app", "migrate-b/app"} {
		found = append(found, detection.Finding{
			Entity: inventory.CoreID(kube.KindContainer, "batch", name),
			Reason: reasons.Error, Severity: detection.Warning,
			Since: at(0, 20), Summary: "Container exited with code 1"})
	}
	p := incident.Incident{ID: "inc-9", Root: job, Tier: incident.Notify,
		State: incident.Open, Opened: at(0, 0), Revision: 1,
		Checked: []string{"registry"}, Members: members(found...)}
	d := announce(p)
	d.Facts.Changes = []inventory.Change{{Entity: job, At: at(0, 0),
		Created: true}}
	return d
}

// A Job that gave up after its pods failed says how they failed and
// that the cause is not found: its giving up is the outcome, and its
// own creation is never its cause, only a fact among the recent
// changes.
func TestJobThatGaveUpSaysItsPodsExitAndNoCause(t *testing.T) {
	text := notification.Text(Writer{}.Write(gaveUpJob(), at(6, 0)))

	for _, want := range []string{"Its pods exited with code 1.",
		"Cause not found yet: its registry is healthy and unchanged."} {
		if !strings.Contains(text, want) {
			t.Errorf("want %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "after the ") ||
		strings.Contains(text, "because") {
		t.Errorf("the Job's own creation is told as a cause:\n%s", text)
	}
	if !strings.Contains(text, "In the last 30 minutes in batch: job "+
		"migrate was created at") {
		t.Errorf("the Job's own creation is not listed:\n%s", text)
	}
}

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

var revisionNow = time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)

func crashIncident() incident.Incident {
	root := inventory.CoreID("deployment", "shop", "service-a")
	pod := inventory.CoreID("pod", "shop", "service-a-a")
	s := detection.Finding{
		Entity: pod, Reason: "CrashLoopBackOff",
		Severity: detection.Warning, Since: revisionNow.Add(-time.Hour),
		Summary: "Pod keeps crashing",
	}
	return incident.Incident{
		ID: "inc-20240115-0001", Root: root, Tier: incident.Notify,
		State: incident.Open, Opened: revisionNow.Add(-time.Hour),
		Members: map[detection.Key]detection.Finding{s.Key(): s},
	}
}

func TestWriteSupersededResolveMakesNoHealthyClaim(t *testing.T) {
	p := crashIncident()
	p.Members = nil
	p.State, p.Resolved = incident.Resolved, revisionNow
	p.SupersededBy = "inc-20240115-0002"
	d := incident.Decision{
		Action: incident.Resolve, Incident: p,
		Reason: incident.ReasonSuperseded,
	}

	msg := Writer{}.Write(d, revisionNow)

	if msg.Status != notification.StatusResolved {
		t.Fatalf("status = %v, want resolved to close the thread",
			msg.Status)
	}
	if strings.Contains(msg.Note, "healthy again") ||
		strings.Contains(msg.Note, "inc-") ||
		msg.Marker == notification.MarkerResolved {
		t.Fatalf("superseded incident must not claim recovery: %s",
			msg.Note)
	}
	if !strings.Contains(msg.Note, "Moved:") ||
		!strings.Contains(msg.Note, "not resolved") {
		t.Fatalf("message should say where it went: %s", msg.Note)
	}
}

func TestWriteCauseRevisedUpdateSaysSo(t *testing.T) {
	p := crashIncident()
	p.Root = inventory.CoreID("node", "", "n1")
	d := incident.Decision{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonCauseRevised,
	}

	msg := Writer{}.Write(d, revisionNow)

	if msg.Key != p.ID {
		t.Fatalf("key = %q, want the incident ID %q", msg.Key, p.ID)
	}
	if !strings.HasPrefix(msg.Title, "Cause now known: ") {
		t.Fatalf("lead should state the revision: %q", msg.Title)
	}
	d.Reason = "material change"
	plain := Writer{}.Write(d, revisionNow)
	if strings.Contains(plain.Note, "Cause now known") {
		t.Fatalf("ordinary update must not claim a revision: %q",
			plain.Note)
	}
}

func TestWriteNoCauseQuotesOutputOnlyWhenPresent(t *testing.T) {
	d := incident.Decision{Action: incident.Announce,
		Incident: crashIncident()}

	without := Writer{}.Write(d, revisionNow)
	d.Facts.Output = []string{"panic: missing key", ""}
	with := Writer{}.Write(d, revisionNow)

	if !strings.Contains(without.Note,
		"Cause not found yet: nothing outside it points") {
		t.Fatalf("note should say nothing outside explains it: %q",
			without.Note)
	}
	if strings.Contains(without.Note, "last output") {
		t.Fatalf("no output must not be quoted: %s", without.Note)
	}
	if !strings.Contains(with.Note,
		`Its last output was "panic: missing key".`) {
		t.Fatalf("last output line should be quoted: %s", with.Note)
	}
	if len(with.Output) != 2 {
		t.Fatalf("output should stay available to renderers: %v",
			with.Output)
	}
}

// A restored incident handed to another one says where its failures went.
func TestWriteSupersededResolveNamesTheIncidentItMovedTo(t *testing.T) {
	p := crashIncident()
	p.Members = nil
	p.State, p.Resolved = incident.Resolved, revisionNow
	p.SupersededBy = "inc-20240115-0002"
	p.SupersededRoot = inventory.CoreID("deployment", "shop", "frontend")
	d := incident.Decision{Action: incident.Resolve, Incident: p,
		Reason: incident.ReasonSuperseded, Handover: true}

	msg := Writer{}.Write(d, revisionNow)

	if !strings.Contains(msg.Note, "Moved: this is now part of the "+
		"frontend failure in shop.") ||
		strings.Contains(msg.Note, "inc-") ||
		strings.Contains(msg.Note, "healthy") ||
		msg.Marker == notification.MarkerResolved {
		t.Fatalf("want a move, not a recovery: %s", msg.Note)
	}
}

func TestWriteCauseReplacedUpdateSaysChanged(t *testing.T) {
	p := crashIncident()
	p.Root = inventory.CoreID("node", "", "n1")
	p.Pending.MarkRevised(revisionNow)
	p.Pending.MarkReplaced()
	d := incident.Decision{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonCauseRevised,
	}

	msg := Writer{}.Write(d, revisionNow)

	if !strings.Contains(msg.Title, "Cause changed: ") {
		t.Fatalf("a replaced cause should say so: %q", msg.Title)
	}
}

// A revision that leaves the workload blamed for its own failures, with
// no reason stated, knows no cause: its member's own failure is the
// symptom, not a cause found (before: "Cause now known: service-a in
// shop keeps crashing.").
func TestWriteSelfRevisionClaimsNoCause(t *testing.T) {
	p := crashIncident()
	p.Cause = &rootcause.CauseRecord{Rule: explain.RuleSelf,
		Root: p.Root}
	d := incident.Decision{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonCauseRevised,
	}

	msg := Writer{}.Write(d, revisionNow)

	if strings.Contains(msg.Note, "Cause now known") ||
		strings.Contains(msg.Title, "Cause now known") {
		t.Fatalf("a self-rooted revision claims a cause: %q", msg.Note)
	}
}

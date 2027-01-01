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
	"github.com/abahmed/kwatch/internal/rootcause"
)

const unclearText = "The cause is not clear yet."

func unclearIncident(ownFinding bool) incident.Incident {
	reports := inventory.CoreID(kube.KindDeployment, "shop", "reports")
	ct := inventory.CoreID(kube.KindContainer, "shop", "reports-8b1/app")
	p := incident.Incident{
		ID: "inc-5", Root: reports, Tier: incident.Notify,
		State: incident.Open, Opened: at(0, 0), Revision: 1,
		CauseUnclear: true,
		Members: members(detection.Finding{Entity: ct,
			Reason: reasons.CrashLoopBackOff, Severity: detection.Critical,
			Since: at(0, 30), Summary: "Container is crash looping"}),
	}
	if ownFinding {
		stuck := detection.Finding{Entity: reports,
			Reason:   reasons.ProgressDeadlineExceeded,
			Severity: detection.Critical, Since: at(0, 0),
			Summary: "Rollout is stuck"}
		p.Members[stuck.Key()] = stuck
	}
	return p
}

func TestUnclearCauseIsSaidOnceAfterTheLead(t *testing.T) {
	msg := Writer{}.Write(announce(unclearIncident(true)), at(6, 0))

	text := notification.Text(msg)
	if strings.Count(text, unclearText) != 1 {
		t.Fatalf("want the unclear sentence once:\n%s", text)
	}
	if len(msg.Lines) == 0 || msg.Lines[0] != unclearText {
		t.Fatalf("the sentence follows the lead: %q", msg.Lines)
	}
}

// Without the root's own finding the lead already says no outside
// cause was found; a hedged cause is still a cause.
func TestUnclearCauseIsNotRepeatedOrContradicted(t *testing.T) {
	noRootFinding := unclearIncident(false)
	withCause := unclearIncident(true)
	withCause.Cause = &rootcause.CauseRecord{
		Root: inventory.CoreID(kube.KindSecret, "shop", "db"), Score: 0.4,
		RootFindings: []detection.Finding{{Reason: "Missing",
			Summary: "Secret does not exist"}},
	}
	notFlagged := unclearIncident(true)
	notFlagged.CauseUnclear = false

	for name, p := range map[string]incident.Incident{
		"no root finding": noRootFinding, "with cause": withCause,
		"not flagged": notFlagged,
	} {
		text := notification.Text(Writer{}.Write(announce(p), at(6, 0)))
		if strings.Contains(text, unclearText) {
			t.Errorf("%s: said the cause is unclear:\n%s", name, text)
		}
	}
	text := notification.Text(Writer{}.Write(announce(noRootFinding),
		at(6, 0)))
	if !strings.Contains(text,
		"Cause not found yet: nothing outside it points to one") {
		t.Errorf("the note must still say nothing outside explains it:\n%s",
			text)
	}
}

// Without a cause, the note says what was checked and found healthy
// instead of saying no cause was found.
func TestCheckedSentencesNameWhatWasHealthy(t *testing.T) {
	p := unclearIncident(false)
	p.CauseUnclear = false
	p.Checked = []string{"configmap", "image", "node", "secret", "zone"}

	text := notification.Text(Writer{}.Write(announce(p), at(6, 0)))

	want := "Cause not found yet: its configuration, image and node " +
		"are healthy and unchanged, so look at the app itself."
	if !strings.Contains(text, want) {
		t.Fatalf("note = %s\nwant %q", text, want)
	}

	// The failing container is the app itself, not a lead outside it.
	p.Checked = append(p.Checked, string(kube.KindContainer))
	text = notification.Text(Writer{}.Write(announce(p), at(6, 0)))
	if !strings.Contains(text, want) {
		t.Fatalf("with the container checked: %s\nwant %q", text, want)
	}
}

// A caused-by line names a likely cause, so the note never says beside
// it that the cause is not clear or that nothing points to one.
func TestCausedByLineSilencesNoCauseSentences(t *testing.T) {
	for name, own := range map[string]bool{
		"unclear": true, "checked": false,
	} {
		p := unclearIncident(own)
		p.CausedBy = []incident.Related{nodeCause}

		text := notification.Text(Writer{}.Write(announce(p), at(6, 0)))

		for _, no := range []string{unclearText, "Cause not found yet",
			"Caused by: "} {
			if strings.Contains(text, no) {
				t.Errorf("%s: said %q:\n%s", name, no, text)
			}
		}
		want := "Likely caused by: Node n1 (prod-eu-1) is not ready; " +
			"kwatch is still checking."
		if !strings.Contains(text, want) {
			t.Errorf("%s: want %q:\n%s", name, want, text)
		}
	}
}

// With a cause of its own the caused-by line keeps its plain wording.
func TestCausedByLineIsPlainWithACause(t *testing.T) {
	p := unclearIncident(true)
	p.CausedBy = []incident.Related{nodeCause}
	p.Cause = &rootcause.CauseRecord{
		Root: inventory.CoreID(kube.KindNode, "", "n1"), Score: 0.9,
		RootFindings: []detection.Finding{{Reason: "NodeNotReady",
			Summary: "Node is not ready"}},
	}

	text := notification.Text(Writer{}.Write(announce(p), at(6, 0)))

	if !strings.Contains(text, "Caused by: Node n1 (prod-eu-1) is "+
		"not ready.") || strings.Contains(text, "Likely caused") {
		t.Fatalf("want the plain caused-by line:\n%s", text)
	}
}

// A root finding that carries its own evidence says why the object
// fails, so the message does not add that the cause is not clear.
func TestUnclearCauseIsDroppedWhenTheFindingNamesItsReason(t *testing.T) {
	p := unclearIncident(true)
	for key, f := range p.Members {
		if f.Entity == p.Root {
			f.Evidence = []detection.Evidence{{Label: "event",
				Value: "progress deadline exceeded"}}
			p.Members[key] = f
		}
	}
	text := notification.Text(Writer{}.Write(announce(p), at(6, 0)))
	if strings.Contains(text, unclearText) {
		t.Fatalf("the finding names its reason already:\n%s", text)
	}
}

// pullIncident is a Deployment whose container cannot pull its image,
// with checked the kinds reached without a finding.
func pullIncident(checked ...string) incident.Incident {
	p := unclearIncident(false)
	p.CauseUnclear = false
	ct := inventory.CoreID(kube.KindContainer, "shop", "reports-8b1/app")
	p.Members = members(detection.Finding{Entity: ct,
		Reason: reasons.ErrImagePull, Mode: detection.ModeImagePull,
		Severity: detection.Critical, Since: at(0, 30),
		Summary: "Image pull failed"})
	p.Checked = checked
	return p
}

// A failing pull is about the image and its registry: the note never
// says they are healthy, nor that nothing outside the app points to a
// cause.
func TestCheckedSentenceNeverCallsAFailingPullsRegistryHealthy(
	t *testing.T,
) {
	text := notification.Text(Writer{}.Write(
		announce(pullIncident("image", "node", "registry")), at(6, 0)))
	if !strings.Contains(text, "Cause not found yet: its node is "+
		"healthy and unchanged.") {
		t.Errorf("want only the node said healthy:\n%s", text)
	}

	text = notification.Text(Writer{}.Write(
		announce(pullIncident("registry")), at(6, 0)))
	for _, no := range []string{"registry is healthy",
		"nothing outside it points"} {
		if strings.Contains(text, no) {
			t.Errorf("said %q:\n%s", no, text)
		}
	}
	if !strings.Contains(text, "Cause not found yet.") {
		t.Errorf("want the plain no-cause sentence:\n%s", text)
	}
}

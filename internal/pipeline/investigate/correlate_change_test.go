package investigate

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The node replaced under its own name: the earlier machine was edited
// at edited, the machine there now was created at created, and the
// workload's pod runs on it.
var (
	reusedNode = inventory.CoreID(kube.KindNode, "", "node-a")
	workloadA  = inventory.CoreID(kube.KindDeployment, "shop", "api")
	edited     = investigatedAt.Add(-11*time.Hour - 12*time.Minute)
	created    = investigatedAt.Add(-11*time.Hour - 2*time.Minute)
)

func changeAt(
	id inventory.EntityID, at time.Time, created bool, paths ...string,
) inventory.Observation {
	change := inventory.Change{Entity: id, At: at, Created: created}
	for _, path := range paths {
		change.Fields = append(change.Fields,
			inventory.FieldChange{Path: path})
	}
	return inventory.Observation{Kind: inventory.Changed, Entity: id,
		At: at, Change: change}
}

// reusedNodeModel is a pod of the workload on the node that replaced an
// earlier machine of the same name, with more observations.
func reusedNodeModel(
	t *testing.T, more ...inventory.Observation,
) *inventory.Model {
	t.Helper()
	base := []inventory.Observation{
		changeAt(reusedNode, edited, false, "spec.taints"),
		observed(reusedNode, map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(created)}),
		changeAt(reusedNode, created, true),
		observed(workloadA, nil),
		observed(crashPod, nil),
		observed(crashContainer, nil),
		related(crashContainer, inventory.PartOf, crashPod),
		related(crashPod, inventory.OwnedBy, workloadA),
		related(crashPod, inventory.RunsOn, reusedNode),
	}
	return testModel(t, append(base, more...)...)
}

// oomHoursAfterAdvisory is the OOM kill of the workload's container at
// investigatedAt, with a single-replica risk standing since kwatch first
// saw the workload, minutes after the node was replaced.
func oomHoursAfterAdvisory() incident.Incident {
	oom := finding(crashContainer, "OOMKilled")
	oom.Since = investigatedAt
	risk := finding(workloadA, "SingleReplica")
	risk.Advisory, risk.Severity = true, detection.Info
	risk.Since = created.Add(2 * time.Minute)
	return incidentOf(workloadA, oom, risk)
}

func changeFact(c *incident.Correlation) string {
	if c == nil {
		return ""
	}
	for _, f := range c.Facts {
		if f.Label == incident.CorrelationChange {
			return f.Value
		}
	}
	return ""
}

// A configuration risk standing since kwatch first saw the workload is
// no failure: the change looked for is the one before this OOM kill,
// hours later, and there is none. Neither the earlier machine's edit
// nor the replacement is named (before: "node node-a changed at 22:58
// UTC, 2m before the first failure", measured from the risk's start).
func TestNearestChangeLooksBeforeThisFailure(t *testing.T) {
	model := reusedNodeModel(t)
	got := changeFact(correlate(model, oomHoursAfterAdvisory(), nil))
	if got != "" {
		t.Fatalf("change fact = %q, want none", got)
	}
}

// The OOM kill comes minutes after the node was replaced: the edit of
// the earlier machine with the same name, and the node's own creation,
// are still no change of this one.
func TestNearestChangeSkipsAnEarlierMachineAndTheReplacement(
	t *testing.T,
) {
	model := reusedNodeModel(t)
	p := oomHoursAfterAdvisory()
	p.Opened = created.Add(5 * time.Minute)
	for key, m := range p.Members {
		m.Since = p.Opened
		p.Members[key] = m
	}
	if got := changeFact(correlate(model, p, nil)); got != "" {
		t.Fatalf("change fact = %q, want none", got)
	}
}

// A real change before this failure is still named, measured from the
// failure and not from the risk.
func TestNearestChangeNamesTheChangeBeforeThisFailure(t *testing.T) {
	model := reusedNodeModel(t, changeAt(workloadA,
		investigatedAt.Add(-4*time.Minute), false,
		"spec.template.spec.containers[app].image"))
	got := changeFact(correlate(model, oomHoursAfterAdvisory(), nil))
	want := "deployment api changed " +
		"(spec.template.spec.containers[app].image) at 09:56 UTC, " +
		"4m before the first failure"
	if got != want {
		t.Fatalf("change fact = %q, want %q", got, want)
	}
}

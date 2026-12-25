package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// workedCase is a Deployment made at made whose only pod, created
// podAge later, crash-loops.
func workedCase(podAge time.Duration) (
	*inventory.Model, Incident, []inventory.Change, inventory.EntityID,
) {
	made := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1")
	m := inventory.NewModel(inventory.Options{})
	m.Apply(inventory.Observation{Kind: inventory.Observed, Entity: api,
		Source: "t", At: made})
	m.Apply(inventory.Observation{Kind: inventory.Observed, Entity: pod,
		Source: "t", At: made, Attributes: map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(made.Add(podAge))}})
	m.Apply(inventory.Observation{Kind: inventory.Related, Entity: pod,
		Source: "t", At: made, Relation: inventory.OwnedBy,
		Targets: []inventory.EntityID{api}})
	f := detection.Finding{Entity: pod, Reason: reasons.CrashLoopBackOff,
		Severity: detection.Warning}
	p := Incident{Root: api, Members: map[detection.Key]detection.Finding{
		f.Key(): f}}
	return m, p, []inventory.Change{{Entity: api, Created: true,
		At: made}}, api
}

func TestWorkedBeforeFirstPodHasNotWorked(t *testing.T) {
	m, p, near, api := workedCase(time.Second)

	assert.False(t, WorkedBefore(m, p, near)[api])
}

func TestWorkedBeforeLongRunSeen(t *testing.T) {
	m, p, near, api := workedCase(time.Second)
	m.MarkWorked(api, time.Date(2026, 1, 1, 10, 3, 0, 0, time.UTC))

	assert.True(t, WorkedBefore(m, p, near)[api])
}

func TestWorkedBeforeLaterPodSaysNothingOfTheFirst(t *testing.T) {
	m, p, near, api := workedCase(3 * time.Minute)

	assert.True(t, WorkedBefore(m, p, near)[api])
}

// A database blamed for refusing its callers runs fine itself.
func TestWorkedBeforeBlamedWorkloadThatDoesNotFail(t *testing.T) {
	m, p, near, api := workedCase(time.Second)
	pg := inventory.CoreID(kube.KindDeployment, "shop", "pg")
	p.Root = pg
	p.Cause = &rootcause.CauseRecord{Root: pg,
		Chain: []inventory.EntityID{pg, api}}

	worked := WorkedBefore(m, p, near)

	assert.True(t, worked[pg])
	assert.False(t, worked[api])
}

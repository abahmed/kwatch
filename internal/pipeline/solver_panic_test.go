package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// trippingSolver makes the solve panic whenever it reads the workload
// "bad", as a rule with a bug on that object would.
type trippingSolver struct{ *explain.Solver }

func (s trippingSolver) Solve(
	snap explain.Snapshot, dirty []inventory.EntityID,
) []explain.Area {
	snap.Links = trippingLinks{snap.Links}
	return s.Solver.Solve(snap, dirty)
}

type trippingLinks struct{ explain.LinkReader }

func (l trippingLinks) Links(id inventory.EntityID) []explain.Link {
	if strings.HasPrefix(id.Name, "bad") {
		panic("bug on " + id.Name)
	}
	if l.LinkReader == nil {
		return nil
	}
	return l.LinkReader.Links(id)
}

// One workload that makes the solve panic must not silence the cluster:
// the others get their incidents, and so does it, without a cause.
func TestAWorkloadThatPanicsTheSolverSilencesNoOther(t *testing.T) {
	start := time.Date(2026, 9, 29, 14, 0, 0, 0, time.UTC)
	h := newHarnessWith(t, start, func(d *Dependencies) {
		d.Incidents = incident.NewManager(
			incident.Config{IDNonce: harnessNonce},
			trippingSolver{explain.NewSolver()})
	})
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	for _, name := range []string{"bad", "checkout", "payments"} {
		d, rs := deployment(name)
		d.Status.ReadyReplicas, d.Status.AvailableReplicas = 0, 0
		h.add(kube.DeploymentSchema(), d)
		h.add(kube.ReplicaSetSchema(), rs)
		h.add(kube.PodSchema{},
			crashingPod(name+"-1", rs.Name, "n1", h.now))
		h.run(h.now.Add(time.Minute), 10*time.Second)
	}
	h.run(h.now.Add(10*time.Minute), 10*time.Second)

	open := map[string]bool{}
	for _, p := range h.engine.Incidents() {
		open[p.Root.Name] = true
	}
	assert.Equal(t, map[string]bool{
		"bad": true, "checkout": true, "payments": true}, open)
	assert.NotEmpty(t, h.decisions, "people are told")
}

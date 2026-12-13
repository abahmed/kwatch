package pipeline

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"

	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// A crashing Deployment and a budget that protects it: once the budget
// has blocked every disruption for ten minutes, an incident rooted at the
// Deployment tells the budget's finding too.
func TestEnginePDBFindingJoinsTheCrashIncident(t *testing.T) {
	start := time.Date(2026, 9, 29, 9, 0, 0, 0, time.UTC)
	for _, noLog := range []bool{false, true} {
		h := newHarnessWith(t, start, func(d *Dependencies) {
			d.NoLogLines = noLog
		})
		h.add(kube.NodeSchema{}, node("n1", time.Time{}))
		d, rs := deployment("protected")
		h.add(kube.DeploymentSchema(), d)
		h.add(kube.ReplicaSetSchema(), rs)
		h.add(kube.PodSchema{},
			crashingPod("protected-a", rs.Name, "n1", start),
			crashingPod("protected-b", rs.Name, "n1", start))
		h.add(kube.PDBSchema{}, blockingBudget("protected"))

		h.run(start.Add(25*time.Minute), 10*time.Second)

		found := false
		for _, dec := range h.decisions {
			p := dec.Incident
			for _, f := range p.Members {
				if f.Reason == reasons.PdbViolation {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("noLog=%v: no decision names PdbViolation", noLog)
		}
	}
}

func blockingBudget(name string) *policyv1.PodDisruptionBudget {
	return &policyv1.PodDisruptionBudget{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "shop",
			UID: types.UID(name + "-pdb")},
		Status: policyv1.PodDisruptionBudgetStatus{
			CurrentHealthy: 0, DesiredHealthy: 1, ExpectedPods: 2,
		},
	}
}

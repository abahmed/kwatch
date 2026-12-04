package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// selectorPools adds a tainted pool and an untainted one, neither with
// role=role-x or arm64 nodes.
func selectorPools(m *inventory.Model) {
	fitNodeIn(m, "a1", "pool-a", "a", 4000, map[string]inventory.Value{
		kube.AttrTaints: inventory.Text("flavor=amdonly:NoSchedule"),
		kube.AttrNodeLabels: inventory.Text(
			"role=role-a,kubernetes.io/arch=amd64")})
	fitNodeIn(m, "c1", "pool-c", "a", 4000, map[string]inventory.Value{
		kube.AttrNodeLabels: inventory.Text(
			"role=role-c,kubernetes.io/arch=amd64")})
}

// A selector no node meets is the blocker, even where a taint is the
// first thing the scheduler names: tolerating it would fit nothing.
func TestFitSelectorNoNodeMeetsOutranksTaints(t *testing.T) {
	m := newTestModel()
	selectorPools(m)
	pod := fitPending(m, "p", 500, kube.SchedulingSpec{
		Selector: map[string]string{"role": "role-x"}})
	ev := fitOf(t, m, pod)
	assert.Equal(t, []string{
		"no node has the label role=role-x the pod selects",
	}, fitLines(ev, detection.EvidenceFit))
	assert.Equal(t, []string{"role=role-x"},
		fitLines(ev, detection.EvidenceFitSelector))
	assert.Empty(t, fitLines(ev, detection.EvidenceFitWould))
}

func TestFitAffinityNoNodeMeetsIsNamed(t *testing.T) {
	m := newTestModel()
	selectorPools(m)
	pod := fitPending(m, "p", 500, kube.SchedulingSpec{
		NodeTerms: [][]kube.Requirement{{{Key: "kubernetes.io/arch",
			Op: "In", Values: []string{"arm64"}}}}})
	assert.Equal(t, []string{"kubernetes.io/arch=arm64"},
		fitLines(fitOf(t, m, pod), detection.EvidenceFitSelector))
}

// Karpenter says in a FailedScheduling event of its own that it can
// make no node; the scheduler's FailedScheduling is not an autoscaler's.
func TestAutoscalerKarpenterFailedSchedulingIsBlocked(t *testing.T) {
	m := newTestModel()
	pod := fitPending(m, "p", 1000, kube.SchedulingSpec{})
	said := "Failed to schedule pod, incompatible requirements, key " +
		"role, role In [role-x] not in role In [role-c]"
	for _, source := range []string{"default-scheduler",
		kube.NodeProvisionerSource} {
		m.Apply(inventory.Observation{
			Kind: inventory.Noted, Source: "test", At: podNodeNow,
			Entity: pod, Note: inventory.Note{
				At: podNodeNow.Add(-time.Minute), Source: source,
				Reason: "FailedScheduling", Message: said + " " + source,
				Count: 1, Warning: true}})
	}
	ev := fitOf(t, m, pod)
	assert.Equal(t, []string{detection.AutoscalerBlocked},
		fitLines(ev, detection.EvidenceAutoscaler))
	assert.Equal(t, []string{said + " " + kube.NodeProvisionerSource},
		fitLines(ev, detection.EvidenceAutoscalerSays))
}

// Where only a sample of the nodes was checked, a blocker every checked
// node has is not proof about the rest; still, no "would fit" is said
// for lifting a pool's taint, since the shared blocker stays.
func TestFitSharedBlockerSaysNoWouldFit(t *testing.T) {
	node := func(name, pool string, taints ...kube.Taint) fitNode {
		return fitNode{id: inventory.CoreID(kube.KindNode, "", name),
			group: pool, labels: map[string]string{"role": pool},
			labelsOK: true, taints: taints}
	}
	c := &fitCase{spec: kube.SchedulingSpec{
		Selector: map[string]string{"role": "role-x"}},
		nodes: []fitNode{node("a1", "pool-a", kube.Taint{Key: "flavor",
			Value: "amdonly", Effect: "NoSchedule"}), node("c1", "pool-c")},
		total: 5}
	ev := c.verdict()
	assert.Empty(t, fitLines(ev, detection.EvidenceFitSelector))
	assert.Empty(t, fitLines(ev, detection.EvidenceFitWould))
}

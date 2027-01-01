package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const scaleDownTaint = "ToBeDeletedByClusterAutoscaler=1700000000:NoSchedule"

// scaleDownNode is a node the Cluster Autoscaler tainted for removal at
// t0, without a cordon.
func scaleDownNode(m *inventory.Model) inventory.EntityID {
	id := newID(kube.KindNode, "", "n1")
	put(m, id, t0, map[string]inventory.Value{
		kube.AttrTaints:        inventory.Text(scaleDownTaint),
		kube.AttrUnschedulable: inventory.Bool(false),
		kube.AttrCreated:       inventory.Time(t0.Add(-48 * time.Hour)),
		kube.AttrReady:         inventory.Bool(true),
	})
	setCondition(m, id, "Ready", "True", "KubeletReady", "",
		t0.Add(-48*time.Hour))
	return id
}

// loseScaledDownNode terminates the instance three minutes into the
// scale-down: the node goes Unknown, and the node lifecycle controller
// adds its unreachable taints a few seconds later, beside the removal
// taint.
func loseScaledDownNode(m *inventory.Model, id inventory.EntityID) {
	gone := t0.Add(3 * time.Minute)
	setCondition(m, id, "Ready", "Unknown", nodeStatusUnknown,
		"Kubelet stopped posting node status.", gone)
	e, _ := m.Entity(id)
	attrs := map[string]inventory.Value{}
	for k, a := range e.Attributes {
		attrs[k] = a.Value
	}
	attrs[kube.AttrTaints] = inventory.Text(scaleDownTaint +
		",node.kubernetes.io/unreachable:NoExecute," +
		"node.kubernetes.io/unreachable:NoSchedule")
	attrs[kube.AttrReady] = inventory.Bool(false)
	put(m, id, gone.Add(5*time.Second), attrs)
}

// The drain is dated from when its removal taint appeared, not from the
// last change to any taint: the unreachable taint added after the
// instance is gone does not make the node's silence look older than the
// drain, so the scale-down stays a drain and pages nobody.
func TestScaleDownNodeGoingSilentStaysADrain(t *testing.T) {
	m := newTestModel()
	id := scaleDownNode(m)
	r := detection.NewRegistry(nil, NewNode(0))
	first := r.Evaluate(m, t0, id)
	require.Len(t, first.Findings, 1)
	assert.Equal(t, reasons.NodeDraining, first.Findings[0].Reason)

	loseScaledDownNode(m, id)
	for _, at := range []time.Duration{3*time.Minute + 10*time.Second,
		5 * time.Minute, 6 * time.Minute} {
		got := r.Evaluate(m, t0.Add(at), id)
		require.NotEmpty(t, got.Findings)
		for _, f := range got.Findings {
			assert.Equal(t, reasons.NodeDraining, f.Reason,
				"+%v: %s", at, f.Summary)
			assert.True(t, f.Since.Equal(t0),
				"dated from the removal taint, not %v", f.Since)
		}
	}
}

// A node that stays silent past the drain envelope is broken, not
// draining, and is reported.
func TestScaleDownNodeSilentPastTheEnvelopeIsReported(t *testing.T) {
	m := newTestModel()
	id := scaleDownNode(m)
	r := detection.NewRegistry(nil, NewNode(0))
	r.Evaluate(m, t0, id)
	loseScaledDownNode(m, id)
	r.Evaluate(m, t0.Add(5*time.Minute), id)

	got := r.Evaluate(m, t0.Add(drainEnvelope+time.Minute), id)

	assert.True(t, hasReason(got.Findings, reasons.NodeNotReady))
}

// A budget that blocks an autoscaler's drain is judged from when the
// drain taint appeared: a taint added to the node later does not restart
// the wait.
func TestBudgetDrainIsDatedFromTheDrainTaint(t *testing.T) {
	m := newTestModel()
	pod := labelledPod(m, "ledger-1", "app=ledger")
	node := newID(kube.KindNode, "", "n2")
	disrupted := "karpenter.sh/disrupted:NoSchedule"
	put(m, node, t0, map[string]inventory.Value{
		kube.AttrUnschedulable: inventory.Bool(false),
		kube.AttrTaints:        inventory.Text(disrupted),
	})
	link(m, pod, inventory.RunsOn, node)
	id := budget(m, "ledger", "app=ledger", 1)
	put(m, id, t0, map[string]inventory.Value{
		kube.AttrSelector:           inventory.Text("app=ledger"),
		kube.AttrExpectedPods:       inventory.Number(1),
		kube.AttrDisruptionsAllowed: inventory.Number(0),
	})
	r := detection.NewRegistry(nil, Budget{})
	assert.Empty(t, r.Evaluate(m, t0.Add(time.Minute), id).Findings)

	put(m, node, t0.Add(8*time.Minute), map[string]inventory.Value{
		kube.AttrUnschedulable: inventory.Bool(false),
		kube.AttrTaints: inventory.Text(disrupted +
			",example.com/maintenance:PreferNoSchedule"),
	})
	got := r.Evaluate(m, t0.Add(DefaultBudgetBlocked+time.Minute), id)

	require.Len(t, got.Findings, 1)
	assert.Equal(t, reasons.PdbBlocksDrain, got.Findings[0].Reason)
	assert.True(t, got.Findings[0].Since.Equal(t0))
}

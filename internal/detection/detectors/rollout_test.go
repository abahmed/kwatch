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

func stsRollout(updated, partition float64) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrReplicas:        inventory.Number(3),
		kube.AttrReadyReplicas:   inventory.Number(3),
		kube.AttrRevision:        inventory.Text("service-a-2"),
		kube.AttrCurrentRevision: inventory.Text("service-a-1"),
		kube.AttrCurrentReplicas: inventory.Number(3 - updated),
		kube.AttrUpdatedReplicas: inventory.Number(updated),
		kube.AttrPartition:       inventory.Number(partition),
		kube.AttrUpdateStrategy:  inventory.Text("RollingUpdate"),
	}
}

func rolloutFindings(
	eval detection.Evaluation,
) []detection.Finding {
	var out []detection.Finding
	for _, f := range eval.Findings {
		if f.Reason == reasons.StatefulSetRolloutStuck {
			out = append(out, f)
		}
	}
	return out
}

func TestWorkloadStatefulSetRolloutStuckNamesUnreadyOrdinal(t *testing.T) {
	m := newTestModel()
	sts := newID(kube.KindStatefulSet, "ns", "service-a")
	put(m, sts, t0, stsRollout(1, 0))
	pod := newID(kube.KindPod, "ns", "service-a-2")
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(false),
	})
	link(m, pod, inventory.OwnedBy, sts)

	eval := evaluate(NewWorkload(0), m, t0.Add(11*time.Minute), sts, nil)

	found := rolloutFindings(eval)
	require.Len(t, found, 1)
	assert.Equal(t, "Rollout.Stuck", string(found[0].Mode))
	assert.Equal(t, detection.Failing, found[0].Health)
	assert.Contains(t, found[0].Summary, "service-a-2 not ready")
	assert.Contains(t, found[0].Evidence, detection.Evidence{
		Label: "current revision", Value: "service-a-1"})
	assert.Contains(t, found[0].Evidence, detection.Evidence{
		Label: "current replicas", Value: "2"})
}

func TestWorkloadStatefulSetRolloutWaitsForGrace(t *testing.T) {
	m := newTestModel()
	sts := newID(kube.KindStatefulSet, "ns", "service-a")
	put(m, sts, t0, stsRollout(1, 0))

	eval := evaluate(NewWorkload(0), m, t0.Add(time.Minute), sts, nil)

	assert.Empty(t, rolloutFindings(eval))
	assert.Equal(t, 9*time.Minute, eval.RecheckAfter)
}

func TestWorkloadStatefulSetRolloutHeldByPartitionIsIntentional(
	t *testing.T,
) {
	m := newTestModel()
	sts := newID(kube.KindStatefulSet, "ns", "service-a")
	put(m, sts, t0, stsRollout(1, 2))
	pod := newID(kube.KindPod, "ns", "service-a-0")
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(true)})
	link(m, pod, inventory.OwnedBy, sts)

	eval := evaluate(NewWorkload(0), m, t0.Add(time.Hour), sts, nil)

	assert.Empty(t, rolloutFindings(eval), "a canary is not a problem")
}

func TestWorkloadStatefulSetRolloutHeldByPartitionWithFailingPod(
	t *testing.T,
) {
	m := newTestModel()
	sts := newID(kube.KindStatefulSet, "ns", "service-a")
	put(m, sts, t0, stsRollout(1, 2))
	pod := newID(kube.KindPod, "ns", "service-a-2")
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(false)})
	link(m, pod, inventory.OwnedBy, sts)

	eval := evaluate(NewWorkload(0), m, t0.Add(time.Minute), sts, nil)

	found := rolloutFindings(eval)
	require.Len(t, found, 1)
	assert.Equal(t, detection.Warning, found[0].Severity)
	assert.Contains(t, found[0].Summary, "partition 2")
	assert.Contains(t, found[0].Summary, "service-a-2 not ready")
}

func TestWorkloadStatefulSetRolloutIgnoresSettledAndOnDelete(t *testing.T) {
	m := newTestModel()
	settled := newID(kube.KindStatefulSet, "ns", "settled")
	attrs := stsRollout(3, 0)
	attrs[kube.AttrCurrentRevision] = inventory.Text("service-a-2")
	put(m, settled, t0, attrs)
	onDelete := newID(kube.KindStatefulSet, "ns", "manual")
	attrs = stsRollout(0, 0)
	attrs[kube.AttrUpdateStrategy] = inventory.Text("OnDelete")
	put(m, onDelete, t0, attrs)
	later := t0.Add(time.Hour)

	for _, id := range []inventory.EntityID{settled, onDelete} {
		eval := evaluate(NewWorkload(0), m, later, id, nil)
		assert.Empty(t, rolloutFindings(eval), id.Name)
	}
}

func dsRollout(updated float64) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrDesiredReplicas: inventory.Number(3),
		kube.AttrReadyReplicas:   inventory.Number(3),
		kube.AttrUpdatedReplicas: inventory.Number(updated),
		kube.AttrGeneration:      inventory.Number(2),
		kube.AttrObservedGen:     inventory.Number(2),
		kube.AttrUpdateStrategy:  inventory.Text("RollingUpdate"),
	}
}

func dsStuck(eval detection.Evaluation) []detection.Finding {
	var out []detection.Finding
	for _, f := range eval.Findings {
		if f.Reason == reasons.DaemonSetRolloutStuck {
			out = append(out, f)
		}
	}
	return out
}

func TestWorkloadDaemonSetRolloutStuckAfterTenMinutes(t *testing.T) {
	m := newTestModel()
	ds := newID(kube.KindDaemonSet, "ns", "agent")
	put(m, ds, t0, dsRollout(1))

	soon := evaluate(NewWorkload(0), m, t0.Add(5*time.Minute), ds, nil)
	assert.Empty(t, dsStuck(soon))

	eval := evaluate(NewWorkload(0), m, t0.Add(11*time.Minute), ds, nil)
	found := dsStuck(eval)
	require.Len(t, found, 1)
	assert.Equal(t, "Rollout.Stuck", string(found[0].Mode))
	assert.Contains(t, found[0].Summary, "1 of 3 pods updated")
}

func TestWorkloadDaemonSetOnDeleteAndDoneAreNeverStuck(t *testing.T) {
	m := newTestModel()
	onDelete := newID(kube.KindDaemonSet, "ns", "manual")
	attrs := dsRollout(1)
	attrs[kube.AttrUpdateStrategy] = inventory.Text("OnDelete")
	put(m, onDelete, t0, attrs)
	done := newID(kube.KindDaemonSet, "ns", "done")
	put(m, done, t0, dsRollout(3))

	at := t0.Add(30 * time.Minute)
	assert.Empty(t, dsStuck(evaluate(NewWorkload(0), m, at, onDelete, nil)))
	assert.Empty(t, dsStuck(evaluate(NewWorkload(0), m, at, done, nil)))
}

// A node joining raises desired before its pod exists: that is no
// stuck rollout until the new count has waited ten minutes.
func TestWorkloadDaemonSetNewNodeIsNotStuck(t *testing.T) {
	m := newTestModel()
	ds := newID(kube.KindDaemonSet, "ns", "agent")
	put(m, ds, t0, dsRollout(3))
	joined := t0.Add(time.Hour)
	grown := dsRollout(3)
	grown[kube.AttrDesiredReplicas] = inventory.Number(4)
	put(m, ds, joined, grown)

	soon := evaluate(NewWorkload(0), m, joined.Add(time.Minute), ds, nil)
	assert.Empty(t, dsStuck(soon))
	late := evaluate(NewWorkload(0), m, joined.Add(11*time.Minute), ds, nil)
	assert.Len(t, dsStuck(late), 1)
}

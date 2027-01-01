package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// gracefulStatefulSet is a StatefulSet rolling update that replaces
// db-2: the old pod is in its 30-minute graceful shutdown
// (terminationGracePeriodSeconds 1800), requested at t0.
func gracefulStatefulSet() (*inventory.Model, inventory.EntityID) {
	m := newTestModel()
	sts := newID(kube.KindStatefulSet, "ns", "db")
	put(m, sts, t0, map[string]inventory.Value{
		kube.AttrReplicas:        inventory.Number(5),
		kube.AttrReadyReplicas:   inventory.Number(4),
		kube.AttrRevision:        inventory.Text("db-2"),
		kube.AttrCurrentRevision: inventory.Text("db-1"),
		kube.AttrCurrentReplicas: inventory.Number(2),
		kube.AttrUpdatedReplicas: inventory.Number(2),
		kube.AttrPartition:       inventory.Number(0),
		kube.AttrUpdateStrategy:  inventory.Text("RollingUpdate"),
	})
	for i, name := range []string{"db-0", "db-1", "db-3", "db-4"} {
		pod := newID(kube.KindPod, "ns", name)
		put(m, pod, t0.Add(-time.Duration(i)*time.Hour),
			map[string]inventory.Value{
				kube.AttrReady: inventory.Bool(true),
				kube.AttrPhase: inventory.Text("Running")})
		link(m, pod, inventory.OwnedBy, sts)
	}
	leaving := newID(kube.KindPod, "ns", "db-2")
	put(m, leaving, t0, map[string]inventory.Value{
		kube.AttrReady:            inventory.Bool(false),
		kube.AttrPhase:            inventory.Text("Running"),
		kube.AttrDeleting:         inventory.Bool(true),
		kube.AttrDeletionTime:     inventory.Time(t0.Add(30 * time.Minute)),
		kube.AttrTerminationGrace: inventory.Number(1800),
	})
	link(m, leaving, inventory.OwnedBy, sts)
	return m, sts
}

// While the old pod shuts down inside its grace period, the rollout is
// moving: nothing is stuck or unavailable 11 minutes in.
func TestStatefulSetRolloutWaitsForGracefulShutdown(t *testing.T) {
	m, sts := gracefulStatefulSet()

	eval := evaluateAfterGrace(NewWorkload(0), m, t0, 11*time.Minute,
		sts, nil)

	assert.Empty(t, eval.Findings)
	assert.Positive(t, eval.RecheckAfter)
}

// A pod still there DefaultRolloutStuck after its deadline holds the
// rollout: it is stuck then.
func TestStatefulSetRolloutStuckAfterGraceDeadline(t *testing.T) {
	m, sts := gracefulStatefulSet()

	early := evaluateAfterGrace(NewWorkload(0), m, t0,
		39*time.Minute, sts, nil)
	assert.False(t, hasReason(early.Findings,
		reasons.StatefulSetRolloutStuck), "%v", early.Findings)

	late := evaluateAfterGrace(NewWorkload(0), m, t0,
		40*time.Minute, sts, nil)
	assert.True(t, hasReason(late.Findings,
		reasons.StatefulSetRolloutStuck), "%v", late.Findings)
}

// A 40-replica Deployment rolling one pod at a time keeps moving well
// past half an hour (Progressing True, ReplicaSetUpdated): its ready
// count dips by a pod or two at each step, which is no outage.
func TestLongSteadyDeploymentRolloutIsHeld(t *testing.T) {
	m := newTestModel()
	dep := newID(kube.KindDeployment, "shop", "api")
	began := t0.Add(-31 * time.Minute)
	rs := newID(kube.KindReplicaSet, "shop", "api-new")
	put(m, rs, began, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(began)})
	link(m, rs, inventory.OwnedBy, dep)
	attrs := conditionAttrs(map[string]inventory.Value{
		kube.AttrReplicas:      inventory.Number(40),
		kube.AttrReadyReplicas: inventory.Number(39),
	}, "Progressing", "True", "ReplicaSetUpdated", began)
	put(m, dep, began, attrs)
	r := detection.NewRegistry(nil, NewWorkload(0))
	r.Evaluate(m, began.Add(time.Minute), dep)
	for minute := -1; minute <= 6; minute++ {
		at := t0.Add(time.Duration(minute) * time.Minute)
		attrs[kube.AttrReadyReplicas] = inventory.Number(
			float64(37 + (minute+3)%3))
		attrs[kube.AttrUpdatedReplicas] = inventory.Number(
			float64(20 + minute))
		put(m, dep, at, attrs)
		assert.Empty(t, r.Evaluate(m, at, dep).Findings, "+%dm", minute)
	}
}

// A Deployment rollout that stopped moving is held only rolloutHoldMax
// after its last step, even while its status still says Progressing.
func TestStalledDeploymentRolloutHoldEnds(t *testing.T) {
	m := newTestModel()
	dep := newID(kube.KindDeployment, "shop", "api")
	rs := newID(kube.KindReplicaSet, "shop", "api-new")
	put(m, rs, t0, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(t0)})
	link(m, rs, inventory.OwnedBy, dep)
	put(m, dep, t0, conditionAttrs(map[string]inventory.Value{
		kube.AttrReplicas:        inventory.Number(4),
		kube.AttrReadyReplicas:   inventory.Number(3),
		kube.AttrUpdatedReplicas: inventory.Number(1),
	}, "Progressing", "True", "ReplicaSetUpdated", t0))
	r := detection.NewRegistry(nil, NewWorkload(0))

	held := r.Evaluate(m, t0.Add(rolloutHoldMax-time.Minute), dep)
	assert.Empty(t, held.Findings)
	assert.Equal(t, time.Minute, held.RecheckAfter)
	assert.True(t, hasReason(r.Evaluate(m,
		t0.Add(rolloutHoldMax+time.Minute), dep).Findings,
		reasons.DeploymentUnavailable))
}

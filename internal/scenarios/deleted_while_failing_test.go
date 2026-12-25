package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// A Deployment that crashed since it was created misses its progress
// deadline and leaves its disruption budget short; then its namespace is
// deleted. The first message said the crash: neither what follows from it
// nor its findings clearing one by one is worth an update.
func TestDeletingAFailingWorkloadSendsNoUpdate(t *testing.T) {
	c := newCluster(scenarioStart, "")
	c.list(c.node("n1", "zone-a"))
	c.after(time.Minute)
	w := c.deployment("shop", "orders", "registry.example.com/orders:1", 1)
	w.setReady(0)
	setProgress(c, w, corev1.ConditionTrue, "ReplicaSetUpdated", 0)
	one := intstr.FromInt32(1)
	budget := &policyv1.PodDisruptionBudget{
		ObjectMeta: c.meta("shop", "orders"),
		Spec: policyv1.PodDisruptionBudgetSpec{MinAvailable: &one,
			Selector: w.deployment.Spec.Selector},
		Status: policyv1.PodDisruptionBudgetStatus{DesiredHealthy: 1,
			ExpectedPods: 1},
	}
	c.create(w.deployment, w.replicaSet, budget)
	born := c.now
	for i := int32(1); i <= 11; i++ {
		c.update(w.pod(0, "n1", createdAt(born), notReady,
			crashLoop(i, "Error", "", 42)))
		c.after(time.Minute)
	}
	setProgress(c, w, corev1.ConditionFalse, "ProgressDeadlineExceeded", 0)
	c.update(w.deployment)
	c.after(4 * time.Minute)
	// The owner waits for what it owns, and its ReplicaSet goes first.
	gone := metav1.NewTime(c.now)
	w.deployment.DeletionTimestamp = &gone
	w.deployment.Finalizers = []string{metav1.FinalizerDeleteDependents}
	c.update(w.deployment)
	c.remove(w.replicaSet)
	c.after(time.Second)
	c.remove(last(c, w.pod(0, "n1")))
	c.after(time.Second)
	c.remove(w.deployment, budget)
	c.after(time.Minute)

	result := replayLog(t, c.log(), replay.Options{Tail: 10 * time.Minute})
	require.NotEmpty(t, result.Decisions)
	assert.Equal(t, incident.Announce, result.Decisions[0].Action)
	for i, d := range result.Decisions {
		assert.NotEqual(t, incident.Update, d.Action, "%s: %s: %v",
			d.Incident.Root, d.Reason, result.Messages[i])
	}
}

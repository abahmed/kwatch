package scenarios

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A release that is only slow: the Deployment's progress deadline is
// shorter than the start its pods need, the rollout misses it while no
// replica is ready, and then succeeds on its own. The page at the miss
// stands (nothing served then), and the cause first blames the release
// (no start had been seen yet). Once a ready pod shows how long a start
// takes, the cause settles on the start budget and stays there while
// the new pod recovers, and no message on that cause offers to undo the
// release.
func TestSlowReleaseSettlesOnTheStartBudget(t *testing.T) {
	c := newCluster(scenarioStart, "")
	buildSlowReleaseAtWake(c)
	result := replayLog(t, c.log(), replay.Options{Tail: 10 * time.Minute})

	require.NotEmpty(t, result.Decisions)
	first := result.Decisions[0]
	assert.Equal(t, incident.Page, first.Incident.Tier,
		"no replica served at the miss")
	assert.Len(t, decisionsOf(result, incident.Update,
		incident.ReasonTierLowered), 1, "eased once the old pod serves")
	require.Len(t, result.Incidents, 1)
	final := result.Incidents[0]
	require.NotNil(t, final.Cause)
	assert.Equal(t, explain.RuleStartupBudgetTooShort, final.Cause.Rule)
	assert.Empty(t, final.Cause.RollbackRevision,
		"the release is not what to undo")
	changed := 0
	for _, e := range final.Timeline {
		if strings.HasPrefix(e.Text, "cause changed") {
			changed++
		}
	}
	assert.Equal(t, 1, changed, "the cause settles once, no flip back")
	for i, d := range result.Decisions {
		if d.Incident.Cause == nil ||
			d.Incident.Cause.Rule != explain.RuleStartupBudgetTooShort {
			continue
		}
		for _, step := range result.Messages[i].Steps {
			assert.NotContains(t, step.Text, "Revert")
			assert.NotContains(t, step.Command, "rollout undo")
		}
	}
}

// buildSlowReleaseAtWake: a one-replica Deployment behind a
// LoadBalancer Service, with a 60-second progress deadline, wakes with
// the cluster. Its pod needs over four minutes to become ready. While
// it starts, a new image rolls out: the new pod is as slow, misses the
// deadline while no replica is ready, is killed once by its liveness
// probe, and becomes ready on its own once the old pod serves again.
func buildSlowReleaseAtWake(c *cluster) {
	woke := c.now
	w, old := slowReleaseWorkload(c)
	c.after(87 * time.Second)
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/profiles:2"
	})
	setProgress(c, w, corev1.ConditionTrue, "ReplicaSetUpdated", 0)
	w.deployment.ManagedFields = []metav1.ManagedFieldsEntry{{
		Manager: "argocd-controller", Time: &metav1.Time{Time: c.now},
		Operation: metav1.ManagedFieldsOperationUpdate,
	}}
	c.update(w.deployment)
	c.create(rs)
	c.after(9 * time.Second)
	rolled := c.now
	fresh := w.pod(0, "n2", startedNow, notReady)
	c.create(fresh)
	c.update(trafficUnreadySlice(c, "profiles", old, fresh))
	c.after(52 * time.Second)
	setProgress(c, w, corev1.ConditionFalse, "ProgressDeadlineExceeded", 0)
	c.update(w.deployment)
	// The old pod is ready 4m20s after the wake: the previous version
	// serves again.
	c.after(woke.Add(260 * time.Second).Sub(c.now))
	ready := last(c, old)
	becameReady(c, ready)
	c.update(ready, trafficSlice(c, "profiles", ready))
	setProgress(c, w, corev1.ConditionFalse, "ProgressDeadlineExceeded", 1)
	c.update(w.deployment)
	c.after(rolled.Add(172 * time.Second).Sub(c.now))
	killed := w.pod(0, "n2", createdAt(rolled), liveKilled(1, 80*time.Second))
	c.update(killed)
	slowReleaseLivenessEvents(c, killed)
	c.after(6 * time.Second)
	serving := w.pod(0, "n2", createdAt(rolled),
		liveKilled(1, 80*time.Second), becameReady)
	c.update(serving)
	c.after(time.Second)
	c.remove(last(c, old))
	c.update(trafficSlice(c, "profiles", serving))
	w.setReady(1)
	setProgress(c, w, corev1.ConditionTrue, "NewReplicaSetAvailable", 1)
	c.update(w.deployment, w.replicaSet)
	c.after(10 * time.Minute)
}

// slowReleaseWorkload lists the GitOps-managed Deployment, its exposed
// Service and its one pod, which has just started and is not ready.
func slowReleaseWorkload(c *cluster) (*workload, *corev1.Pod) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "profiles",
		"registry.example.com/profiles:1", 1)
	deadline := int32(60)
	w.deployment.Spec.ProgressDeadlineSeconds = &deadline
	w.deployment.Labels = mergeLabels(w.deployment.Labels,
		map[string]string{"argocd.argoproj.io/instance": "profiles"})
	configTemplate(w, slowStartProbes)
	w.setReady(0)
	c.list(w.objects())
	old := w.pod(0, "n1", startedNow, notReady)
	service := clusterService(c, "shop", "profiles", 8080)
	service.Spec.Type = corev1.ServiceTypeLoadBalancer
	service.Status.LoadBalancer.Ingress =
		[]corev1.LoadBalancerIngress{{IP: "203.0.113.10"}}
	c.list(old, service, trafficUnreadySlice(c, "profiles", old))
	return w, old
}

// slowStartProbes are the probes of a service that needs minutes to
// start: readiness allows 35 seconds, liveness 80.
func slowStartProbes(spec *corev1.PodSpec) {
	get := func(path string) corev1.ProbeHandler {
		return corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
			Path: path, Port: intstr.FromInt32(8080)}}
	}
	spec.Containers[0].Ports = []corev1.ContainerPort{{ContainerPort: 8080}}
	spec.Containers[0].ReadinessProbe = &corev1.Probe{
		ProbeHandler: get("/ready"), InitialDelaySeconds: 5,
		PeriodSeconds: 5, FailureThreshold: 6}
	spec.Containers[0].LivenessProbe = &corev1.Probe{
		ProbeHandler: get("/live"), InitialDelaySeconds: 30,
		PeriodSeconds: 10, FailureThreshold: 5}
}

// setProgress sets the Deployment's Progressing condition and its ready
// count; it is available only with a ready replica.
func setProgress(c *cluster, w *workload, status corev1.ConditionStatus,
	reason string, ready int32,
) {
	d := w.deployment.DeepCopy()
	available := corev1.ConditionFalse
	if ready > 0 {
		available = corev1.ConditionTrue
	}
	d.Status.ReadyReplicas, d.Status.AvailableReplicas = ready, ready
	d.Status.UnavailableReplicas = *d.Spec.Replicas - ready
	d.Status.Conditions = []appsv1.DeploymentCondition{
		{Type: appsv1.DeploymentProgressing, Status: status, Reason: reason,
			LastTransitionTime: metav1.NewTime(c.now),
			LastUpdateTime:     metav1.NewTime(c.now)},
		{Type: appsv1.DeploymentAvailable, Status: available,
			LastTransitionTime: metav1.NewTime(c.now)},
	}
	w.deployment = d
}

// becameReady makes the pod ready from now on.
func becameReady(c *cluster, pod *corev1.Pod) {
	now := metav1.NewTime(c.now)
	for i := range pod.Status.Conditions {
		switch pod.Status.Conditions[i].Type {
		case corev1.PodReady, corev1.ContainersReady:
			pod.Status.Conditions[i].Status = corev1.ConditionTrue
			pod.Status.Conditions[i].Reason = ""
			pod.Status.Conditions[i].LastTransitionTime = now
		}
	}
	for i := range pod.Status.ContainerStatuses {
		pod.Status.ContainerStatuses[i].Ready = true
		pod.Status.ContainerStatuses[i].Started = boolPtr(true)
	}
}

// slowReleaseLivenessEvents are the kubelet's events of the liveness
// kill of a container that is still starting.
func slowReleaseLivenessEvents(c *cluster, pod *corev1.Pod) {
	probe := "Liveness probe failed: Get \"http://10.244.0.9:8080/live\": " +
		"dial tcp 10.244.0.9:8080: connect: connection refused"
	for _, ev := range []*corev1.Event{
		c.warningEvent(pod, "Pod", "Unhealthy", probe, "kubelet", 5),
		c.warningEvent(pod, "Pod", "Killing", "Container app failed "+
			"liveness probe, will be restarted", "kubelet", 1),
	} {
		ev.InvolvedObject.FieldPath = "spec.containers{app}"
		c.warn(ev)
	}
}

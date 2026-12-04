package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// selectorPoolScenarios are pods whose node selector or node affinity
// matches no node, on a cluster whose node pools are tainted and whose
// autoscaler says in its own FailedScheduling events that no pool can
// make a node for them either.
func selectorPoolScenarios() []scenario {
	return []scenario{selectorPoolPendingAtStart(), selectorPoolRollout()}
}

// Messages the scheduler and the autoscaler repeat about such pods.
const (
	selectorPoolScheduler = "0/7 nodes are available: 5 node(s) had " +
		"untolerated taint(s), 2 node(s) didn't match Pod's node " +
		"affinity/selector. no new claims to deallocate, preemption: " +
		"0/7 nodes are available: 7 Preemption is not helpful for " +
		"scheduling."
	selectorPoolTaints = "; did not tolerate taint " +
		"(taint=capacity-type=ondemand:NoSchedule); did not tolerate " +
		"taint (taint=flavor=amdonly:NoSchedule)"
	selectorPoolRole = "Failed to schedule pod, incompatible " +
		"requirements, key role, role In [role-x] not in role In " +
		"[role-c]" + selectorPoolTaints
	selectorPoolArch = "Failed to schedule pod, incompatible " +
		"requirements, key kubernetes.io/arch, kubernetes.io/arch In " +
		"[arm64] not in kubernetes.io/arch In [amd64]" + selectorPoolTaints
)

// selectorPoolNodes lists three pools of amd64 nodes: pool-a and pool-b
// are tainted, pool-c is not and carries role=role-c.
func selectorPoolNodes(c *cluster) {
	flavor := corev1.Taint{Key: "flavor", Value: "amdonly",
		Effect: corev1.TaintEffectNoSchedule}
	ondemand := corev1.Taint{Key: "capacity-type", Value: "ondemand",
		Effect: corev1.TaintEffectNoSchedule}
	for _, n := range []struct {
		name, pool, role string
		taint            *corev1.Taint
	}{
		{"a1", "pool-a", "role-a", &flavor},
		{"a2", "pool-a", "role-a", &flavor},
		{"a3", "pool-a", "role-a", &flavor},
		{"b1", "pool-b", "role-b", &ondemand},
		{"b2", "pool-b", "role-b", &ondemand},
		{"c1", "pool-c", "role-c", nil},
		{"c2", "pool-c", "role-c", nil},
	} {
		node := fitPoolNode(c, n.name, "zone-a", n.pool, "4")
		node.Labels["role"] = n.role
		node.Labels[corev1.LabelArchStable] = "amd64"
		if n.taint != nil {
			node.Spec.Taints = []corev1.Taint{*n.taint}
		}
		c.list(node)
	}
}

// selectRole makes a pod spec select nodes with role=role-x.
func selectRole(spec *corev1.PodSpec) {
	spec.NodeSelector = map[string]string{"role": "role-x"}
}

// requireArm makes a pod spec require arm64 nodes by node affinity.
func requireArm(spec *corev1.PodSpec) {
	term := corev1.NodeSelectorTerm{MatchExpressions: []corev1.
		NodeSelectorRequirement{{Key: corev1.LabelArchStable,
		Operator: corev1.NodeSelectorOpIn, Values: []string{"arm64"}}}}
	spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.
			NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{term}},
	}}
}

// pendingSince is a pod the scheduler has not placed since at.
func pendingSince(at time.Time, message string) podState {
	return func(c *cluster, pod *corev1.Pod) {
		pendingUnscheduled(message)(c, pod)
		pod.CreationTimestamp = metav1.NewTime(at)
		pod.Status.Conditions[0].LastTransitionTime = metav1.NewTime(at)
	}
}

// selectorPoolWarn delivers the scheduler's and the autoscaler's
// FailedScheduling events about pod.
func selectorPoolWarn(c *cluster, pod *corev1.Pod, said string, n int32) {
	c.warn(c.warningEvent(pod, "Pod", "FailedScheduling",
		selectorPoolScheduler, "default-scheduler", n))
	ev := c.warningEvent(pod, "Pod", "FailedScheduling", said,
		"karpenter", n)
	ev.Name += ".karpenter"
	c.warn(ev)
}

// stuckWorkload lists a Deployment whose pods have all been Pending
// since at, because mutate gives them a placement no node meets.
func stuckWorkload(
	c *cluster, name string, replicas int32, at time.Time,
	mutate func(*corev1.PodSpec),
) (*workload, []*corev1.Pod) {
	w := c.deployment("default", name,
		"registry.example.com/"+name+":3", replicas)
	w.rollout(mutate)
	w.replicaSet.CreationTimestamp = metav1.NewTime(at)
	w.setReady(0)
	c.list(w.objects())
	var pods []*corev1.Pod
	for i := range int(replicas) {
		pod := w.pod(i, "", pendingSince(at, selectorPoolScheduler))
		c.list(pod)
		pods = append(pods, pod)
	}
	return w, pods
}

// stuckJob lists a Job whose one pod has been Pending since at, as it
// selects role=role-x.
func stuckJob(c *cluster, at time.Time) (*batchv1.Job, *corev1.Pod) {
	job := retryJob(c, "job-a", 2)
	job.Namespace = c.n("default")
	job.CreationTimestamp = metav1.NewTime(at)
	job.Status.StartTime = &job.CreationTimestamp
	selectRole(&job.Spec.Template.Spec)
	yes := true
	meta := c.meta("default", "job-a-x7k2p")
	meta.UID = types.UID(meta.Name)
	meta.Labels = job.Spec.Template.Labels
	meta.OwnerReferences = []metav1.OwnerReference{{
		APIVersion: "batch/v1", Kind: "Job", Name: job.Name,
		UID: job.UID, Controller: &yes,
	}}
	pod := &corev1.Pod{ObjectMeta: meta,
		Spec: *job.Spec.Template.Spec.DeepCopy()}
	pendingSince(at, selectorPoolScheduler)(c, pod)
	c.list(job, pod)
	return job, pod
}

// healthyOnPoolC lists a Deployment serving on pool-c.
func healthyOnPoolC(c *cluster, name string) {
	w := c.deployment("default", name, "registry.example.com/"+name+":1", 2)
	c.list(w.objects())
	c.list(w.pod(0, "c1"), w.pod(1, "c2"))
}

// selectorPoolPendingAtStart: kwatch starts on a cluster where two
// Deployments and a Job have been Pending for three weeks. service-a
// and job-a select role=role-x, service-b requires arm64; no node and
// no pool has either. The autoscaler says so every five minutes. Then
// both Deployments are fixed and the Job is deleted.
func selectorPoolPendingAtStart() scenario {
	return scenario{
		expect: expectation{
			Name: "selector-no-pool-pending-at-start",
			Description: "kwatch starts where two Deployments and a Job " +
				"have been Pending for weeks: their node selector or " +
				"node affinity matches no node, and the autoscaler " +
				"says no pool can make one. The message names the " +
				"selector; fixing it resolves the incident.",
			Root: "scheduling//didn't match Pod's node affinity/selector",
			Tier: "notify", MaxMessages: 4,
			MustNotBlame: []string{"node//a1", "node//b1", "node//c1",
				"scheduling//had untolerated taint(s)"},
		},
		build: func(c *cluster) {
			selectorPoolNodes(c)
			healthyOnPoolC(c, "service-c")
			at := c.start.Add(-21 * 24 * time.Hour)
			a, aPods := stuckWorkload(c, "service-a", 2, at, selectRole)
			b, bPods := stuckWorkload(c, "service-b", 1, at, requireArm)
			job, jobPod := stuckJob(c, at)
			for n := int32(1); n <= 6; n++ {
				for _, pod := range aPods {
					selectorPoolWarn(c, pod, selectorPoolRole, n)
				}
				selectorPoolWarn(c, bPods[0], selectorPoolArch, n)
				selectorPoolWarn(c, jobPod, selectorPoolRole, n)
				c.after(5 * time.Minute)
			}
			selectorPoolFix(c, a, aPods)
			selectorPoolFix(c, b, bPods)
			c.remove(jobPod, job)
			c.after(20 * time.Minute)
		},
	}
}

// selectorPoolFix rolls w out without a node selector or affinity: the
// new pods start on pool-c and the Pending ones are deleted.
func selectorPoolFix(c *cluster, w *workload, stuck []*corev1.Pod) {
	c.create(w.rollout(func(spec *corev1.PodSpec) {
		spec.NodeSelector, spec.Affinity = nil, nil
	}))
	nodes := []string{"c1", "c2"}
	for i := range stuck {
		c.create(w.pod(i, nodes[i%2], startedNow))
	}
	w.setReady(int32(len(stuck)))
	c.update(w.objects())
	for _, pod := range stuck {
		c.remove(pod)
	}
}

// selectorPoolRollout: a release of service-a adds the node selector
// role=role-x while kwatch watches. No node or pool has it, so the new
// pod stays Pending while the old pods serve, and the autoscaler says
// it cannot make a node. The selector is then reverted.
func selectorPoolRollout() scenario {
	return scenario{
		expect: expectation{
			Name: "selector-no-pool-rollout",
			Description: "A release adds a node selector that no node and " +
				"no pool matches; the new pod is Pending, the scheduler " +
				"and the autoscaler say so, and reverting the selector " +
				"resolves the incident.",
			Root: "scheduling//didn't match Pod's node affinity/selector",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"node//a1", "node//b1", "node//c1",
				"scheduling//had untolerated taint(s)"},
		},
		build: func(c *cluster) {
			selectorPoolNodes(c)
			w := c.deployment("default", "service-a",
				"registry.example.com/service-a:3", 2)
			c.list(w.objects())
			c.list(w.pod(0, "c1"), w.pod(1, "c2"))
			c.after(5 * time.Minute)
			c.create(w.rollout(selectRole))
			w.setReady(2)
			c.update(w.objects())
			pod := w.pod(0, "", pendingUnscheduled(selectorPoolScheduler))
			c.create(pod)
			for n := int32(1); n <= 10; n++ {
				c.after(time.Minute)
				selectorPoolWarn(c, pod, selectorPoolRole, n)
			}
			w.rollout(func(spec *corev1.PodSpec) { spec.NodeSelector = nil })
			w.setReady(2)
			c.update(w.objects())
			c.remove(pod)
			c.after(20 * time.Minute)
		},
	}
}

package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// deletedFailingScenarios are objects deleted while they still failed:
// nothing recovered, so the resolve says the object was deleted, never
// that it is healthy again.
func deletedFailingScenarios() []scenario {
	return []scenario{deletedFailedHookJob(), deletedCrashingDeployment(),
		deletedWaitingOnSecret(), recreatedHookJob()}
}

// deletedFailedHookJob: a Job fails its retries and its owner, a
// deploy tool's hook policy, deletes it with its pod five minutes later.
func deletedFailedHookJob() scenario {
	return scenario{
		expect: g2Exp("job-failed-then-deleted-with-pods",
			"A Job that failed is deleted with its pod by its owner five "+
				"minutes later; it never completed, so the resolve "+
				"must not call it healthy.",
			"job/batch/migrate-schema", "notify", "node//n1").
			tail(20 * time.Minute),
		build: func(c *cluster) {
			job := gap3FailedJob(c, "migrate-schema",
				"BackoffLimitExceeded",
				"Job has reached the specified backoff limit",
				"ERROR: relation \"orders\" already exists", 1)
			c.after(5 * time.Minute)
			c.remove(job, last(c, retryPod(c, job, 0, "x")))
		},
	}
}

// deletedCrashingDeployment: a Deployment keeps crashing until someone
// deletes it, with its replica set and pod; nothing replaces it.
func deletedCrashingDeployment() scenario {
	return scenario{
		expect: g2Exp("deployment-crashing-then-deleted",
			"A Deployment keeps crashing and is deleted with its pod "+
				"five minutes after the alert; it never recovered.",
			rootUnknown, "notify", "node//n1").
			tail(20 * time.Minute),
		build: func(c *cluster) {
			w := g10Fleet(c, "tools", "debug", 1, gap10Nodes, nil)
			pod := w.pod(0, "n1", crashLoop(1, "Error", "boot failed", 6))
			c.update(pod)
			g10Settle(c, w, 0)
			c.after(5 * time.Minute)
			c.remove(w.deployment, w.replicaSet, pod)
		},
	}
}

// deletedWaitingOnSecret: a Deployment's pods wait for a Secret that does
// not exist; the Deployment is deleted with its pods and the Secret is
// still missing. The incident is rooted at the Secret, which was never
// deleted, so only the members tell that nothing recovered.
func deletedWaitingOnSecret() scenario {
	return scenario{
		expect: g2Exp("deployment-waiting-on-secret-then-deleted",
			"A Deployment's pods wait for a missing Secret; the "+
				"Deployment is deleted with its pods while the Secret "+
				"is still missing.",
			"secret/service-c/stripe-api", "notify", "node//n1",
			"node//n2").tail(20 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			c.after(time.Minute)
			w := c.deployment("service-c", "invoicer",
				"registry.example.com/invoicer:1.0", 2)
			name := c.n("stripe-api")
			configTemplate(w, func(spec *corev1.PodSpec) {
				spec.Containers[0].EnvFrom = []corev1.EnvFromSource{{
					SecretRef: &corev1.SecretEnvSource{
						LocalObjectReference: corev1.LocalObjectReference{
							Name: name,
						},
					},
				}}
			})
			w.setReady(0)
			c.create(w.objects())
			message := "secret \"" + name + "\" not found"
			var pods []*corev1.Pod
			for i := range 2 {
				pod := w.pod(i, "n"+itoa(i+1), startedNow,
					waiting("CreateContainerConfigError", message))
				c.create(pod)
				pods = append(pods, pod)
			}
			configWarn(c, w, 0, 2, "Failed", "Error: "+message)
			c.after(5 * time.Minute)
			c.remove(w.deployment, w.replicaSet, pods[0], pods[1])
		},
	}
}

// recreatedHookJob: a hook Job fails, and the deploy tool's
// before-hook-creation policy deletes it and creates it again under
// the same name; the new run completes. The Job came back and
// succeeded, so the resolve is a recovery, never a deletion.
func recreatedHookJob() scenario {
	return scenario{
		expect: g2Exp("job-failed-then-recreated-and-completed",
			"A hook Job fails, is deleted and recreated under its name "+
				"by its deploy tool, and the new run completes.",
			"job/batch/migrate-schema", "notify", "node//n1").
			tail(20 * time.Minute),
		build: func(c *cluster) {
			job := gap3FailedJob(c, "migrate-schema",
				"BackoffLimitExceeded",
				"Job has reached the specified backoff limit",
				"ERROR: relation \"orders\" already exists", 1)
			c.after(5 * time.Minute)
			c.remove(job, last(c, retryPod(c, job, 0, "x")))
			c.after(5 * time.Second)
			again := retryJob(c, "migrate-schema", 0)
			again.UID = types.UID(again.Name + "-2")
			c.create(again)
			pod := retryPod(c, again, 1, "")
			pod.Spec.NodeName = c.n("n1")
			c.create(pod)
			c.after(time.Minute)
			done := last(c, pod)
			done.Status.Phase = corev1.PodSucceeded
			done.Status.ContainerStatuses[0].State = corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{
					Reason: "Completed", StartedAt: pod.CreationTimestamp,
					FinishedAt: metav1.NewTime(c.now),
				}}
			c.update(done)
			again.Status.Active, again.Status.Succeeded = 0, 1
			again.Status.Conditions = []batchv1.JobCondition{{
				Type: batchv1.JobComplete, Status: corev1.ConditionTrue,
				LastTransitionTime: metav1.NewTime(c.now)}}
			c.update(again)
		},
	}
}

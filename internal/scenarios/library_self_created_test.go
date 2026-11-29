package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// selfCreatedScenarios are objects that fail right after they were
// created. Their own creation is no cause of the failure.
func selfCreatedScenarios() []scenario {
	return []scenario{hookJobFailsAtCreation(false),
		hookJobFailsAtCreation(true)}
}

// hookJobFailsAtCreation: a deploy tool creates a sync hook Job, and
// every one of its pods exits with code 1 and no message, until the
// Job reaches its backoff limit. Nothing kwatch sees explains it: the
// Job's own creation is not a cause, so the cause is unknown. In the
// twin the Job's pods name a Secret that does not exist, which is the
// cause, new Job or not.
func hookJobFailsAtCreation(missingSecret bool) scenario {
	expect := expectation{
		Name: "hook-job-fails-at-creation",
		Description: "A new sync hook Job's pods exit with code 1 " +
			"until its backoff limit; its own creation is no cause.",
		Root: rootUnknown, Tier: "notify", MaxMessages: 2,
		MustNotBlame: []string{"node//n1",
			"registry//registry.example.com"},
		Tail: duration(20 * time.Minute),
	}
	if missingSecret {
		expect.Name = "hook-job-missing-secret"
		expect.Description = "A new sync hook Job's pods name a " +
			"Secret that does not exist; the Secret is the cause."
		expect.Root = "secret/batch/migrate-credentials"
		expect.MustNotBlame = append(expect.MustNotBlame,
			"job/batch/migrate-7f3a9c2e1b")
	}
	return scenario{expect: expect, build: func(c *cluster) {
		buildHookJob(c, missingSecret)
	}}
}

func buildHookJob(c *cluster, missingSecret bool) {
	c.list(c.node("n1", "zone-a"))
	c.after(10 * time.Minute)
	job := retryJob(c, "migrate-7f3a9c2e1b", 2)
	job.Annotations = map[string]string{
		"argocd.argoproj.io/hook":               "Sync",
		"argocd.argoproj.io/hook-delete-policy": "BeforeHookCreation",
	}
	if missingSecret {
		job.Spec.Template.Spec.Containers[0].EnvFrom = secretEnv(
			"migrate-credentials")
	}
	c.create(job)
	for attempt := range 3 {
		c.after(20 * time.Second)
		c.create(hookPod(c, job, attempt, missingSecret))
		job.Status.Failed = int32(attempt + 1)
		c.update(job)
	}
	job.Status.Active = 0
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobFailed, Status: corev1.ConditionTrue,
		Reason:             "BackoffLimitExceeded",
		Message:            "Job has reached the specified backoff limit",
		LastTransitionTime: metav1.NewTime(c.now)}}
	c.update(job)
}

// hookPod is attempt n of the hook Job: exited with code 1 and no
// message, or, with missingSecret, unable to start for the Secret.
func hookPod(
	c *cluster, job *batchv1.Job, attempt int, missingSecret bool,
) *corev1.Pod {
	pod := retryPod(c, job, attempt, "failed")
	state := &pod.Status.ContainerStatuses[0].State
	if !missingSecret {
		state.Terminated.Message = ""
		return pod
	}
	pod.Status.Phase = corev1.PodPending
	*state = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
		Reason:  "CreateContainerConfigError",
		Message: "secret \"migrate-credentials\" not found"}}
	return pod
}

func secretEnv(name string) []corev1.EnvFromSource {
	return []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{
		LocalObjectReference: corev1.LocalObjectReference{Name: name}}}}
}

package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// jobBlockedScenarios are Jobs whose controller creates no pods because
// the Workload they name does not exist. Kubernetes names no cause for
// that beyond the Job itself, so no scenario tells it as a cause.
func jobBlockedScenarios() []scenario {
	return []scenario{jobBlockedBesideBadRollout()}
}

// blockedJob creates a Job the controller cannot make pods for, with the
// condition and the event Kubernetes records for it.
func blockedJob(c *cluster) {
	job := retryJob(c, "render", 3)
	message := "Workload batch/frames not found for Job " + job.Name
	job.Status = batchv1.JobStatus{Conditions: []batchv1.JobCondition{{
		Type: batchv1.JobSchedulingBlocked, Status: corev1.ConditionTrue,
		Reason: "SchedulingDependencyNotFound", Message: message,
		LastTransitionTime: metav1.NewTime(c.now),
	}}}
	c.create(job)
	c.warn(c.warningEvent(job, "Job", "SchedulingDependencyNotFound",
		message, "job-controller", 1))
}

// jobBlockedBesideBadRollout: a Job that has been blocked for a while is
// not the reason an unrelated rollout crashes.
func jobBlockedBesideBadRollout() scenario {
	rollout := badRollout()
	return scenario{
		expect: expectation{
			Name: "job-blocked-beside-bad-rollout",
			Description: "A blocked Job in another namespace while a " +
				"Deployment rolls out an image whose pods crash-loop.",
			Root: "deployment/shop/service-b", Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"job/batch/render"},
		},
		build: func(c *cluster) {
			blockedJob(c)
			c.after(5 * time.Minute)
			rollout.build(c)
		},
	}
}

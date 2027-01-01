package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// cronRunningRunNotFailed: a CronJob runs every ten minutes and keeps
// one failed Job. Two runs fail; the third runs for six minutes and
// succeeds. While the third runs, two runs have failed, not three:
// nothing may say the last three runs failed.
func cronRunningRunNotFailed() scenario {
	return scenario{
		expect: expectation{
			Name: "cron-running-run-not-failed",
			Description: "Two runs of a CronJob every ten minutes fail " +
				"and the third runs for six minutes and succeeds; only " +
				"the newest failed Job is kept.",
			Root: "cronjob/batch/report-sync", Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"node//n1"},
			Tail: duration(5 * time.Minute),
		},
		build: buildCronRunningRunNotFailed,
	}
}

func buildCronRunningRunNotFailed(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	cron := scheduleCronJob(c, "batch", "report-sync", "*/10 * * * *")
	cron.Spec.JobTemplate.Spec.Template.Spec.RestartPolicy =
		corev1.RestartPolicyNever
	previous := metav1.NewTime(c.now.Truncate(10 * time.Minute))
	cron.Status.LastScheduleTime = &previous
	cron.Status.LastSuccessfulTime = &previous
	c.list(cron)
	start := previous.Add(10 * time.Minute)
	var failed *batchv1.Job
	for run := range 2 {
		c.now = start.Add(time.Duration(run) * 10 * time.Minute)
		heldoutFailedRun(c, cron, run, "error: report table is locked")
		// failedJobsHistoryLimit 1: the older failed Job goes.
		if failed != nil {
			c.remove(failed)
		}
		failed = heldoutJob(c, cron, run)
	}
	c.now = start.Add(20 * time.Minute)
	longRunSucceeds(c, cron, 2, 6*time.Minute)
	c.after(time.Minute)
}

// longRunSucceeds records a scheduled run whose one pod works for d and
// succeeds.
func longRunSucceeds(
	c *cluster, cron *batchv1.CronJob, run int, d time.Duration,
) {
	scheduled := metav1.NewTime(c.now)
	job := heldoutJob(c, cron, run)
	edited := last(c, cron)
	edited.Status.LastScheduleTime = &scheduled
	edited.Status.Active = []corev1.ObjectReference{{
		Kind: "Job", Namespace: job.Namespace, Name: job.Name,
	}}
	c.update(edited)
	c.create(job)
	pod := jobPodRunning(c, job)
	c.create(pod)
	c.after(d)
	pod = pod.DeepCopy()
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses[0].Ready = false
	pod.Status.ContainerStatuses[0].State = corev1.ContainerState{
		Terminated: &corev1.ContainerStateTerminated{
			Reason: "Completed", StartedAt: *pod.Status.StartTime,
			FinishedAt: metav1.NewTime(c.now),
		},
	}
	c.update(pod)
	job = job.DeepCopy()
	done := metav1.NewTime(c.now)
	job.Status.Active, job.Status.Succeeded = 0, 1
	job.Status.CompletionTime = &done
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobComplete, Status: corev1.ConditionTrue,
		LastTransitionTime: done,
	}}
	c.update(job)
	edited = last(c, cron)
	edited.Status.Active = nil
	edited.Status.LastSuccessfulTime = &done
	c.update(edited)
}

// jobPodRunning is a Job's pod that started now and runs.
func jobPodRunning(c *cluster, job *batchv1.Job) *corev1.Pod {
	yes := true
	name := job.Name + "-a"
	started := metav1.NewTime(c.now)
	container := job.Spec.Template.Spec.Containers[0]
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: job.Namespace, UID: types.UID(name),
			Labels: job.Labels, CreationTimestamp: started,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "batch/v1", Kind: "Job", Name: job.Name,
				UID: job.UID, Controller: &yes,
			}},
		},
		Spec: *job.Spec.Template.Spec.DeepCopy(),
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning, StartTime: &started,
			Conditions: []corev1.PodCondition{{
				Type: corev1.PodReady, Status: corev1.ConditionTrue,
				LastTransitionTime: started,
			}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: container.Name, Image: container.Image,
				Ready: true, Started: boolPtr(true),
				State: corev1.ContainerState{
					Running: &corev1.ContainerStateRunning{
						StartedAt: started},
				},
			}},
		},
	}
}

// oldPodSingleCrash: the only pod of a Deployment has run for sixty
// days with two restarts. It crashes once after a run of twenty days
// and the kubelet starts it again at once. One crash is no crash loop:
// nothing is said.
func oldPodSingleCrash() scenario {
	return scenario{
		expect: expectation{
			Name: "old-pod-single-crash",
			Description: "A sixty-day-old pod with two old restarts " +
				"crashes once after a run of twenty days and runs " +
				"again at once.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "api-service",
				"registry.example.com/api-service:3", 1)
			c.list(w.objects())
			lastRun := c.now.Add(-20 * 24 * time.Hour)
			c.list(w.pod(0, "n1", ranAfterRestarts(lastRun, lastRun, 2)))
			c.after(5 * time.Minute)
			c.update(w.pod(0, "n1",
				ranAfterRestarts(lastRun, c.now.Add(-time.Second), 3)))
		},
	}
}

// ranAfterRestarts is a pod created sixty days ago whose container's last run
// began at began and ended at ended, after restarts in all: it runs
// again since the end.
func ranAfterRestarts(began, ended time.Time, restarts int32) podState {
	return func(c *cluster, pod *corev1.Pod) {
		created := metav1.NewTime(c.start.Add(-60 * 24 * time.Hour))
		pod.CreationTimestamp = created
		pod.Status.StartTime = &created
		status := &pod.Status.ContainerStatuses[0]
		status.RestartCount = restarts
		status.State = corev1.ContainerState{Running: &corev1.
			ContainerStateRunning{StartedAt: metav1.NewTime(ended)}}
		status.LastTerminationState = corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 2, Reason: "Error",
				StartedAt:  metav1.NewTime(began.Add(-time.Hour)),
				FinishedAt: metav1.NewTime(began),
			},
		}
		if ended.After(began) {
			status.LastTerminationState.Terminated.StartedAt =
				metav1.NewTime(began)
			status.LastTerminationState.Terminated.FinishedAt =
				metav1.NewTime(ended)
		}
	}
}

// cronHostZone: a CronJob without spec.timeZone runs "0 13 * * *" in
// its controller's zone, UTC+5 (a controller that runs on the host):
// its last run was at 08:00 UTC, two hours before the scenario starts.
// Its next run is a day after that one, not at 13:00 UTC: nothing is
// said when 13:00 UTC passes.
func cronHostZone() scenario {
	return scenario{
		expect: expectation{
			Name: "cron-host-zone",
			Description: "A CronJob without a time zone that its " +
				"controller runs at 13:00 in UTC+5; it last ran two " +
				"hours ago, on time, and 13:00 UTC passes.",
			Quiet: true, Tail: duration(3*time.Hour + 30*time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			cron := scheduleCronJob(c, "batch", "nightly-report",
				"0 13 * * *")
			last := metav1.NewTime(c.start.Add(-2 * time.Hour))
			cron.Status.LastScheduleTime = &last
			cron.Status.LastSuccessfulTime = &last
			c.list(cron)
		},
	}
}

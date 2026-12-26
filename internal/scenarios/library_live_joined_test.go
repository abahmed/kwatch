package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// liveNewcomerScenarios are faults of a real cluster that kwatch told
// without saying why, or told twice. The answers were written before the run.
func liveNewcomerScenarios() []scenario {
	return []scenario{
		liveServiceSelectsNewcomer(), liveOnePodPortTaken(),
		liveCronImageGone(),
	}
}

// liveServiceSelectsNewcomer: Service db selects tier=data. A new
// Deployment db-admin carries that label too and listens elsewhere, so
// half of the calls to db are refused. db itself is well.
func liveServiceSelectsNewcomer() scenario {
	return scenario{
		expect: g2Exp("live-service-selects-newcomer",
			"A new Deployment carries the label an older Service selects "+
				"and does not listen on its port; callers are refused.",
			"deployment/shop/db-admin", "notify", "deployment/shop/db",
			"deployment/shop/api", "node//n1").
			budget(1).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := liveTierApp(c, "db")
			c.create(db.objects())
			c.create(db.pod(0, "n1", createdAt(c.now)))
			service := clusterService(c, "shop", "db", 8080)
			service.Spec.Selector = map[string]string{"tier": "data"}
			service.Spec.ClusterIP = "10.96.0.9"
			c.list(service, clusterSlice(c, "shop", "db", db.pod(0, "n1")))
			api := liveApp(c, "shop", "api")
			c.after(93 * time.Second)
			admin := liveTierApp(c, "db-admin")
			admin.deployment.CreationTimestamp = metav1.NewTime(c.now)
			c.create(admin.objects())
			fresh := admin.pod(0, "n1", createdAt(c.now))
			c.create(fresh)
			c.after(2 * time.Second)
			c.update(clusterSlice(c, "shop", "db", db.pod(0, "n1"), fresh))
			// The program prints both; a crash may quote either.
			refused := "wget: can't connect to remote host " +
				"(10.96.0.9): Connection refused"
			liveCallFailsSaying(c, []string{refused, refused, refused,
				"error: cannot connect to db:8080"}, api)
		},
	}
}

// liveTierApp is a healthy one-pod Deployment labelled tier=data. The
// caller delivers it.
func liveTierApp(c *cluster, name string) *workload {
	w := c.deployment("shop", name, "registry.example.com/"+name+":1", 1)
	w.deployment.Spec.Template.Labels["tier"] = "data"
	w.replicaSet = w.newReplicaSet()
	w.setReady(1)
	return w
}

// liveOnePodPortTaken: two containers of one pod listen on the same
// port. The second prints only what the C library says, a line without
// any word like "error".
func liveOnePodPortTaken() scenario {
	return scenario{
		expect: g2Exp("live-port-taken-plain-words",
			"A container cannot listen on a port that another container "+
				"of its pod holds; its log says so in plain words.",
			"deployment/shop/web", "notify", "node//n1").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			web := liveApp(c, "shop", "web")
			c.after(3 * time.Hour)
			numberedRollout(c, web, "kubectl", "2",
				func(spec *corev1.PodSpec) {
					spec.Containers[0].Args = []string{"--port=8080"}
				})
			liveCallFails(c, "httpd: bind: Address already in use", web)
		},
	}
}

// liveCronImageGone: a CronJob that runs every minute gets an image tag
// that does not exist. Every run waits for the image; three runs later
// that none succeeded is no news.
func liveCronImageGone() scenario {
	return scenario{
		expect: g2Exp("live-cron-image-gone-told-once",
			"A CronJob is changed to an image that does not exist; its "+
				"next runs all wait for it.",
			"cronjob/ops/report", "notify", "node//n1").
			budget(1).tail(3 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.now = c.now.Truncate(time.Minute)
			cron := scheduleCronJob(c, "ops", "report", "* * * * *")
			cron.CreationTimestamp = metav1.NewTime(c.now)
			cron.Status = batchv1.CronJobStatus{}
			c.create(cron)
			c.after(time.Minute)
			done := metav1.NewTime(c.now)
			ran := last(c, cron)
			ran.Status.LastScheduleTime = &done
			ran.Status.LastSuccessfulTime = &done
			c.update(ran)
			c.after(20 * time.Second)
			edited := last(c, cron)
			edited.Generation++
			image := "registry.example.com/report:nope"
			edited.Spec.JobTemplate.Spec.Template.Spec.Containers[0].
				Image = image
			c.update(edited)
			c.after(40 * time.Second)
			for run := range 6 {
				liveUnpulledRun(c, edited, run, image)
				c.after(time.Minute)
			}
		},
	}
}

// liveUnpulledRun is a run of cron whose pod waits for its image.
func liveUnpulledRun(
	c *cluster, cron *batchv1.CronJob, run int, image string,
) {
	job := heldoutJob(c, cron, run)
	now := metav1.NewTime(c.now)
	edited := last(c, cron)
	edited.Status.LastScheduleTime = &now
	edited.Status.Active = append(edited.Status.Active,
		corev1.ObjectReference{Kind: "Job", Namespace: job.Namespace,
			Name: job.Name})
	c.update(edited)
	c.create(job)
	pod := heldoutJobPod(c, job, 0, "")
	pod.Status.Phase = corev1.PodPending
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: "report", Image: image,
		State: corev1.ContainerState{
			Waiting: &corev1.ContainerStateWaiting{
				Reason: "ImagePullBackOff",
				Message: "Back-off pulling image \"" + image + "\": " +
					"not found"}},
	}}
	c.create(pod)
}

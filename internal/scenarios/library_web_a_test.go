package scenarios

import (
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// webAScenarios are scenarios written from public incident write-ups in
// SCENARIO_GAPS_25.md: probes, CronJob pile-ups and shared registry limits.
func webAScenarios() []scenario {
	return []scenario{
		webStartupProbeTooTight(), webCronJobOnFailurePileup(),
		webImagePullRateLimited(), webImagePullRateLimitedQuiet(),
		webLivenessCoupledDatabase(), webNodePLEGNotReady(),
	}
}

// webStartupProbeTooTight: a release adds a startup probe with a tiny
// failure budget; a slow app is killed mid-boot and crashloops, though the
// image and node are fine. The rollout's probe is the cause.
func webStartupProbeTooTight() scenario {
	const message = "Startup probe failed: Get \"http://10.244.1.9:8080/" +
		"healthz\": dial tcp 10.244.1.9:8080: connect: connection refused"
	return g2Release(g2Exp("web-startup-probe-kills-slow-start",
		"A release adds a startup probe with too small a budget; the "+
			"slow-booting app is killed before it starts and crashloops.",
		"deployment/shop/api", "notify", "node//n1", "node//n2").
		tail(5*time.Minute),
		func(_ *cluster, spec *corev1.PodSpec) {
			spec.Containers[0].StartupProbe = &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.
					HTTPGetAction{Path: "/healthz",
					Port: intstr.FromInt32(8080)}},
				PeriodSeconds: 5, FailureThreshold: 2,
			}
		},
		func(c *cluster, w *workload) {
			gapRounds(c, w, 6, 45*time.Second, func(round int32) podState {
				return crashLoop(137, "Error", message, round)
			}, func(pod *corev1.Pod, round int32) {
				gapKubelet(c, pod, "Unhealthy", message, round)
			})
		})
}

// webCronJobOnFailurePileup: a CronJob uses restartPolicy OnFailure with no
// backoffLimit, so a failing script restarts in-pod forever and the pod
// never reaches a terminal phase. Each schedule adds another crashlooping
// run; the runs are never retired. The CronJob's policy is the cause.
func webCronJobOnFailurePileup() scenario {
	const fail = "sync.sh: line 7: config endpoint unreachable, exit 1"
	return scenario{
		expect: g2Exp("web-cronjob-onfailure-crashloop-pileup",
			"A CronJob with restartPolicy OnFailure and no backoffLimit "+
				"keeps spawning runs whose pods crashloop and are never "+
				"retired.",
			"cronjob/batch/sync", "notify", "node//n1").
			budget(2).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			cron := scheduleCronJob(c, "batch", "sync", "*/5 * * * *")
			c.list(cron)
			var jobs []*batchv1.Job
			for run := range 4 {
				c.after(5 * time.Minute)
				job := activeJob(c, cron, "sync-29251"+itoa(run+1), c.now)
				c.create(job)
				jobs = append(jobs, job)
			}
			for restarts := int32(1); restarts <= 6; restarts++ {
				for run, job := range jobs {
					pod := retryPod(c, job, run, "")
					crashLoop(1, "Error", fail, restarts)(c, pod)
					c.update(pod)
				}
				c.after(time.Minute)
			}
		},
	}
}

// webImagePullRateLimited: three unrelated Deployments pull from docker.io
// and all hit the anonymous pull-rate limit at once. The common cause is
// the registry limit, not any one workload's image.
func webImagePullRateLimited() scenario {
	const message = "Error response from daemon: toomanyrequests: You " +
		"have reached your pull rate limit. You may increase the limit " +
		"by authenticating and upgrading: https://www.docker.com/" +
		"increase-rate-limit"
	return scenario{
		expect: g2Exp("web-image-pull-rate-limited-shared-registry",
			"Three unrelated Deployments pulling from docker.io all hit "+
				"the pull-rate limit at once with toomanyrequests; the "+
				"shared registry limit is the cause.",
			"registry//docker.io", "notify", "deployment/shop/cart",
			"deployment/shop/orders", "deployment/service-c/invoices").
			budget(2).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			specs := [][2]string{{"shop", "cart"}, {"shop", "orders"},
				{"service-c", "invoices"}}
			var pulls []*workload
			for _, s := range specs {
				w := c.deployment(s[0], s[1], "docker.io/library/"+s[1]+
					":1", 1)
				c.list(w.objects())
				pulls = append(pulls, w)
			}
			c.after(time.Minute)
			for _, w := range pulls {
				w.setReady(0)
				c.update(w.objects())
				c.create(w.pod(0, "n1", waiting("ImagePullBackOff",
					message)))
			}
			for m := int32(1); m <= 6; m++ {
				c.after(time.Minute)
				for _, w := range pulls {
					gapKubelet(c, w.pod(0, "n1", waiting("ImagePullBackOff",
						message)), "Failed", message, m)
				}
			}
		},
	}
}

// webImagePullRateLimitedQuiet: one pod gets a single 429 and then pulls
// successfully once the window resets. A momentary throttle that recovered
// must stay silent.
func webImagePullRateLimitedQuiet() scenario {
	const message = "Error response from daemon: toomanyrequests: You " +
		"have reached your pull rate limit."
	return scenario{
		expect: g2Quiet("web-image-pull-rate-limit-recovers-quiet",
			"One pod hits the pull-rate limit once, then pulls and runs "+
				"within the window; the transient throttle must stay "+
				"quiet."),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			w := c.deployment("shop", "report", "docker.io/library/"+
				"report:2", 1)
			c.list(w.objects())
			w.setReady(0)
			c.update(w.objects())
			c.create(w.pod(0, "n1", waiting("ErrImagePull", message)))
			c.after(40 * time.Second)
			w.setReady(1)
			c.update(w.objects())
			c.update(w.pod(0, "n1", startedNow))
			c.after(10 * time.Minute)
		},
	}
}

// webLivenessCoupledDatabase: the app's liveness probe checks a database.
// When the database crashloops, the kubelet kills and restarts healthy app
// pods across the fleet. The database is the cause, not the app.
func webLivenessCoupledDatabase() scenario {
	const probe = "Liveness probe failed: HTTP probe failed with " +
		"statuscode: 503"
	const dbErr = "FATAL: the database system is starting up"
	return scenario{
		expect: g2Exp("web-liveness-probe-coupled-to-database",
			"The app's liveness probe checks a database; when the "+
				"database crashloops the kubelet restarts healthy app "+
				"pods across the fleet.",
			"deployment/shop/postgres", "notify", "deployment/shop/api").
			budget(1).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := c.deployment("shop", "postgres",
				"registry.example.com/postgres:16", 1)
			api := c.deployment("shop", "api",
				"registry.example.com/api:4", 2)
			c.list(db.objects())
			c.list(api.objects())
			c.list(db.pod(0, "n1"), api.pod(0, "n1"), api.pod(1, "n1"))
			c.after(time.Minute)
			for restarts := int32(1); restarts <= 6; restarts++ {
				c.update(db.pod(0, "n1", crashLoop(1, "Error", dbErr,
					restarts)))
				db.setReady(0)
				c.update(db.objects())
				for replica := range 2 {
					pod := api.pod(replica, "n1", crashLoop(137, "Error",
						probe, restarts))
					c.update(pod)
					gapKubelet(c, pod, "Unhealthy", probe, restarts)
				}
				api.setReady(0)
				c.update(api.objects())
				c.after(time.Minute)
			}
		},
	}
}

// webNodePLEGNotReady: the kubelet's pod lifecycle event generator stalls;
// the node flips NotReady and its pods go unready. The node is the cause.
func webNodePLEGNotReady() scenario {
	const pleg = "PLEG is not healthy: pleg was last seen active 3m0s ago"
	return scenario{
		expect: g2Exp("web-node-pleg-not-healthy-notready",
			"A node's kubelet PLEG stalls; the node flips NotReady with "+
				"a PLEG message and its pods go unready.",
			"node//n1", "page", "deployment/shop/web").
			budget(1).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "web",
				"registry.example.com/web:5", 2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(time.Minute)
			node := g2NodeCondition(c, "n1", corev1.NodeReady,
				corev1.ConditionFalse, "KubeletNotReady", pleg)
			g2Event(c, node, "Node", "NodeNotReady", pleg, "kubelet", 1)
			unready := w.pod(0, "n1", notReady)
			for m := int32(1); m <= 6; m++ {
				c.after(time.Minute)
				c.update(unready)
				w.setReady(1)
				c.update(w.objects())
			}
		},
	}
}

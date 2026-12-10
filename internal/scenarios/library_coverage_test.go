package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

func coverageScenarios() []scenario {
	return []scenario{
		{
			expect: expectation{Name: "daemonset-rollout-image-pull-fails",
				Description: "A DaemonSet's new image cannot be pulled on " +
					"one node; the other nodes keep the old pods " +
					"running.", Root: "daemonset/observability/logship",
				Tier: "notify", MaxMessages: 3, Tail: duration(10 * time.Minute)},
			build: func(c *cluster) {
				ds := gap3Daemon(c)
				c.after(5 * time.Minute)
				ds.Spec.Template.Spec.Containers[0].Image =
					"registry.example.com/logship:2"
				ds.Generation++
				ds.Status.ObservedGeneration = ds.Generation
				setAgentCounts(ds, 3, 2)
				ds.Status.UpdatedNumberScheduled = 1
				c.update(ds)
				p := agentPod(c, ds, "n1", waiting("ImagePullBackOff",
					"Back-off pulling image \"registry.example.com/logship:2\""))
				p.Spec.Containers[0].Image = "registry.example.com/logship:2"
				c.update(p)
				c.after(10 * time.Minute)
			},
		},
		{
			expect: expectation{Name: "anti-affinity-one-node-pending",
				Description: "A two-replica Deployment with required pod " +
					"anti-affinity per node runs on a one-node " +
					"cluster; the second pod stays Pending.",
				Root: "scheduling//didn't match pod anti-affinity rules",
				Tier: "notify", MaxMessages: 2, Tail: duration(10 * time.Minute)},
			build: func(c *cluster) {
				c.list(c.node("n1", "zone-a"))
				w := c.deployment("shop", "search",
					"registry.example.com/search:6", 2)
				configTemplate(w, func(spec *corev1.PodSpec) {
					spec.Affinity = &corev1.Affinity{
						PodAntiAffinity: &corev1.PodAntiAffinity{
							RequiredDuringSchedulingIgnoredDuringExecution: []corev1.
								PodAffinityTerm{{TopologyKey: corev1.LabelHostname}},
						},
					}
				})
				w.setReady(1)
				c.list(w.objects())
				c.list(w.pod(0, "n1"))
				message := "0/1 nodes are available: 1 node(s) didn't match " +
					"pod anti-affinity rules. preemption: 0/1 nodes are " +
					"available: 1 No preemption victims found for incoming pod."
				c.create(w.pod(1, "", pendingUnscheduled(message)))
				for m := int32(1); m <= 8; m++ {
					c.after(time.Minute)
					pod := last(c, w.pod(1, ""))
					c.warn(c.warningEvent(pod, "Pod", "FailedScheduling",
						message, "default-scheduler", m))
				}
			},
		},
		{
			expect: expectation{Name: "service-called-selects-no-pods",
				Description: "A Service that another workload calls by name " +
					"selects labels no pod or template carries.", Root: "service/shop/web",
				Tier: "notify", MaxMessages: 2, Tail: duration(10 * time.Minute)},
			build: func(c *cluster) {
				c.list(c.node("n1", "zone-a"))
				w := c.deployment("shop", "web", "registry.example.com/web:3", 2)
				c.list(w.objects())
				pods := []*corev1.Pod{w.pod(0, "n1"), w.pod(1, "n1")}
				c.list(pods[0], pods[1])
				caller := c.deployment("shop", "front", "registry.example.com/front:1", 1)
				configTemplate(caller, func(spec *corev1.PodSpec) {
					spec.Containers[0].Env = []corev1.EnvVar{{
						Name: "WEB_ADDR", Value: c.n("web") + ":8080"}}
				})
				c.list(caller.objects())
				c.list(caller.pod(0, "n1"))
				svc := clusterService(c, "shop", "web", 8080)
				svc.Spec.Selector = map[string]string{"app": "wbe"}
				c.create(svc, trafficSlice(c, "web"))
				c.after(15 * time.Minute)
			},
		},
		{
			expect: expectation{Name: "hpa-unsupported-scale-target-kind",
				Description: "An HPA scales a Job, a kind that has no scale " +
					"subresource, and keeps failing to read it.",
				Root: "horizontalpodautoscaler/shop/jobs",
				Tier: "notify", MaxMessages: 2, Tail: duration(30 * time.Minute)},
			build: func(c *cluster) {
				c.list(c.node("n1", "zone-a"))
				message := "the HPA controller was unable to get the " +
					"target's current scale: no matches for kind \"Job\" in group \"batch\""
				hpa := clusterHPA(c, "shop", "jobs", "False", "FailedGetScale", message)
				hpa.Spec.ScaleTargetRef.Kind = "Job"
				hpa.Spec.ScaleTargetRef.APIVersion = "batch/v1"
				c.list(hpa)
				for n := int32(1); n <= 4; n++ {
					c.after(2 * time.Minute)
					c.warn(c.warningEvent(hpa, "HorizontalPodAutoscaler",
						"FailedGetScale", message, "horizontal-pod-autoscaler", n))
				}
			},
		},
		{
			expect: expectation{Name: "persistent-volume-failed-phase",
				Description: "A PersistentVolume is in the Failed phase " +
					"after its reclaim failed.", Root: "persistentvolume//pv-db-0",
				Tier: "notify", MaxMessages: 2, Tail: duration(10 * time.Minute)},
			build: func(c *cluster) {
				c.list(c.node("n1", "zone-a"))
				old := storageBoundClaim(c, "ledger", "data-db-0",
					"manual", "20Gi", "pv-db-0")
				pv := storageVolume(c, old, "pv-db-0")
				pv.Status.Phase = corev1.VolumeFailed
				pv.Status.Message = "error getting deleter volume plugin for volume"
				pv.Status.Reason = "VolumeFailedDelete"
				c.list(pv)
				c.after(10 * time.Minute)
			},
		},
		{
			expect: expectation{Name: "cronjob-negative-starting-deadline",
				Description: "A CronJob has a negative " +
					"startingDeadlineSeconds, so every run is past " +
					"its deadline.", Root: "cronjob/reports/nightly-report",
				Tier: "notify", MaxMessages: 2, Tail: duration(10 * time.Minute)},
			build: func(c *cluster) {
				cron := scheduleCronJob(c, "reports", "nightly-report", "0 2 * * *")
				neg := int64(-5)
				cron.Spec.StartingDeadlineSeconds = &neg
				c.list(cron)
				c.after(2 * time.Minute)
				c.warn(c.warningEvent(cron, "CronJob", "FailedNeedsStart",
					"Cannot determine if job needs to be started: "+
						"StartingDeadlineSeconds must be non-negative", "cronjob-controller", 1))
				c.after(10 * time.Minute)
			},
		},
	}
}

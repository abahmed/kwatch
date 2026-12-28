package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// liveCallScenarios are faults of a real cluster in which the workload
// that fails is not the one that was broken.
func liveCallScenarios() []scenario {
	return append([]scenario{
		liveInnocentRelease(), liveReleaseDropsLabel(),
		liveChainOfThree(), liveEditedConfigBehindCallers(),
	}, append(liveOtherSideScenarios(),
		append(liveNewcomerScenarios(), liveWaitScenarios()...)...)...)
}

// liveInnocentRelease: db is scaled to zero and a harmless release of
// api goes out in the same second. The new api pod crashes at once, as
// the old one would have: its own words name db.
func liveInnocentRelease() scenario {
	return scenario{
		expect: g2Exp("live-harmless-release-beside-scale-down",
			"db is scaled to zero while a harmless release of api rolls "+
				"out; api crashes several times in its first seconds.",
			"deployment/shop/db", "notify", "deployment/shop/api",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db, api := liveApp(c, "shop", "db"), liveApp(c, "shop", "api")
			old := api.pod(0, "n1")
			c.after(5 * time.Minute)
			liveScaleDown(c, "shop", db)
			numberedRollout(c, api, "kubectl", "2",
				func(spec *corev1.PodSpec) {
					spec.Containers[0].Env = []corev1.EnvVar{{
						Name: "THEME", Value: "dark"}}
				})
			c.create(api.pod(0, "n1", createdAt(c.now)))
			c.after(time.Second)
			c.remove(old)
			started := c.now
			line := "error: cannot connect to " + c.n("db") + ":8080"
			for i, wait := range []time.Duration{2, 2, 15, 30, 50, 90,
				160, 300} {
				pod := api.pod(0, "n1", createdAt(started),
					crashLoop(1, "Error", "", int32(i+1)))
				c.update(pod)
				c.emit(kube.CrashLogObservation(kube.ContainerID(
					pod.Namespace, pod.Name, "app"), c.now,
					[]string{line}))
				api.setReady(0)
				c.update(api.objects())
				if i < 2 {
					c.after(time.Second)
					c.update(api.pod(0, "n1", createdAt(started)))
					api.setReady(1)
					c.update(api.objects())
				}
				c.after(wait * time.Second)
			}
		},
	}
}

// liveReleaseDropsLabel: a release of web drops the pod label that
// Service web selects by. Its pods are healthy; whoever calls it fails.
func liveReleaseDropsLabel() scenario {
	return scenario{
		expect: g2Exp("live-release-drops-the-label-a-service-selects",
			"A release of web drops the pod label its Service selects "+
				"by; web stays healthy and its caller crashes.",
			"deployment/shop/web", "notify", "deployment/shop/caller",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			web := c.deployment("shop", "web",
				"registry.example.com/web:1", 1)
			web.deployment.Spec.Template.Labels["tier"] = "web"
			web.replicaSet = web.newReplicaSet()
			web.setReady(1)
			service := clusterService(c, "shop", "web", 8080)
			service.Spec.Selector = map[string]string{"tier": "web"}
			old := web.pod(0, "n1")
			c.list(web.objects())
			c.list(old, service, clusterSlice(c, "shop", "web", old))
			caller := liveApp(c, "shop", "caller")
			c.after(5 * time.Minute)
			web.deployment = web.deployment.DeepCopy()
			delete(web.deployment.Spec.Template.Labels, "tier")
			numberedRollout(c, web, "kubectl", "2",
				func(*corev1.PodSpec) {})
			c.create(web.pod(0, "n1", createdAt(c.now)))
			c.remove(old)
			c.update(clusterSlice(c, "shop", "web"))
			c.after(5 * time.Second)
			liveCallFails(c, "error: cannot connect to "+c.n("web")+
				":8080", caller)
		},
	}
}

// liveChainOfThree: a release of db crashes; mid calls db and front
// calls mid, and each stops when its call fails.
func liveChainOfThree() scenario {
	return scenario{
		expect: g2Exp("live-chain-of-three-behind-a-release",
			"A release of db crashes. mid stops because db is gone, "+
				"front because mid is gone; both print the address.",
			"deployment/shop/db", "notify", "deployment/shop/mid",
			"deployment/shop/front", "node//n1").
			budget(2).tail(10 * time.Minute),
		build: buildLiveChainOfThree,
	}
}

func buildLiveChainOfThree(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	apps := map[string]*workload{}
	for i, name := range []string{"db", "mid", "front"} {
		w := c.deployment("shop", name,
			"registry.example.com/"+name+":1", 1)
		service := clusterService(c, "shop", name, 8080)
		service.Spec.ClusterIP = "10.96.5." + string(rune('1'+i))
		service.Spec.ClusterIPs = []string{service.Spec.ClusterIP}
		c.list(w.objects())
		c.list(w.pod(0, "n1"), service,
			clusterSlice(c, "shop", name, w.pod(0, "n1")))
		apps[name] = w
	}
	c.after(5 * time.Minute)
	old := apps["db"].pod(0, "n1")
	numberedRollout(c, apps["db"], "kubectl", "2",
		func(spec *corev1.PodSpec) {
			spec.Containers[0].Args = []string{"--cache-mb"}
		})
	c.remove(old)
	born := c.now
	refused := func(ip string) string {
		return "wget: can't connect to remote host (" + ip +
			"): Connection refused"
	}
	for i := int32(1); i <= 14; i++ {
		liveChainCrash(c, apps["db"], "fatal: unknown flag --cache-mb", i,
			createdAt(born))
		c.after(2 * time.Second)
		liveChainCrash(c, apps["mid"], refused("10.96.5.1"), i)
		c.after(2 * time.Second)
		liveChainCrash(c, apps["front"], refused("10.96.5.2"), i)
		c.after(40 * time.Second)
	}
}

// liveChainCrash is one more crash of the pod of w, with its last line,
// and its Service left without a ready endpoint.
func liveChainCrash(
	c *cluster, w *workload, line string, restarts int32, more ...podState,
) {
	pod := w.pod(0, "n1", append(more,
		crashLoop(1, "Error", "", restarts))...)
	c.update(pod)
	c.emit(kube.CrashLogObservation(kube.ContainerID(pod.Namespace,
		pod.Name, "app"), c.now, []string{line}))
	w.setReady(0)
	c.update(w.objects())
	name := pod.Labels["app"]
	slice := clusterSlice(c, "shop", name[:len(name)-len(c.suffix)], pod)
	slice.Endpoints[0].Conditions.Ready = boolPtr(false)
	c.update(slice)
}

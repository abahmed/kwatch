package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// liveScenarios are faults made on a real cluster that kwatch answered
// wrongly or not at all, kept as the API server and the programs wrote
// them.
func liveScenarios() []scenario {
	return []scenario{
		liveScaledToZeroTwice(), liveInitWaitsOnScaledDown(),
		liveNeverListens(), liveWrongTargetPort(),
		liveBindingDeletedBesideRoleEdit(), liveEvictedExitsClean(),
	}
}

// liveApp is a Deployment with its Service in namespace; its one pod
// runs on n1. Only a pod that serves backs the Service.
func liveApp(c *cluster, namespace, name string) *workload {
	w := c.deployment(namespace, name,
		"registry.example.com/"+name+":1", 1)
	c.list(w.objects())
	c.list(w.pod(0, "n1"), clusterService(c, namespace, name, 8080),
		clusterSlice(c, namespace, name, w.pod(0, "n1")))
	return w
}

// liveScaleDown scales w to zero, as kubectl scale does.
func liveScaleDown(c *cluster, namespace string, w *workload) {
	zero := int32(0)
	pod := w.pod(0, "n1")
	w.deployment = w.deployment.DeepCopy()
	w.deployment.Spec.Replicas = &zero
	w.deployment.Generation++
	w.deployment.Status.ObservedGeneration = w.deployment.Generation
	w.replicaSet = w.replicaSet.DeepCopy()
	w.replicaSet.Spec.Replicas = &zero
	w.setReady(0)
	c.update(w.objects())
	c.remove(pod)
	name := pod.Labels["app"]
	slice := clusterSlice(c, namespace, name[:len(name)-len(c.suffix)])
	c.update(slice)
}

// liveCallFails crash-loops callers, whose own words say that the call
// to service did not work.
func liveCallFails(c *cluster, line string, callers ...*workload) {
	liveCallFailsSaying(c, []string{line}, callers...)
}

// liveCallFailsSaying quotes one of the lines after each crash, in turn.
func liveCallFailsSaying(
	c *cluster, lines []string, callers ...*workload,
) {
	for restarts := int32(1); restarts <= 6; restarts++ {
		for _, w := range callers {
			pod := w.pod(0, "n1", crashLoop(1, "Error", "", restarts))
			c.update(pod)
			c.emit(kube.CrashLogObservation(kube.ContainerID(pod.Namespace,
				pod.Name, "app"), c.now,
				lines[int(restarts-1)%len(lines):][:1]))
			w.setReady(0)
			c.update(w.objects())
		}
		c.after(45 * time.Second)
	}
}

// liveScaledToZeroTwice: two teams each scale their own db to zero. The
// callers print the same words about two different Services, so the words
// are no common cause.
func liveScaledToZeroTwice() scenario {
	e := g2Exp("live-same-words-about-two-services",
		"Two namespaces each lose their own db to a scale-down; the "+
			"callers print the same sentence.",
		"deployment/shop/db", "notify", "deployment/shop/api",
		"deployment/media/api", "deployment/media/front", "node//n1")
	e.OtherRoots = []string{"deployment/media/db"}
	return scenario{
		expect: e.budget(3).tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			shop, media := liveApp(c, "shop", "db"),
				liveApp(c, "media", "db")
			callers := []*workload{liveApp(c, "shop", "api"),
				liveApp(c, "media", "api"), liveApp(c, "media", "front")}
			c.after(5 * time.Minute)
			liveScaleDown(c, "shop", shop)
			c.after(5 * time.Second)
			liveScaleDown(c, "media", media)
			c.after(5 * time.Second)
			liveCallFails(c, "error: request to http://"+c.n("db")+
				":8080/ failed", callers...)
		},
	}
}

// liveInitWaitsOnScaledDown: db is scaled to zero and the web pod is
// replaced; its init container waits for db and prints why.
func liveInitWaitsOnScaledDown() scenario {
	return scenario{
		expect: g2Exp("live-init-waits-on-scaled-down-db",
			"db was scaled to zero; a new web pod waits for it in an init "+
				"container that prints the refused call.",
			"deployment/shop/db", "notify", "deployment/shop/web",
			"node//n1").tail(5 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := liveApp(c, "shop", "db")
			web := c.deployment("shop", "web",
				"registry.example.com/web:4", 1)
			configTemplate(web, func(spec *corev1.PodSpec) {
				spec.InitContainers = []corev1.Container{{Name: "wait",
					Image: "registry.example.com/wait:1"}}
			})
			c.list(web.objects())
			c.after(5 * time.Minute)
			liveScaleDown(c, "shop", db)
			c.after(5 * time.Second)
			started := c.now
			for i := range 8 {
				pod := stuckPod(web, started)
				c.update(pod)
				web.setReady(0)
				c.update(web.objects())
				if i == 2 {
					c.emit(kube.ProbeLogObservation(kube.ContainerID(
						pod.Namespace, pod.Name, "wait"), c.now,
						[]string{"waiting for " + c.n("db") +
							":8080: connection refused"}))
				}
				c.after(time.Minute)
			}
		},
	}
}

// liveNeverListens: cache crashes, and web keeps running without ever
// opening its port: it says in its log that it waits for cache.
func liveNeverListens() scenario {
	return scenario{
		expect: g2Exp("live-app-never-listens-while-cache-crashes",
			"cache crashes at start; web runs but opens no port and says "+
				"that it cannot connect to cache.",
			"deployment/shop/cache", "notify", "deployment/shop/web",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			cache, web := liveApp(c, "shop", "cache"),
				liveApp(c, "shop", "web")
			c.after(5 * time.Minute)
			down := clusterSlice(c, "shop", "cache", cache.pod(0, "n1"))
			down.Endpoints[0].Conditions.Ready = boolPtr(false)
			c.update(down)
			pod := web.pod(0, "n1", notReady)
			for i := int32(1); i <= 8; i++ {
				c.update(cache.pod(0, "n1", crashLoop(1, "Error",
					"FATAL: cannot open /data/dump.rdb", i)))
				cache.setReady(0)
				c.update(cache.objects())
				c.update(pod)
				c.warn(c.warningEvent(pod, "Pod", "Unhealthy",
					"Readiness probe failed: Get \"http://10.244.0.58:8080/"+
						"\": dial tcp 10.244.0.58:8080: connect: connection "+
						"refused", "kubelet", i))
				web.setReady(0)
				c.update(web.objects())
				c.emit(kube.ProbeLogObservation(kube.ContainerID(
					pod.Namespace, pod.Name, "app"), c.now,
					[]string{"error: could not connect to " + c.n("cache") +
						":8080: connection refused"}))
				c.after(45 * time.Second)
			}
		},
	}
}

// liveWrongTargetPort: the Service of db is edited to a port nothing
// listens on; the client names the Service by its address only.
func liveWrongTargetPort() scenario {
	return scenario{
		expect: g2Exp("live-wrong-target-port-client-names-address",
			"The target port of Service db is edited to one db does not "+
				"listen on; the caller's error holds only the address.",
			"service/shop/db", "notify", "deployment/shop/api",
			"deployment/shop/db", "node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := c.deployment("shop", "db",
				"registry.example.com/db:1", 1)
			configTemplate(db, func(spec *corev1.PodSpec) {
				spec.Containers[0].Ports = []corev1.ContainerPort{{
					ContainerPort: 8080}}
			})
			c.list(db.objects())
			service := clusterService(c, "shop", "db", 8080)
			service.Spec.ClusterIP = "10.96.204.41"
			service.Spec.ClusterIPs = []string{"10.96.204.41"}
			c.list(db.pod(0, "n1"), service,
				clusterSlice(c, "shop", "db", db.pod(0, "n1")))
			api := liveApp(c, "shop", "api")
			c.after(5 * time.Minute)
			service = service.DeepCopy()
			service.Spec.Ports[0].TargetPort.IntVal = 9090
			c.update(service)
			c.after(5 * time.Second)
			liveCallFails(c, "wget: can't connect to remote host "+
				"(10.96.204.41): Connection refused", api)
		},
	}
}

// liveBindingDeletedBesideRoleEdit: the RoleBinding of api is deleted
// while the installer of another product edits its own ClusterRole.
func liveBindingDeletedBesideRoleEdit() scenario {
	return scenario{
		expect: g2Exp("live-binding-deleted-beside-role-edit",
			"The RoleBinding of api is deleted; a ClusterRole that only "+
				"another account holds was edited just before.",
			"rolebinding/shop/api-config-reader", "notify",
			"clusterrole//operator", "deployment/shop/api", "node//n1",
			"node//n2"),
		build: func(c *cluster) {
			api, _ := accessPool(c)
			role := accessRole(c, "operator")
			role.SetKind("ClusterRole")
			role.SetNamespace("")
			binding := accessRoleBinding(c, "operator", "operator")
			binding.SetKind("ClusterRoleBinding")
			binding.SetNamespace("")
			binding.Object["roleRef"] = map[string]any{"kind": "ClusterRole",
				"apiGroup": "rbac.authorization.k8s.io",
				"name":     role.GetName()}
			reads := accessRoleBinding(c, "api-config-reader", "api")
			c.list(role, binding, reads)
			c.after(5 * time.Minute)
			edited := role.DeepCopy()
			edited.Object["rules"] = []any{map[string]any{
				"apiGroups": []any{""}, "resources": []any{"nodes"},
				"verbs": []any{"get"}}}
			c.update(edited)
			c.after(5 * time.Minute)
			c.remove(reads)
			c.after(10 * time.Second)
			advLogCrash(c, api, advForbiddenLine(c, "api"), 6)
		},
	}
}

// liveEvictedExitsClean: web writes more than its emptyDir may hold. The
// kubelet evicts each new pod, and the program stops with exit code 0,
// so Kubernetes writes the phase Succeeded.
func liveEvictedExitsClean() scenario {
	const message = "Usage of EmptyDir volume \"d\" exceeds the limit " +
		"\"10Mi\"."
	return scenario{
		expect: g2Exp("live-evicted-pods-exit-clean",
			"Every pod of web is evicted for its emptyDir limit and ends "+
				"with exit code 0, phase Succeeded.",
			"deployment/shop/web", "notify", "node//n1").
			tail(5 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			web := c.deployment("shop", "web",
				"registry.example.com/web:4", 1)
			c.list(web.objects())
			c.after(time.Minute)
			for i := range 7 {
				pod := web.pod(i, "n1", createdAt(c.now))
				c.update(pod)
				c.after(55 * time.Second)
				done := pod.DeepCopy()
				liveFinish(c, done)
				c.warn(c.warningEvent(done, "Pod", "Evicted", message,
					"kubelet", 1))
				c.update(done)
				web.setReady(0)
				c.update(web.objects())
				c.after(5 * time.Second)
			}
		},
	}
}

// liveFinish ends the pod's program with exit code 0.
func liveFinish(c *cluster, pod *corev1.Pod) {
	notReady(c, pod)
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses[0].State = corev1.ContainerState{
		Terminated: &corev1.ContainerStateTerminated{Reason: "Completed",
			FinishedAt: metav1.NewTime(c.now),
			ContainerID: fmt.Sprintf("containerd://%s",
				pod.Name)}}
}

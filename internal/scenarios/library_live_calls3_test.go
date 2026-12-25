package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// liveCheckCallsCrashed: a release of db crashes. The readiness check of
// mid is a command that calls db; front stops when mid is not ready.
func liveCheckCallsCrashed() scenario {
	return scenario{
		expect: g2Exp("live-readiness-command-calls-crashed-server",
			"A release of db crashes; the readiness command of mid calls "+
				"db and times out, and front fails calling mid.",
			"deployment/shop/db", "notify", "deployment/shop/mid",
			"deployment/shop/front", "node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := liveApp(c, "shop", "db")
			front := liveApp(c, "shop", "front")
			check := "wget -q -T 2 -O /dev/null http://" + c.n("db") +
				":8080/"
			mid := liveCheckedApp(c, "mid", check)
			c.after(5 * time.Minute)
			old := db.pod(0, "n1")
			numberedRollout(c, db, "kubectl", "2",
				func(spec *corev1.PodSpec) {
					spec.Containers[0].Args = []string{"--cache-mb"}
				})
			c.remove(old)
			born := c.now
			for i := int32(1); i <= 8; i++ {
				liveChainCrash(c, db, "fatal: unknown flag --cache-mb", i,
					createdAt(born))
				c.after(5 * time.Second)
				liveCheckTimesOut(c, mid, "sh -c "+check, 1+4*(i-1))
				c.after(2 * time.Second)
				liveChainCrash(c, front, "GET http://"+c.n("mid")+
					":8080/ failed: wget: can't connect to remote host "+
					"(10.96.0.9): Connection refused", i)
				c.after(40 * time.Second)
			}
		},
	}
}

// liveCheckedApp is liveApp whose readiness check is a shell command.
func liveCheckedApp(c *cluster, name, check string) *workload {
	w := c.deployment("shop", name, "registry.example.com/"+name+":1", 1)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.Containers[0].ReadinessProbe = &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{
				Command: []string{"sh", "-c", check}}}}
	})
	c.list(w.objects())
	c.list(w.pod(0, "n1"), clusterService(c, "shop", name, 8080),
		clusterSlice(c, "shop", name, w.pod(0, "n1")))
	return w
}

// liveCheckTimesOut is a pod left unready by its readiness command, in
// the kubelet's words. It checks every ten seconds and counts the
// failures on one event.
func liveCheckTimesOut(
	c *cluster, w *workload, command string, count int32,
) {
	pod := w.pod(0, "n1", notReady)
	c.update(pod)
	ev := c.warningEvent(pod, "Pod", "Unhealthy", "Readiness probe "+
		"failed: command timed out: \""+command+"\" timed out after 1s",
		"kubelet", count)
	ev.InvolvedObject.FieldPath = "spec.containers{app}"
	c.warn(ev)
	w.setReady(0)
	c.update(w.objects())
	name := pod.Labels["app"]
	slice := clusterSlice(c, "shop", name[:len(name)-len(c.suffix)], pod)
	slice.Endpoints[0].Conditions.Ready = boolPtr(false)
	c.update(slice)
}

// liveClaimMadeThenDeleted: a claim made minutes ago is deleted while
// web uses it. It goes once the old pod is gone, and the replacement
// waits for it.
func liveClaimMadeThenDeleted() scenario {
	return scenario{
		expect: g2Exp("live-claim-made-then-deleted",
			"A claim made two minutes before is deleted while web uses "+
				"it; the replaced pod waits for a claim that is gone.",
			"persistentvolumeclaim/shop/data", "notify", "node//n1",
			"node//n2").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(scheduleClass(c, "fast", "Immediate"))
			c.after(time.Minute)
			claim := storageBoundClaim(c, "shop", "data", "fast", "1Gi",
				"pv-data")
			c.create(storageVolume(c, claim, "pv-data"), claim)
			w := gap4aDB(c, claim)
			c.after(100 * time.Second)
			going := last(c, claim)
			deleting(&going.ObjectMeta, c.now, "kubernetes.io/pvc-protection")
			c.update(going)
			c.after(4 * time.Second)
			waits := "0/2 nodes are available: persistentvolumeclaim \"" +
				claim.Name + "\" is being deleted. not found"
			fresh := w.pod(1, "", pendingUnscheduled(waits))
			c.create(fresh)
			c.remove(w.pod(0, "n1"))
			c.after(3 * time.Second)
			c.remove(going)
			w.setReady(0)
			c.update(w.objects())
			for i := int32(1); i <= 5; i++ {
				c.warn(c.warningEvent(fresh, "Pod", "FailedScheduling", waits,
					"default-scheduler", i))
				c.after(time.Minute)
			}
		},
	}
}

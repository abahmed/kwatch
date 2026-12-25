package scenarios

import (
	"fmt"
	"time"
)

// registryHostAbsent: a new Deployment of three replicas names a
// registry host that does not exist. Every pod alternates between
// ErrImagePull and ImagePullBackOff at its own time, and both states
// quote the same failed lookup. The blame must not move with them.
func registryHostAbsent() scenario {
	const host = "registry.eu-west.internal.invalid"
	return scenario{
		expect: expectation{
			Name: "registry-host-does-not-exist",
			Description: "A new Deployment pulls from a registry host " +
				"that no DNS server knows; its three pods alternate " +
				"between a failed pull and the back-off.",
			Root:        "registry//" + host,
			Tier:        "notify",
			MaxMessages: 1,
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(10 * time.Minute)
			image := host + "/sales/customer-relations-webapp:latest"
			w := c.deployment("shop", "webapp", image, 3)
			w.setReady(0)
			c.create(w.deployment, w.replicaSet)
			for step := range 60 {
				for pod := range 3 {
					hostAbsentPull(c, w, image, pod, step)
				}
				c.after(10 * time.Second)
			}
		},
	}
}

// hostAbsentPull is one pod's state at a step: a failed pull every
// fifth step, at another step for each pod, and the back-off between.
func hostAbsentPull(
	c *cluster, w *workload, image string, index, step int,
) {
	cause := fmt.Sprintf("failed to pull and unpack image %q: failed to "+
		"resolve reference %q: failed to do request: Head "+
		"\"https://registry.eu-west.internal.invalid/v2/sales/"+
		"customer-relations-webapp/manifests/latest\": dial tcp: lookup "+
		"registry.eu-west.internal.invalid on 172.18.0.1:53: no such host",
		image, image)
	state := waiting("ImagePullBackOff", fmt.Sprintf(
		"Back-off pulling image %q: ErrImagePull: %s", image, cause))
	failed := (step+index)%5 == 0 || step == 0
	if failed {
		state = waiting("ErrImagePull", cause)
	}
	pod := w.pod(index, "n1", startedNow, state)
	pod.CreationTimestamp.Time = c.now.Add(
		-time.Duration(step) * 10 * time.Second)
	c.update(pod)
	if failed {
		c.warn(c.warningEvent(pod, "Pod", "Failed", fmt.Sprintf(
			"Failed to pull image %q: %s", image, cause), "kubelet",
			int32(step/5+1)))
	}
}

package scenarios

import (
	corev1 "k8s.io/api/core/v1"
)

// noiseNeighbourDegradations change unrelated, healthy objects in the
// namespace that fails: a ConfigMap edit, a rollout and a scale, each
// on its own.
func noiseNeighbourDegradations(in degradeInput) []degradation {
	site, ok := noiseSiteOf(in)
	if !ok || site.namespace == "" {
		return nil
	}
	var out []degradation
	for _, act := range []struct {
		label string
		do    func(*cluster, *workload, *corev1.ConfigMap)
	}{
		{"an unrelated ConfigMap edit", editNeighbourConfig},
		{"a healthy unrelated rollout", rollNeighbour},
		{"a scale of an unrelated Deployment", scaleNeighbour},
	} {
		c := newCluster(in.log.Start, "")
		w := c.deployment(site.namespace, "noise-web",
			"registry.example.com/noise-web:1", 2)
		cm := &corev1.ConfigMap{
			ObjectMeta: c.meta(site.namespace, "noise-settings"),
			Data:       map[string]string{"level": "info"},
		}
		c.list(w.objects())
		c.list(w.pod(0, ""), w.pod(1, ""), cm)
		c.now = site.at
		act.do(c, w, cm)
		out = append(out, in.noiseVariant(noiseNeighbourClass,
			act.label, c.log().Entries...)...)
	}
	return out
}

func editNeighbourConfig(
	c *cluster, _ *workload, cm *corev1.ConfigMap,
) {
	next := cm.DeepCopy()
	next.Data = map[string]string{"level": "debug"}
	c.update(next)
}

func rollNeighbour(c *cluster, w *workload, _ *corev1.ConfigMap) {
	oldRS := w.replicaSet
	oldPods := []*corev1.Pod{w.pod(0, ""), w.pod(1, "")}
	rs := w.rollout(func(s *corev1.PodSpec) {
		s.Containers[0].Image = "registry.example.com/noise-web:2"
	})
	w.setReady(2)
	c.update(w.deployment)
	c.create(rs, w.pod(0, ""), w.pod(1, ""))
	down := oldRS.DeepCopy()
	zero := int32(0)
	down.Spec.Replicas = &zero
	down.Status.Replicas, down.Status.ReadyReplicas = 0, 0
	down.Status.AvailableReplicas = 0
	c.update(down)
	c.remove(oldPods[0], oldPods[1])
}

func scaleNeighbour(c *cluster, w *workload, _ *corev1.ConfigMap) {
	d := w.deployment.DeepCopy()
	three := int32(3)
	d.Spec.Replicas = &three
	d.Generation++
	d.Status.ObservedGeneration = d.Generation
	rs := w.replicaSet.DeepCopy()
	rs.Spec.Replicas = &three
	w.deployment, w.replicaSet = d, rs
	w.setReady(3)
	c.update(w.deployment, w.replicaSet)
	c.create(w.pod(2, ""))
}

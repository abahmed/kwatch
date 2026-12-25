package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// configEditUndoneStillCrashes: settings of the frontend are edited a
// minute before it starts to crash, so the edit is the likely cause. It is
// put back, the pods start again and crash the same: it was not the edit.
func configEditUndoneStillCrashes() scenario {
	return scenario{
		expect: expectation{
			Name: "config-edit-undone-still-crashes",
			Description: "A ConfigMap edit precedes a crash loop and is " +
				"undone; runs started after that crash the same, so the " +
				"edit is no longer blamed.",
			Root: "deployment/service-a/frontend", Tier: "notify",
			MaxMessages: 3,
			// The edit is the likely cause until it is undone.
			RevisesRoot:  true,
			MustNotBlame: []string{"node//n1", "node//n2", "zone//zone-a"},
		},
		build: func(c *cluster) {
			cm := configMap(c, "service-a", "frontend-config",
				map[string]string{"app.yaml": "cache_size: 100"})
			w := c.deployment("service-a", "frontend",
				"registry.example.com/frontend:7.2", 2)
			configTemplate(w, func(spec *corev1.PodSpec) {
				spec.Volumes = []corev1.Volume{{Name: "config",
					VolumeSource: corev1.VolumeSource{
						ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{
								Name: cm.Name}}}}}
			})
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"), cm)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(90 * time.Second)
			edited := last(c, cm)
			edited.Data["app.yaml"] = "cache_size: 200"
			c.update(edited)
			c.after(50 * time.Second)
			for restarts := int32(2); restarts <= 24; restarts += 2 {
				if restarts == 8 {
					undone := last(c, cm)
					undone.Data["app.yaml"] = "cache_size: 100"
					c.update(undone)
					c.after(20 * time.Second)
				}
				for i := range 2 {
					c.update(w.pod(i, "n"+itoa(i+1), crashLoop(1, "Error",
						"config: app.yaml: cannot open session cache",
						restarts)))
				}
				w.setReady(0)
				c.update(w.deployment, w.replicaSet)
				c.after(2 * time.Minute)
			}
		},
	}
}

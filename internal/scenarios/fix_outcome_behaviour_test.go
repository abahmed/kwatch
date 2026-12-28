package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/incident"
)

// A fix rollout that fails as before sends nothing of its own; the weekly
// reminder is where the thread reads that it did not end the incident.
func TestReminderSaysTheFixAttemptDidNotEndIt(t *testing.T) {
	t.Parallel()
	result := replayBuilt(t, incident.RemindEvery+time.Hour, func(c *cluster) {
		buildFixOutcome(c, "2.4", missingKeyCrash)
	})
	var updates []incident.Decision
	for _, d := range result.Decisions {
		if d.Action == incident.Update {
			updates = append(updates, d)
		}
	}
	require.Len(t, updates, 1, "only the reminder")
	assert.Equal(t, incident.ReasonReminder, updates[0].Reason)
	last := result.Messages[len(result.Messages)-1]
	assert.Contains(t, last.Note,
		"It did not recover after rollout 15 (alice) on 1 Jan.")
}

// Two workloads fail on one config edit and one of them recovers: the
// reminder names which is back and which is not.
func TestReminderNamesWhatRecoveredAndWhatStillFails(t *testing.T) {
	t.Parallel()
	result := replayBuilt(t, incident.RemindEvery+time.Hour, buildHalfRecovery)
	last := result.Messages[len(result.Messages)-1]
	assert.Contains(t, last.Note,
		"Healthy again: api. Still failing: cart.")
}

func buildHalfRecovery(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	flags := configMap(c, "shop", "flags",
		map[string]string{"app.yaml": "tax: v1"})
	c.list(flags)
	var both []*workload
	for _, name := range []string{"api", "cart"} {
		w := c.deployment("shop", name,
			"registry.example.com/"+name+":1", 1)
		configTemplate(w, func(spec *corev1.PodSpec) {
			spec.Volumes = []corev1.Volume{{Name: "config",
				VolumeSource: corev1.VolumeSource{
					ConfigMap: &corev1.ConfigMapVolumeSource{
						LocalObjectReference: corev1.LocalObjectReference{
							Name: flags.Name}}}}}
		})
		c.list(w.objects())
		c.list(w.pod(0, "n1"))
		both = append(both, w)
	}
	c.after(90 * time.Second)
	edited := last(c, flags)
	edited.Data["app.yaml"] = "tax: v2"
	c.update(edited)
	c.after(40 * time.Second)
	for restarts := int32(2); restarts <= 6; restarts++ {
		for _, w := range both {
			c.update(w.pod(0, "n1", crashLoop(1, "Error",
				"config: app.yaml: unknown tax v2", restarts)))
			w.setReady(0)
			c.update(w.deployment, w.replicaSet)
		}
		c.after(time.Minute)
	}
	c.update(both[0].pod(0, "n1"))
	both[0].setReady(1)
	c.update(both[0].deployment, both[0].replicaSet)
	c.after(time.Minute)
}

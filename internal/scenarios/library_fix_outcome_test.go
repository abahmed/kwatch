package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// What the crashing releases of service-b leave behind.
const (
	missingKeyCrash = "panic: missing key DB_PASSWORD_V2"
	taxTableCrash   = "panic: cannot parse tax table version 9"
	databaseCrash   = "FATAL: password authentication failed for user " +
		"\"orders\""
)

// fixOutcome is service-b broken by revision 14, image 2.3, and then
// rolled out again as revision 15 with image. The new pods crash with
// said, or are healthy when it is empty.
func fixOutcome(name, description, image, said string) scenario {
	return scenario{
		expect: expectation{
			Name: name, Description: description,
			Root: "deployment/shop/service-b", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) { buildFixOutcome(c, image, said) },
	}
}

func fixAttemptNewError() scenario {
	return fixOutcome("fix-attempt-new-error",
		"A new version made to fix a crash loop crashes with another "+
			"error; the thread hears once what fails now and what to "+
			"look at.", "2.4", taxTableCrash)
}

func rollbackRecovers() scenario {
	return fixOutcome("rollback-recovers",
		"A rollback to the version before the crash loop brings the "+
			"pods back; the resolve says it recovered after the rollback.",
		"2.2", "")
}

func rollbackNewError() scenario {
	return fixOutcome("rollback-new-error",
		"After a rollback the old version crashes with another error; "+
			"the thread names the rollback and the new error.",
		"2.2", databaseCrash)
}

func buildFixOutcome(c *cluster, image, said string) *workload {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	w := c.deployment("shop", "service-b",
		"registry.example.com/service-b:2.2", 2)
	w.deployment.Annotations = map[string]string{revisionAnnotation: "13"}
	c.list(w.objects())
	served := []runtime.Object{w.pod(0, "n1"), w.pod(1, "n2")}
	c.list(served...)
	c.after(70 * time.Second)
	releaseServiceB(c, w, "2.3", "14")
	c.remove(served...)
	crashingWith(c, w, missingKeyCrash, 3, true)
	c.after(5 * time.Minute)

	broken := []runtime.Object{w.pod(0, "n1"), w.pod(1, "n2")}
	releaseServiceB(c, w, image, "15")
	if said == "" {
		c.create(w.pod(0, "n1", startedNow, notReady),
			w.pod(1, "n2", startedNow, notReady))
		c.after(time.Minute)
		c.remove(broken...)
		c.update(w.pod(0, "n1"), w.pod(1, "n2"))
		c.after(8 * time.Minute)
		return w
	}
	crashingWith(c, w, said, 1, true)
	c.after(time.Minute)
	c.remove(broken...)
	for restarts := int32(2); restarts <= 7; restarts++ {
		crashingWith(c, w, said, restarts, false)
		c.after(2 * time.Minute)
	}
	return w
}

// fixUndoneNextDay: image 2.4 ends the crash loop of 2.3. A day later bob
// releases 2.3 again and the same crash is back.
func fixUndoneNextDay() scenario {
	s := fixOutcome("fix-undone-next-day",
		"A day after a new version ended a crash loop someone releases "+
			"the broken one again; the alert says the error is the same "+
			"and who undid the change it recovered after.", "2.4", "")
	s.expect.MaxMessages = 5
	s.build = func(c *cluster) {
		w := buildFixOutcome(c, "2.4", "")
		c.after(24 * time.Hour)
		served := []runtime.Object{w.pod(0, "n1"), w.pod(1, "n2")}
		releaseServiceBBy(c, w, "2.3", "16", "bob")
		c.remove(served...)
		crashingWith(c, w, missingKeyCrash, 3, true)
		c.after(5 * time.Minute)
	}
	return s
}

// releaseServiceB has alice roll out the image tag as revision.
func releaseServiceB(c *cluster, w *workload, tag, revision string) {
	releaseServiceBBy(c, w, tag, revision, "alice")
}

func releaseServiceBBy(
	c *cluster, w *workload, tag, revision, actor string,
) {
	rs := w.rollout(func(spec *corev1.PodSpec) {
		spec.Containers[0].Image = "registry.example.com/service-b:" + tag
	})
	w.deployment.Annotations = map[string]string{
		revisionAnnotation: revision}
	editedBy(c, w.deployment, actor)
	c.update(w.deployment)
	c.create(rs)
}

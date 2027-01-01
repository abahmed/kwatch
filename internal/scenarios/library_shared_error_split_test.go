package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The errors two of the store's callers log once each fails on its own
// account.
const (
	splitWorkerError   = "error: worker pool exhausted while handling requests"
	splitTemplateError = "error: template cache failed to load its index"
)

// splitShared and splitApart are how long the three callers share the
// store error, and how long they then fail each on its own account.
const (
	splitShared = time.Hour
	splitApart  = time.Hour
)

// sharedErrorGroupSplitsApart: three services fail their readiness
// check with the same error and are one incident. An hour later two of
// them log errors of their own, the third keeps the first one, and all
// three readiness checks answer 500: no error is shared any more, so
// each failure has its own cause and the group is left empty while all
// three still fail. Its end is no recovery: it must not say "healthy
// again" nor confirm a fix. All three recover an hour later.
func sharedErrorGroupSplitsApart() scenario {
	return scenario{
		expect: expectation{
			Name: "shared-error-group-splits-apart",
			Description: "Three single-replica services fail their " +
				"readiness check with one error for an hour, then two of " +
				"them with errors of their own for another hour, while " +
				"none recovers. Then all recover.",
			Root:         "failure-signature//" + overnightStore,
			RevisesRoot:  true,
			Tier:         "notify",
			MaxMessages:  10,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(time.Hour),
		},
		build: buildSharedErrorSplitsApart,
	}
}

func buildSharedErrorSplitsApart(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	pool := overnightPool(c, overnightStoreApps)
	c.after(5 * time.Minute)
	began := c.now
	count := int32(3)
	lines := []string{overnightStore, overnightStore, overnightStore}
	status := "503"
	for c.now.Before(began.Add(splitShared + splitApart)) {
		if !c.now.Before(began.Add(splitShared)) {
			lines = []string{overnightStore, splitWorkerError,
				splitTemplateError}
			status = "500"
		}
		for i, w := range pool {
			overnightUnready(c, w, began, count, status, lines[i])
		}
		count += 30
		c.after(5 * time.Minute)
	}
	for _, w := range pool {
		w.setReady(1)
		c.update(w.pod(0, "n1"))
		c.update(w.objects())
		c.emit(kube.ProbeLogObservation(containerOf(w.pod(0, "n1")),
			c.now, nil))
	}
	c.after(10 * time.Minute)
}

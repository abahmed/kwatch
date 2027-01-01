package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// scaledCascade is the cascade with an autoscaler on api, which has no
// ready replica, and api's own earlier incident that resolved.
func scaledCascade(r *rig, c cascade) inventory.EntityID {
	c.model(r)
	hpa := entity(kube.KindHPA, "api")
	r.relate(hpa, inventory.Scales, c.api)
	r.setAttrs(c.api, map[string]inventory.Value{
		kube.AttrReplicas:      inventory.Number(2),
		kube.AttrReadyReplicas: inventory.Number(0),
	})
	return hpa
}

// savedScaledCascade saves db's incident holding api's failure and its
// autoscaler's, after api failed alone for a moment earlier: that
// incident resolved untold and is saved too.
func savedScaledCascade(t *testing.T, c cascade) []Record {
	t.Helper()
	old := newRig(t, Config{})
	hpa := scaledCascade(old, c)
	old.raise(at(0), c.apiDown)
	old.clear(at(10*time.Second), c.apiDown)
	tickEvery(old, 10*time.Second, time.Minute)
	require.Equal(t, Resolved, old.of(c.api).State)
	old.cause(c.apiPod, c.db, "db is down")
	old.raise(at(2*time.Minute), c.dbDown, c.apiDown)
	old.raise(at(2*time.Minute), noMetrics(hpa))
	tickEvery(old, 2*time.Minute, 6*time.Minute)
	held := old.of(c.db)
	require.Equal(t, Open, held.State)
	require.Contains(t, held.Members, noMetrics(hpa).Key())
	return old.m.Export()
}

// After a restart whose rebuilt model no longer ties api's failure to
// db, the failure goes back to db's incident although api has an
// incident of its own that resolved: history does not split what
// people were told as one outage. The autoscaler goes with it, and no
// incident is opened for api.
func TestRestoredIncidentTakesBackFailuresOverAResolvedOne(t *testing.T) {
	c := newCascade()
	records := savedScaledCascade(t, c)
	r := newRig(t, Config{})
	hpa := scaledCascade(r, c)
	r.m.Restore(records, at(30*time.Minute))
	r.raise(at(10*time.Minute), c.dbDown, c.apiDown)
	r.raise(at(10*time.Minute), noMetrics(hpa))
	got := tickEvery(r, 10*time.Minute, 40*time.Minute)

	held := r.of(c.db)
	assert.Contains(t, held.Members, c.apiDown.Key())
	assert.Contains(t, held.Members, noMetrics(hpa).Key())
	assert.NotEqual(t, Open, r.of(c.api).State, "api opened again")
	for _, d := range got {
		assert.NotEqual(t, Announce, d.Action, "announced %s",
			d.Incident.Root)
	}
}

// The same restart twice ends the same way: what the restored incident
// takes back does not depend on the order the failures come back in.
func TestRestoredIncidentRejoinIsOrderFree(t *testing.T) {
	c := newCascade()
	records := savedScaledCascade(t, c)
	members := func(order ...detection.Finding) []detection.Key {
		r := newRig(t, Config{})
		hpa := scaledCascade(r, c)
		r.m.Restore(records, at(30*time.Minute))
		for _, f := range order {
			if f.Reason == reasons.FailedGetResourceMetric {
				f = noMetrics(hpa)
			}
			r.raise(at(10*time.Minute), f)
		}
		tickEvery(r, 10*time.Minute, 15*time.Minute)
		var keys []detection.Key
		for key := range r.of(c.db).Members {
			keys = append(keys, key)
		}
		return keys
	}
	metrics := sig(c.api, reasons.FailedGetResourceMetric,
		detection.Warning)

	first := members(c.dbDown, c.apiDown, metrics)
	second := members(metrics, c.apiDown, c.dbDown)

	assert.ElementsMatch(t, first, second)
	assert.Len(t, first, 3)
}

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

// parkedFor is a Deployment of demo parked at zero replicas weeks ago
// while a route still reaches it.
func parkedFor(name string) detection.Finding {
	f := sig(inventory.CoreID(kube.KindDeployment, "demo", name),
		reasons.ScaledToZeroRouted, detection.Info)
	f.Since = t0.Add(-20 * 24 * time.Hour)
	return f
}

// liveIncidents are the incidents of r that are not resolved.
func liveIncidents(r *rig) []Record {
	var out []Record
	for _, rec := range r.m.Export() {
		if rec.State != Resolved {
			out = append(out, rec)
		}
	}
	return out
}

// A parked workload that was told about on its own joins the group of
// its namespace once a second one is parked: the same condition in one
// namespace groups the same way, whichever came first.
func TestAnnouncedParkedWorkloadJoinsItsNamespace(t *testing.T) {
	r := newRig(t, Config{OldProblem: horizon})
	r.raise(at(0), parkedFor("app-g"))
	r.tick(at(DefaultSettle))
	r.tick(at(time.Hour))
	told := r.only()
	require.True(t, wasAnnounced(&told))

	r.raise(at(2*time.Hour), parkedFor("app-e"))
	r.tick(at(3 * time.Hour))

	live := liveIncidents(r)
	require.Len(t, live, 1)
	assert.Equal(t, inventory.CoreID(kube.KindNamespace, "", "demo"),
		live[0].Root)
	assert.Len(t, r.of(live[0].Root).Members, 2)
}

// After an upgrade, a parked workload restored in an incident of its
// own, and placed back in it first, converges to the group of its
// namespace once the others are listed, quietly: no loud message.
func TestRestoredParkedWorkloadConvergesQuietly(t *testing.T) {
	src := newRig(t, Config{OldProblem: horizon})
	src.raise(at(0), parkedFor("app-g"))
	src.tick(at(DefaultSettle))
	src.tick(at(time.Hour))

	dst := newRig(t, Config{OldProblem: horizon})
	start := at(5 * time.Hour)
	dst.m.Restore(src.m.Export(), start)
	dst.raise(start, parkedFor("app-g"))
	dst.raise(start.Add(time.Second), parkedFor("app-e"),
		parkedFor("app-f"))
	for d := time.Duration(0); d <= 2*time.Hour; d += time.Minute {
		for _, x := range dst.tick(start.Add(d)) {
			assert.Less(t, x.Incident.Tier, Notify, "%v", x.Reason)
		}
	}

	live := liveIncidents(dst)
	require.Len(t, live, 1)
	assert.Len(t, dst.of(live[0].Root).Members, 3)
}

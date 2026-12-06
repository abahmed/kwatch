package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// leftoversRig tells two incidents: the leftovers of a removed release
// and a gone Service that two of its webhooks call. The webhook failure
// then joins the release incident, and the Service incident closes into
// it ("Moved"). It returns the rig, the webhook failure, the release
// incident's ID and the Service incident's ID.
func leftoversRig(
	t *testing.T,
) (*rig, detection.Finding, detection.Finding, string, string) {
	t.Helper()
	r := newRig(t, Config{})
	release := entity(kube.KindDeployment, "engine")
	gone := entity(kube.KindService, "engine-cleanup")
	cert, hook := podSig("engine-cert"), podSig("engine-hook")
	r.cause(cert.Entity, release, "release removed")
	r.cause(hook.Entity, gone, "webhook backend not found")
	r.raise(at(0), cert, hook)
	require.Len(t, r.tick(at(DefaultSettle)), 2)
	r.cause(hook.Entity, release, "release removed")
	r.apply(at(2*time.Minute), detection.Changed, hook)
	wantAction(t, r.tick(at(2*time.Minute+time.Second)), Resolve,
		ReasonSuperseded)
	return r, cert, hook, r.idOf(release), r.idOf(gone)
}

// After a restart the half-rebuilt model may place the webhook failure
// at the gone Service for a moment, a root the model does not hold.
// That is no evidence the failure left the release incident: the
// closed Service incident does not open again, the release incident is
// not moved there and back, and nothing is sent.
func TestRestartDoesNotReclaimIntoAGoneRoot(t *testing.T) {
	r, cert, hook, releaseID, goneID := leftoversRig(t)
	recs := r.m.Export()

	back := 3 * time.Minute
	fresh := newRig(t, Config{})
	release := entity(kube.KindDeployment, "engine")
	fresh.cause(cert.Entity, release, "release removed")
	fresh.cause(hook.Entity, entity(kube.KindService, "engine-cleanup"),
		"webhook backend not found")
	fresh.m.Restore(recs, at(back+DefaultSettle))
	fresh.raise(at(back), cert, hook)
	ds := tickEvery(fresh, back, back+time.Minute)
	fresh.cause(hook.Entity, release, "release removed")
	later := back + time.Minute + time.Second
	fresh.apply(at(later), detection.Changed, hook)
	ds = append(ds, tickEvery(fresh, later, later+time.Hour)...)

	assert.Empty(t, reasonsOf(decisionsOf(ds, goneID)),
		"the Service incident")
	assert.Empty(t, reasonsOf(decisionsOf(ds, releaseID)),
		"the release incident")
	assert.Equal(t, releaseID, fresh.m.byMember[hook.Key()])
	assert.Equal(t, Open, fresh.m.incidents[releaseID].State)
}

// reasonsOf lists the reasons of ds, for short failure output.
func reasonsOf(ds []Decision) []Reason {
	var out []Reason
	for _, d := range ds {
		out = append(out, d.Reason)
	}
	return out
}

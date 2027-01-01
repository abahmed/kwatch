package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// pagedCaller is service-a paged for its crashing pod, its Deployment
// also stuck in a rollout of its own. It returns the crash.
func pagedCaller(t *testing.T) (*impactRig, detection.Finding) {
	t.Helper()
	r := newImpactRig(t, "LoadBalancer", false, 2, 0, 2, 0)
	crash := sig(r.pod, reasons.CrashLoopBackOff, detection.Critical)
	stuck := sig(r.deploy, reasons.ProgressDeadlineExceeded,
		detection.Warning)
	r.raise(at(0), crash, stuck)
	tickEvery(r.rig, 0, 2*time.Minute)
	p := r.of(r.deploy)
	require.Equal(t, Open, p.State)
	require.Equal(t, Page, p.Tier)
	return r, crash
}

// A page whose paging failure moved to another incident, with a revised
// cause, falls to what the failures left give it: the incident they
// moved to carries them, and the leftover is no second page "kept at
// its highest level".
func TestPageFallsWhenItsPagingFailureMoves(t *testing.T) {
	r, crash := pagedCaller(t)
	builder := entity(kube.KindDeployment, "builder")
	r.cause(r.pod, builder, "builder has no ready pod")
	r.raise(at(3*time.Minute), crash)
	tickEvery(r.rig, 3*time.Minute, 4*time.Minute)

	p := r.of(r.deploy)
	assert.Contains(t, r.of(builder).Members, crash.Key())
	assert.Equal(t, Notify, p.Tier)
	assert.NotEqual(t, levelKept, p.Journal.Level)
	assert.True(t, noted(p, "tier lowered: the failures that paged moved"),
		"the timeline says why it fell")
}

// A page whose paging failure recovered keeps its tier, as before: the
// recovery tells the de-escalation.
func TestPageKeptWhenItsPagingFailureRecovers(t *testing.T) {
	r, crash := pagedCaller(t)
	r.clear(at(3*time.Minute), crash)
	tickEvery(r.rig, 3*time.Minute, 4*time.Minute)

	p := r.of(r.deploy)
	assert.Equal(t, Page, p.Tier)
	assert.Equal(t, levelKept, p.Journal.Level)
}

// Once the paging failure recovered, a later move of another failure
// does not lower the page: the recovery tells the de-escalation.
func TestPageKeptWhenAMoveFollowsARecovery(t *testing.T) {
	r, crash := pagedCaller(t)
	pod := entity(kube.KindPod, "service-a-1")
	r.relate(pod, inventory.OwnedBy,
		entity(kube.KindReplicaSet, "service-a-rs"))
	unready := notReadySig(pod)
	r.raise(at(150*time.Second), unready)
	r.clear(at(3*time.Minute), crash)
	builder := entity(kube.KindDeployment, "builder")
	r.cause(pod, builder, "builder has no ready pod")
	r.raise(at(3*time.Minute+10*time.Second), unready)
	tickEvery(r.rig, 3*time.Minute, 4*time.Minute)

	require.Contains(t, r.of(builder).Members, unready.Key())
	assert.Equal(t, Page, r.of(r.deploy).Tier)
}

// noted reports a timeline event of p that starts with prefix.
func noted(p Incident, prefix string) bool {
	for _, e := range p.Timeline {
		if strings.HasPrefix(e.Text, prefix) {
			return true
		}
	}
	return false
}

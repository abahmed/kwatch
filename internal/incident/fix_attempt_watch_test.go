package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// crashingWorkload announces a crash-looping Deployment and starts a
// fix rollout of it three minutes later.
func crashingWorkload(t *testing.T) (*rig, inventory.EntityID) {
	t.Helper()
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 1, 0, 40)
	r.raise(at(0), crashSig(pod))
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	r.change(deploy, 3*time.Minute, rollout("5"))
	r.touch(at(3*time.Minute), deploy)
	wantAction(t, r.tick(at(3*time.Minute)), Update, ReasonFixAttempt)
	return r, deploy
}

// A fix rollout whose new pod crashes as the old one does sends no
// update while it runs: the thread hears once, FixWatch after the
// rollout, that it still fails. The new pod failing, the rollout
// stalling and the cause moving to the rollout are the attempt's own
// progress.
func TestFixRolloutThatAlsoFailsIsToldOnce(t *testing.T) {
	r, deploy := crashingWorkload(t)
	fresh := entity(kube.KindPod, "api-2")
	r.relate(fresh, inventory.OwnedBy, deploy)
	r.raise(at(4*time.Minute), crashSig(fresh))
	r.raise(at(4*time.Minute), sig(deploy,
		reasons.ProgressDeadlineExceeded, detection.Warning))
	id := r.only().ID
	r.m.mu.Lock()
	r.m.incidents[id].Cause = &rootcause.CauseRecord{
		Root: deploy, Rule: "rollout", Summary: "deployment api " +
			"(Changed.Spec) explains 2 failures"}
	r.m.mu.Unlock()

	var told []Reason
	for now := 4 * time.Minute; now <= 20*time.Minute; now += 10 *
		time.Second {
		for _, d := range r.tick(at(now)) {
			told = append(told, d.Reason)
		}
	}
	assert.Equal(t, []Reason{ReasonFixStillFailing}, told)
}

// A failure outside the workload is news even while an attempt is
// watched, as is a tier above the one sent.
func TestAttemptNewsOnlyStaysInsideTheWorkload(t *testing.T) {
	r, deploy := crashingWorkload(t)
	fresh := crashSig(entity(kube.KindPod, "api-2"))
	r.relate(fresh.Entity, inventory.OwnedBy, deploy)
	id := r.only().ID
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	p := r.m.incidents[id]
	assert.True(t, r.m.attemptNewsOnly(p))

	p.Members[fresh.Key()] = fresh
	assert.True(t, r.m.attemptNewsOnly(p), "a new pod of the workload")

	other := crashSig(entity(kube.KindPod, "db-1"))
	p.Members[other.Key()] = other
	assert.False(t, r.m.attemptNewsOnly(p), "a pod of another workload")
	delete(p.Members, other.Key())

	p.Tier = Page
	assert.False(t, r.m.attemptNewsOnly(p), "a tier rise")
}

// A pod of the root's own workload that is only not ready is never the
// cause of its incident: the incident keeps the cause it has. A pod
// with a failure of its own may be.
func TestOwnUnreadyPodIsNeverTheCauseOfItsWorkload(t *testing.T) {
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 1, 0, 40)
	r.touch(at(0), deploy)
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	p := &Incident{Root: deploy}
	own := placement{root: deploy, cause: &rootcause.CauseRecord{
		Root: pod, Rule: "endpoint-backend",
		Mode: detection.ModeNotReady}}
	assert.Nil(t, r.m.withoutOwnPartCause(p, pod, own).cause)
	crashing := placement{root: deploy, cause: &rootcause.CauseRecord{
		Root: pod, Rule: "pod-failing", Mode: detection.ModeCrashLoop}}
	assert.NotNil(t, r.m.withoutOwnPartCause(p, pod, crashing).cause)
	elsewhere := entity(kube.KindPod, "service-a-1")
	assert.NotNil(t, r.m.withoutOwnPartCause(p, elsewhere, own).cause,
		"it explains another workload")

	other := placement{root: deploy, cause: &rootcause.CauseRecord{
		Root: entity(kube.KindPod, "db-1"), Rule: "endpoint-backend",
		Mode: detection.ModeNotReady}}
	assert.NotNil(t, r.m.withoutOwnPartCause(p, pod, other).cause)
	self := placement{root: deploy, cause: &rootcause.CauseRecord{
		Root: deploy, Rule: "self"}}
	assert.NotNil(t, r.m.withoutOwnPartCause(p, pod, self).cause)
}

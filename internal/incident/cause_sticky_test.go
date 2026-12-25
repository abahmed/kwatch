package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// stickyRig is an announced incident whose told cause blames its
// Deployment for the failures of a Service's caller, the Deployment's
// own pod failing.
func stickyRig(t *testing.T) (*rig, *Incident, inventory.EntityID) {
	t.Helper()
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 2, 1, 1)
	r.raise(at(0), crashSig(pod))
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	r.m.mu.Lock()
	t.Cleanup(r.m.mu.Unlock)
	p := r.m.lookup(deploy)
	caller := entity(kube.KindDeployment, "web")
	p.Cause = &rootcause.CauseRecord{Rule: "init-waits-on-backends",
		Root: deploy, Score: 0.8, Chain: []inventory.EntityID{deploy, caller}}
	return r, p, caller
}

// weaker is a cause of the same root that states less: no backend
// failing behind it any more.
func weaker(p *Incident) *rootcause.CauseRecord {
	return &rootcause.CauseRecord{Rule: "self", Root: p.Root, Score: 0.5}
}

// A told cause does not step down while its root still fails: to the
// root itself with less to say, or to the caller it explains.
func TestToldCauseHoldsAgainstAStepDownWhileItsRootFails(t *testing.T) {
	r, p, caller := stickyRig(t)
	for _, to := range []*rootcause.CauseRecord{weaker(p),
		{Rule: "self", Root: caller, Score: 0.9}} {
		got := r.m.keepToldCause(at(time.Minute), p, p.Root, placement{
			root: p.Root, cause: to})
		assert.Nil(t, got.cause, "%s stays blamed", p.Cause.Root)
	}
}

// Once the told root has not failed for longer than the hold, the cause
// that replaces it is adopted and the note says the old one recovered.
func TestToldCauseStepsDownOnceItsRootRecovered(t *testing.T) {
	r, p, _ := stickyRig(t)
	r.m.keepToldCause(at(time.Minute), p, p.Root, placement{root: p.Root})
	clear(p.Members)
	clear(r.m.toldFails) // the next Apply

	held := r.m.keepToldCause(at(time.Minute+toldRootHold), p, p.Root,
		placement{root: p.Root, cause: weaker(p)})
	assert.Nil(t, held.cause, "within the hold the cause stays")

	to := weaker(p)
	got := r.m.keepToldCause(at(2*time.Minute+toldRootHold), p, p.Root,
		placement{root: p.Root, cause: to})
	require.Same(t, to, got.cause)
	p.takeCause(at(2*time.Minute+toldRootHold), got)
	require.NotEmpty(t, p.Timeline)
	assert.Contains(t, p.Timeline[len(p.Timeline)-1].Text,
		whyCauseRecovered)
}

// A cause that is deeper, or names a change, is evidence and is adopted
// at once; the note says so.
func TestToldCauseTakesNewEvidenceAtOnce(t *testing.T) {
	r, p, caller := stickyRig(t)
	deeper := entity(kube.KindDeployment, "db")
	for _, to := range []*rootcause.CauseRecord{
		{Rule: "backends", Root: deeper, Score: 0.9,
			Chain: []inventory.EntityID{deeper, p.Root, caller}},
		{Rule: "rollout", Root: p.Root, Score: 0.5, Change: &inventory.Change{
			Entity: p.Root}},
	} {
		got := r.m.keepToldCause(at(time.Minute), p, p.Root,
			placement{root: p.Root, cause: to})
		require.Same(t, to, got.cause)
	}
	to := &rootcause.CauseRecord{Rule: "backends", Root: deeper,
		Score: 0.9, Chain: []inventory.EntityID{deeper, p.Root, caller}}
	p.takeCause(at(time.Minute), placement{root: p.Root, cause: to})
	assert.Contains(t, p.Timeline[len(p.Timeline)-1].Text,
		whyCauseEvidence)
}

// The same rule on the same root, solved again with another change
// time, is the same cause: no note says "from X to X".
func TestCauseChangeTimeAloneIsNotAChange(t *testing.T) {
	root := entity(kube.KindDeployment, "api")
	change := func(d time.Duration) *inventory.Change {
		return &inventory.Change{Entity: root, At: at(d)}
	}
	p := &Incident{Root: root, Cause: &rootcause.CauseRecord{
		Rule: "rollout", Root: root, Change: change(0)}}
	p.setCause(at(time.Minute), &rootcause.CauseRecord{
		Rule: "rollout", Root: root, Change: change(time.Second)},
		whyCauseEvidence)
	assert.Empty(t, p.Timeline)
}

// A later release of the same workload is a new cause: the note says so,
// though the rule and root are the same.
func TestCauseOfALaterReleaseIsAChange(t *testing.T) {
	root := entity(kube.KindDeployment, "api")
	change := func(d time.Duration) *inventory.Change {
		return &inventory.Change{Entity: root, At: at(d)}
	}
	p := &Incident{Root: root, Cause: &rootcause.CauseRecord{
		Rule: "rollout", Root: root, Change: change(0)}}
	p.setCause(at(3*time.Hour), &rootcause.CauseRecord{
		Rule: "rollout", Root: root, Change: change(2 * time.Hour)},
		whyCauseEvidence)
	assert.NotEmpty(t, p.Timeline)
}

// The scheduler's reason alone does not replace the object an announced
// incident names; another object may.
func TestASchedulerReasonDoesNotReplaceANamedCause(t *testing.T) {
	r, p, caller := stickyRig(t)
	reason := inventory.EntityID{Kind: explain.KindScheduling,
		Name: "Insufficient cpu"}

	assert.True(t, r.m.onlyRepeatsScheduler(p.ID, placement{root: reason}))
	assert.False(t, r.m.onlyRepeatsScheduler(p.ID, placement{root: caller}))
	p.Cause = nil
	assert.False(t, r.m.onlyRepeatsScheduler(p.ID, placement{root: reason}))
}

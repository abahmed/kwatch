package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func TestChangeTooOldFollowsTheChangeRulesWindow(t *testing.T) {
	onset := at(3 * time.Hour)
	edge := onset.Add(-explain.DefaultWindow)

	assert.False(t, ChangeTooOld(kube.KindDeployment, edge, onset))
	assert.True(t, ChangeTooOld(kube.KindDeployment,
		edge.Add(-time.Second), onset))
	assert.False(t, ChangeTooOld(kube.KindDeployment,
		onset.Add(time.Minute), onset), "a later change is not old")
	assert.False(t, ChangeTooOld(kube.KindSecret,
		edge.Add(-time.Hour), onset), "a run may read a secret late")
	assert.True(t, ChangeTooOld(kube.KindConfigMap,
		onset.Add(-explain.ExposureWindow-time.Second), onset))
	assert.False(t, ChangeTooOld(kube.KindDeployment, time.Time{}, onset))
	assert.False(t, ChangeTooOld(kube.KindDeployment, edge, time.Time{}))
}

// carriedRig is an announced incident of deployment api whose cause is
// its rollout made five minutes before its pod began to fail.
func carriedRig(t *testing.T) (*rig, detection.Finding) {
	t.Helper()
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 1, 0, 1)
	r.rule.causes[pod] = explain.Cause{Root: deploy, Row: "rollout",
		Summary: "deployment api explains 1 failure", Confidence: 0.9,
		Changes: []inventory.Change{{Entity: deploy,
			At: at(-5 * time.Minute)}}}
	crash := crashSig(pod)
	r.raise(at(0), crash)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	require.NotNil(t, r.only().Cause.Change, "the rollout is blamed")
	return r, crash
}

// failAgainAt resolves the failure at down and raises it again, begun
// at again, and returns the "failing again" update.
func failAgainAt(
	t *testing.T, r *rig, crash detection.Finding, down, again time.Duration,
) Decision {
	t.Helper()
	r.setReady(1)
	r.clear(at(down), crash)
	ds := tickEvery(r, down, again-time.Minute)
	require.NotEmpty(t, ds)
	require.Equal(t, Resolve, ds[len(ds)-1].Action, "resolved first")
	crash.Since = at(again)
	r.setReady(0)
	r.raise(at(again), crash)
	ds = r.tick(at(again).Add(DefaultReviseSettle))
	wantAction(t, ds, Update, ReasonFailingAgain)
	return ds[0]
}

// A failure that returns long after the change its cause blamed is no
// failure the change rules would blame on it: with no solve naming the
// change again, the reopened incident drops it, and says so.
func TestReopenDropsACarriedChangeTooOldForTheReturn(t *testing.T) {
	r, crash := carriedRig(t)
	delete(r.rule.causes, crash.Entity)

	d := failAgainAt(t, r, crash, 3*time.Hour, 3*time.Hour+15*time.Minute)

	assert.Nil(t, d.Incident.Cause, "the rollout is no cause of this")
	assert.Contains(t, timelineOf(d.Incident),
		"cause dropped: "+whyCauseTooOld)
}

// A return within the change window keeps the carried cause: the
// change rules still count the change for it.
func TestReopenKeepsACarriedChangeInsideTheWindow(t *testing.T) {
	r, crash := carriedRig(t)
	delete(r.rule.causes, crash.Entity)

	d := failAgainAt(t, r, crash, 2*time.Minute, 15*time.Minute)

	require.NotNil(t, d.Incident.Cause)
	assert.NotNil(t, d.Incident.Cause.Change)
	assert.NotContains(t, timelineOf(d.Incident), "cause dropped")
}

// A solve that blames the same change again keeps it, however old.
func TestReopenKeepsACarriedChangeTheSolveStillBlames(t *testing.T) {
	r, crash := carriedRig(t)

	d := failAgainAt(t, r, crash, 3*time.Hour, 3*time.Hour+15*time.Minute)

	require.NotNil(t, d.Incident.Cause)
	assert.NotNil(t, d.Incident.Cause.Change)
	assert.NotContains(t, timelineOf(d.Incident), "cause dropped")
}

// What the first solve of the return names replaces the old change,
// even a weaker answer that a told cause would hold against, and the
// timeline says why.
func TestReopenReplacesACarriedChangeWithTheSolvesCause(t *testing.T) {
	r, crash := carriedRig(t)
	deploy := entity(kube.KindDeployment, "api")
	r.rule.causes[crash.Entity] = explain.Cause{Root: deploy,
		Row: memoryRow, Summary: "deployment api explains 1 failure",
		Confidence: 0.6}

	d := failAgainAt(t, r, crash, 3*time.Hour, 3*time.Hour+15*time.Minute)

	require.NotNil(t, d.Incident.Cause)
	assert.Equal(t, memoryRow, d.Incident.Cause.Rule)
	assert.Nil(t, d.Incident.Cause.Change)
	assert.Contains(t, timelineOf(d.Incident), whyCauseTooOld)
}

// Only the first solve of the return judges the carried cause: a later
// one that names nothing leaves it, as any told cause.
func TestCarriedCauseIsJudgedOnce(t *testing.T) {
	p := &Incident{Root: entity(kube.KindDeployment, "api"), Opened: at(0)}
	p.Cause = carriedRollout(p.Root, at(-time.Hour))
	p.Pending.markCarried()

	p.judgeCarried(at(0), placement{root: p.Root, cause: p.Cause})
	p.judgeCarried(at(0), placement{root: p.Root})

	assert.NotNil(t, p.Cause, "judged once, by a solve that blamed it")
}

// memoryRow is a row of the workload's own fault, with no change.
const memoryRow = "memory-limit-too-low"

// carriedRollout blames the rollout of root made at change.
func carriedRollout(
	root inventory.EntityID, change time.Time,
) *rootcause.CauseRecord {
	return &rootcause.CauseRecord{Rule: "rollout", Root: root,
		Change: &inventory.Change{Entity: root, At: change}}
}

// setReady sets how many replicas of the workloadRig's api are ready.
func (r *rig) setReady(ready float64) {
	r.setAttrs(entity(kube.KindDeployment, "api"), map[string]inventory.Value{
		kube.AttrReadyReplicas: inventory.Number(ready)})
	r.setAttrs(entity(kube.KindPod, "api-1"), map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(ready > 0)})
}

// A silent blip revived later is judged the same way: its first message
// does not blame a change made long before the failure it tells.
func TestReviveDropsACarriedChangeTooOldForTheReturn(t *testing.T) {
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 1, 0, 1)
	r.rule.causes[pod] = explain.Cause{Root: deploy, Row: "rollout",
		Summary: "deployment api explains 1 failure", Confidence: 0.9,
		Changes: []inventory.Change{{Entity: deploy,
			At: at(-40 * time.Minute)}}}
	crash := crashSig(pod)
	r.raise(at(0), crash)
	id := r.idOf(deploy)
	r.setReady(1)
	r.clear(at(10*time.Second), crash)
	wantNone(t, r.tick(at(10*time.Second)))
	delete(r.rule.causes, pod)

	back := 10 * time.Minute
	crash.Since = at(back)
	r.setReady(0)
	r.raise(at(back), crash)
	ds := r.tick(at(back + DefaultSettle))

	wantAction(t, ds, Announce, ReasonSettled)
	assert.Equal(t, id, ds[0].Incident.ID, "revived, not new")
	assert.Nil(t, ds[0].Incident.Cause)
}

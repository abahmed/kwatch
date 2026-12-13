package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// slowRollout is a Deployment whose spec changed (a new image) a minute
// in and whose rollout then missed its progress deadline of deadline
// seconds. Its previous pod is ready after took from its start; took 0
// leaves it not ready yet.
func slowRollout(
	f *fixture, deadline float64, took time.Duration,
) inventory.EntityID {
	pods := f.workload("shop", "api", 1)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.observe(deploy, map[string]inventory.Value{
		kube.AttrProgressDeadlineSeconds: inventory.Number(deadline),
	})
	f.change(deploy, 1, "containers[app].image")
	f.fail(deploy, "RolloutStuck", failingH, 2, "")
	attrs := map[string]inventory.Value{
		kube.AttrStartTime: inventory.Time(t0.Add(-3 * time.Minute)),
		kube.AttrReady:     inventory.Bool(took > 0),
	}
	if took > 0 {
		attrs[kube.AttrReadySince] = inventory.Time(
			t0.Add(-3*time.Minute + took))
	}
	f.observe(pods[0], attrs)
	return deploy
}

// A rollout that missed a progress deadline shorter than the start the
// workload's ready pods needed is a deadline too short, not a broken
// release: the cause stays the start budget while the change of the
// Deployment explains the same stuck rollout, and the release is not
// what to undo.
func TestProgressDeadlineShorterThanStartIsTheBudget(t *testing.T) {
	f := newFixture(t)
	deploy := slowRollout(f, 60, 4*time.Minute)

	c := requireCause(t, f.explain(), deploy, "deployment/shop/api")

	if c.Row != RuleStartupBudgetTooShort {
		t.Fatalf("row = %s, want %s", c.Row, RuleStartupBudgetTooShort)
	}
	record := f.snapshot().Record(c)
	if record.RollbackRevision != "" || record.PreviousServed ||
		record.HelmRollbackRevision != "" {
		t.Errorf("a release that set no budget is offered for undo: "+
			"%+v", record)
	}
	if p := record.Place; p == nil || p.Path != deadlineField ||
		p.Value != "60" || p.Object != deploy {
		t.Errorf("place = %+v, want %s = 60 on %s", p, deadlineField,
			deploy)
	}
}

// Detect, don't predict: without a ready pod nothing says how long a
// start takes, and a deadline longer than the starts seen is not short.
// The change of the Deployment stays the cause.
func TestProgressDeadlineNeedsAStartLongerThanIt(t *testing.T) {
	for _, tc := range []struct {
		name     string
		deadline float64
		took     time.Duration
	}{
		{"no ready pod yet", 60, 0},
		{"starts fit the deadline", 600, 4 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			deploy := slowRollout(f, tc.deadline, tc.took)
			c := requireCause(t, f.explain(), deploy, deploy.String())
			if c.Row == RuleStartupBudgetTooShort {
				t.Fatalf("the deadline was blamed: %+v", c)
			}
		})
	}
}

// A release that lowered a probe is still the cause of the start budget
// it made too short: undoing it is the fix.
func TestStartBudgetKeepsAChangeThatSetIt(t *testing.T) {
	changes := []inventory.Change{{Fields: []inventory.FieldChange{{
		Path: "containers[app].startupProbe"}}}}
	if BudgetUnchanged(RuleStartupBudgetTooShort, changes) {
		t.Fatal("a probe change was dropped")
	}
	image := []inventory.Change{{Fields: []inventory.FieldChange{{
		Path: "containers[app].image"}}}}
	if !BudgetUnchanged(RuleStartupBudgetTooShort, image) {
		t.Fatal("an image change was kept as the budget's cause")
	}
	if BudgetUnchanged(RuleRollout, image) {
		t.Fatal("another row lost its change")
	}
}

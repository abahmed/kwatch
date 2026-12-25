package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A thread that was told no cause learns once what is wrong with the
// root itself; the bare self rule, which names nothing, is no answer.
func TestTheFirstOwnCauseAnswersTheThreadOnce(t *testing.T) {
	root := entity(kube.KindDeployment, "api")
	own := func(rule string) *rootcause.CauseRecord {
		return &rootcause.CauseRecord{Rule: rule, Root: root, Score: .75}
	}
	p := &Incident{Root: root}
	p.recordCause()
	before := fingerprint(p)

	p.Cause = own("self")
	assert.False(t, answers(p), "it says nothing new")
	p.recordCause()
	p.Cause = own("controller-failing")
	assert.False(t, answers(p), "told by what it spreads to")

	p.Cause = own(explain.OwnLogRow)
	assert.True(t, answers(p))
	assert.NotEqual(t, before, fingerprint(p))
	p.recordCause()
	assert.False(t, answers(p), "told")
	assert.Equal(t, before, fingerprint(p))
	p.Cause = own(explain.RuleOwnResolver)
	assert.False(t, answers(p), "no second answer")

	created := &Incident{Root: root}
	created.recordCause()
	created.Cause = own(explain.RuleOwnResolver)
	created.Cause.Change = &inventory.Change{Entity: root, Created: true}
	assert.True(t, answers(created), "its creation hides no setting")
	created.Cause.Rule = explain.RuleOwnChange
	assert.False(t, answers(created), "the change itself is the cause")

	told := &Incident{Root: root, Cause: own(explain.OwnLogRow)}
	told.recordCause()
	assert.False(t, answers(told), "the first message named it")
}

// A rollout that misses its deadline is news, unless people were told
// what stops the workload.
func TestAStuckRolloutIsNewsUntilItsCauseWasTold(t *testing.T) {
	root := entity(kube.KindDeployment, "api")
	stuck := detection.Key{Entity: root,
		Reason: reasons.ProgressDeadlineExceeded}
	for rule, news := range map[string]bool{
		explain.RuleOwnResolver: false, explain.RuleOwnChange: true,
		"self": true,
	} {
		p := &Incident{Root: root, Cause: &rootcause.CauseRecord{
			Rule: rule, Root: root, Score: .75}}
		p.recordCause()
		before := fingerprint(p)
		p.Members = map[detection.Key]detection.Finding{stuck: {}}
		assert.Equal(t, news, before != fingerprint(p), rule)
	}
}

// A claim nobody created is the root itself: once a message named it, the
// release that waits for it misses its deadline as a consequence.
func TestAReleaseHeldByAToldRootIsNoNews(t *testing.T) {
	claim := entity(kube.KindPVC, "data")
	stuck := detection.Key{Entity: entity(kube.KindDeployment, "api"),
		Reason: reasons.ProgressDeadlineExceeded}
	for score, news := range map[float64]bool{.75: false, .55: true} {
		p := &Incident{Root: claim, Cause: &rootcause.CauseRecord{
			Rule: "claim-not-usable", Root: claim,
			Score: score}}
		p.recordCause()
		before := fingerprint(p)
		p.Members = map[detection.Key]detection.Finding{stuck: {}}
		assert.Equal(t, news, before != fingerprint(p), "%v", score)
	}
}

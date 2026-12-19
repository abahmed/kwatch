package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A cause that alternates between two rules for the same root notes
// each switch once: the timeline keeps its history and the log does not
// repeat the pair all day. The cause itself still follows the solver.
func TestCauseAlternatingNotesEachSwitchOnce(t *testing.T) {
	root := entity(kube.KindDeployment, "builder")
	self := &rootcause.CauseRecord{Rule: "self", Root: root}
	backend := &rootcause.CauseRecord{
		Rule: "called-service-backends-failing", Root: root}
	p := &Incident{Root: root, Cause: self}

	for i := range 10 {
		to := backend
		if i%2 == 1 {
			to = self
		}
		p.setCause(at(time.Duration(i)*time.Minute), to, whyCauseEvidence)
		assert.Same(t, to, p.Cause)
	}
	assert.Len(t, p.Timeline, 2, "self>backend and backend>self")
}

// A switch noted long enough ago is noted again: a cause that moves
// back hours later must not leave the timeline naming the old one.
func TestCauseSwitchBackLaterIsNotedAgain(t *testing.T) {
	root := entity(kube.KindDeployment, "builder")
	self := &rootcause.CauseRecord{Rule: "self", Root: root}
	backend := &rootcause.CauseRecord{
		Rule: "called-service-backends-failing", Root: root}
	p := &Incident{Root: root, Cause: self}

	p.setCause(at(0), backend, whyCauseEvidence)
	p.setCause(at(time.Minute), self, whyCauseEvidence)
	p.setCause(at(time.Minute+PageRemindAfter), backend, whyCauseEvidence)

	require.Len(t, p.Timeline, 3, "the late switch is noted")
	assert.Contains(t, p.Timeline[2].Text, "cause changed to")
	assert.Same(t, backend, p.Cause)
}

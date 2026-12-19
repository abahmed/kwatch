package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/scorecard"
)

func marked(r reported) scorecard.Case {
	c := scorecard.Case{Correct: true, ExpectsRoot: true}
	r.markSelf(&c)
	return c
}

func TestMarkSelfReadsWhatTheOwnMessageSays(t *testing.T) {
	bare := marked(reported{Note: "api keeps crashing. Cause not found " +
		"yet: its node is healthy."})
	assert.True(t, bare.Self)
	assert.False(t, bare.Concrete, "no quoted error, cause not found")
	assert.False(t, bare.StatesState)

	quoted := marked(reported{Note: "api keeps crashing. Cause not found " +
		`yet. It fails with "panic: x".`})
	assert.True(t, quoted.Concrete)
	assert.False(t, quoted.StatesState, "it says no cause is found")

	state := marked(reported{Note: "Secret tls has a certificate that " +
		"expired one day ago."})
	assert.True(t, state.Self && state.Concrete && state.StatesState)

	class := marked(reported{Note: "api keeps crashing. " +
		compose.LikelyCausePrefix + "a defect in the program's own code."})
	assert.True(t, class.Self && class.ClassStated)
	assert.False(t, class.StatesState, "a class cause has its own line")

	listed := marked(reported{})
	assert.True(t, listed.Self)
	assert.False(t, listed.Concrete, "listed in a digest, no message")
}

func TestMarkSelfSkipsAnUpstreamMiss(t *testing.T) {
	assert.False(t, marked(reported{Cause: &rootcause.CauseRecord{}}).Self)
	wrong := scorecard.Case{ExpectsRoot: true}
	reported{Note: "x"}.markSelf(&wrong)
	assert.False(t, wrong.Self, "a wrong root is never self-rooted")
}

// A decoy weighed and dropped leaves the message saying the cause is
// not clear; the label still names the failing object as the root, so
// the case is self-rooted and its message is read as any other.
func TestMarkSelfCountsADroppedDecoy(t *testing.T) {
	c := marked(reported{Note: "PersistentVolume pv1 is in phase " +
		"Failed. The cause is not clear yet."})
	assert.True(t, c.Self)
	assert.False(t, c.Concrete || c.StatesState)
}

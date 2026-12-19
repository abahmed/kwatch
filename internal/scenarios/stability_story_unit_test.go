package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/scorecard"
)

var (
	storyAPI  = entityID("deployment", "shop", "api")
	storyNode = entityID("node", "", "n1")
	storyDB   = entityID("statefulset", "shop", "db")
)

// storyResult announces then updates incident inc-1 with the causes given,
// one message every five minutes from minute 1.
func storyResult(causes ...inventory.EntityID) replay.Result {
	var result replay.Result
	for i, root := range causes {
		action := incident.Update
		if i == 0 {
			action = incident.Announce
		}
		p := causedIncident("inc-1", root, 0.8)
		result.Decisions = append(result.Decisions,
			incident.Decision{Action: action, Incident: p})
		result.Times = append(result.Times, judgeAt(1+5*i))
	}
	return result
}

func storyLog() replay.Log { return replay.Log{Start: judgeStart} }

func TestBuildStoryMarksRightWrongAndTheWaitFromTheFailure(t *testing.T) {
	t.Parallel()
	e := expectation{Name: "s", Root: "node//n1", MaxMessages: 3}
	story := buildStory(e, storyLog(), storyResult(storyAPI, storyNode))
	assert.True(t, story.Timed)
	if assert.Len(t, story.Told, 2) {
		assert.True(t, story.Told[0].Wrong)
		assert.False(t, story.Told[0].Right)
		assert.True(t, story.Told[1].Right)
		assert.Equal(t, judgeStart, story.Told[1].Since)
	}
	m := scorecard.Measure([]scorecard.Story{story})
	assert.Equal(t, 1, m.MostRevisions)
	assert.Equal(t, 1, m.WrongEver)
	assert.Equal(t, 1, m.WrongBefore)
	assert.Equal(t, 6*time.Minute, m.P95)
}

func TestBuildStoryJudgesAnyToldCauseNotOnlyTheFinalOne(t *testing.T) {
	t.Parallel()
	e := expectation{Name: "s", Root: "deployment/shop/api",
		RevisesRoot: true}
	story := buildStory(e, storyLog(),
		storyResult(storyNode, storyAPI, storyAPI))
	assert.True(t, story.WrongEver(), "the early node cause was told")
	assert.Equal(t, 1, story.MostRevisions())
}

func TestBuildStoryTreatsMustNotBlameAsWrongEvenWhenAmbiguous(t *testing.T) {
	t.Parallel()
	e := expectation{Name: "s", Root: "deployment/shop/api",
		OtherRoots: []string{"node//n1"}, Ambiguous: true,
		MustNotBlame: []string{"node//n1"}}
	story := buildStory(e, storyLog(), storyResult(storyNode))
	assert.True(t, story.WrongEver())
	e.MustNotBlame = nil
	assert.False(t, buildStory(e, storyLog(),
		storyResult(storyNode)).WrongEver(), "an allowed root is not wrong")
}

// A hedge ("two possible causes") names no cause as the cause, so it is
// not told: coverage counts it as hedged instead.
func TestBuildStoryDoesNotCountAHedgeAsAToldCause(t *testing.T) {
	t.Parallel()
	p := causedIncident("inc-1", storyAPI, 0.69)
	p.Cause.Rival = &rootcause.CauseRecord{Root: storyNode}
	result := replay.Result{
		Decisions: []incident.Decision{announceDecision(p)},
		Times:     []time.Time{judgeAt(1)},
	}
	e := expectation{Name: "s", Root: "deployment/shop/api"}
	assert.Empty(t, buildStory(e, storyLog(), result).Told)
}

func TestBuildStoryLeavesOutUnconfirmedAndUnrelatedCauses(t *testing.T) {
	t.Parallel()
	weak := causedIncident("inc-1", storyDB, 0.45)
	other := causedIncident("inc-2", storyNode, 0.9)
	result := replay.Result{
		Decisions: []incident.Decision{
			announceDecision(weak), announceDecision(other)},
		Times: []time.Time{judgeAt(1), judgeAt(2)},
	}
	e := expectation{Name: "s", Root: "deployment/shop/api",
		Unrelated: []string{"node//n1"}}
	assert.Empty(t, buildStory(e, storyLog(), result).Told,
		"an unconfirmed candidate is not told as the cause")
	assert.Equal(t, 1, countToldWhen(e, storyLog(), result, 0.9, storyDB),
		"the same candidate at high confidence is told, and is wrong")
}

// countToldWhen rebuilds the story with the candidate at score.
func countToldWhen(
	e expectation, log replay.Log, result replay.Result, score float64,
	root inventory.EntityID,
) int {
	result.Decisions[0].Incident = causedIncident("inc-1", root, score)
	return len(buildStory(e, log, result).Told)
}

func TestBuildStoryAcceptsAnOwnerOfTheRoot(t *testing.T) {
	t.Parallel()
	pod := entityID("pod", "shop", "api-0")
	log := storyLog()
	log.Entries = []replay.Entry{{At: judgeStart, Observation: inventory.
		Observation{Kind: inventory.Related, Entity: pod,
		Relation: inventory.OwnedBy,
		Targets:  []inventory.EntityID{storyAPI}}}}
	e := expectation{Name: "s", Root: "deployment/shop/api"}
	story := buildStory(e, log, storyResult(pod))
	assert.False(t, story.WrongEver(), "a pod of the root is not wrong")
	assert.True(t, story.Told[0].Right)
}

func TestBuildStoryCountsARevisedIncidentAsOne(t *testing.T) {
	t.Parallel()
	first := causedIncident("inc-1", storyAPI, 0.8)
	first.SupersededBy = "inc-2"
	result := replay.Result{
		Decisions: []incident.Decision{
			announceDecision(first),
			announceDecision(causedIncident("inc-2", storyNode, 0.8)),
		},
		Times: []time.Time{judgeAt(1), judgeAt(5)},
		Incidents: []incident.Incident{first, causedIncident("inc-2",
			storyNode, 0.8)},
	}
	e := expectation{Name: "s", Root: "node//n1"}
	story := buildStory(e, storyLog(), result)
	assert.Equal(t, 1, story.MostRevisions(),
		"the successor continues the conversation")
}

func TestQuietScenarioTellsNothing(t *testing.T) {
	t.Parallel()
	e := expectation{Name: "q", Quiet: true}
	assert.Empty(t, buildStory(e, storyLog(), storyResult(storyAPI)).Told)
}

func TestScoreBaselineBlamesTheMostFailingEntity(t *testing.T) {
	t.Parallel()
	p := incident.Incident{ID: "inc-1",
		Members: map[detection.Key]detection.Finding{}}
	for _, f := range []detection.Finding{
		{Entity: storyNode, Reason: "a"}, {Entity: storyAPI, Reason: "a"},
		{Entity: storyAPI, Reason: "b"},
		{Entity: storyNode, Reason: "c", Advisory: true},
	} {
		p.Members[detection.Key{Entity: f.Entity, Reason: f.Reason}] = f
	}
	result := replay.Result{Incidents: []incident.Incident{p}}
	assert.Equal(t, map[string]int{"deployment/shop/api": 2,
		"node//n1": 1}, failingCounts(result))
	v := verdict{expect: expectation{Name: "s", Root: "deployment/shop/api"},
		cases: []scorecard.Case{{Correct: true, Confidence: 0.9}}}
	var b scorecard.Baseline
	scoreBaseline(&b, v, storyLog(), result)
	assert.Equal(t, scorecard.Baseline{Scenarios: 1, Right: 1, WithRoot: 1,
		RightWithRoot: 1, EngineRight: 1, EngineStated: 1}, b)
	v.expect.Root = "node//n1"
	v.cases[0].Correct = false
	scoreBaseline(&b, v, storyLog(), result)
	assert.Equal(t, 2, b.Scenarios)
	assert.Equal(t, 1, b.Right, "the baseline blamed the api, not the node")
	assert.Equal(t, 1, b.EngineRight)
	v.expect = expectation{Name: "q", Quiet: true}
	scoreBaseline(&b, v, storyLog(), result)
	assert.Equal(t, 2, b.Scenarios, "a quiet scenario is not guessed")
}

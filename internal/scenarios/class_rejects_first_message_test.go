package scenarios

import (
	"testing"

	"github.com/abahmed/kwatch/internal/scorecard"
)

// A pod that waits for CPU keeps its creation time and the time it
// became unschedulable while it waits; kwatch reads both. The fixture
// of class-rejects-before-claim-bound-then-cpu once restamped them on
// every observation, so the pod looked new each minute and its Pending
// grace never ran out while it was watched. The first message then
// came after six minutes and said no cause. It now names the CPU
// shortage within the notify budget.
func TestPendingForCPUIsToldWithinTheNotifyBudget(t *testing.T) {
	const name = "class-rejects-before-claim-bound-then-cpu"
	log, _, result := replayScenario(t, labelledDir, name)
	m, ok := timeToFirstMessage(name, log, result)
	if !ok {
		t.Fatal("no first message")
	}
	if m.delay > scorecard.GoalNotifyFirstMessage {
		t.Errorf("first message after %s, budget %s", m.delay,
			scorecard.GoalNotifyFirstMessage)
	}
	if len(result.Decisions) == 0 {
		t.Fatal("no decisions")
	}
	if root := result.Decisions[0].Incident.Root.String(); root !=
		"scheduling//Insufficient cpu" {
		t.Errorf("first message is about %s, not the CPU shortage", root)
	}
}

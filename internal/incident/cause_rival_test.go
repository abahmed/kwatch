package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// rivalOf raises one failure explained by a node at the chosen raw score
// while the solver also weighed a config map at altRaw, and returns the
// cause the incident keeps.
func rivalOf(t *testing.T, chosenRaw, altRaw float64) *rootcause.CauseRecord {
	t.Helper()
	return rivalWithRow(t, chosenRaw, altRaw, "config-missing-or-changed")
}

// rivalWithRow is rivalOf with the alternative blamed through row.
func rivalWithRow(
	t *testing.T, chosenRaw, altRaw float64, row string,
) *rootcause.CauseRecord {
	t.Helper()
	r := newRig(t, Config{})
	pod := entity(kube.KindPod, "api")
	node := entity(kube.KindNode, "n1")
	settings := entity(kube.KindConfigMap, "settings")
	c := r.cause(pod, node, "node n1 is down")
	c.Raw, c.Confidence = chosenRaw, 0.9
	r.rule.causes[pod] = c
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		pod: {{Root: settings, Row: row,
			Raw: altRaw, Confidence: 0.9,
			Covers: []inventory.EntityID{pod}}}}

	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))

	got := r.only().Cause
	require.NotNil(t, got)
	return got
}

// An alternative that scores within the margin below the chosen cause is
// told as a rival.
func TestCauseHasARivalWithinTheMarginBelow(t *testing.T) {
	got := rivalOf(t, 0.80, 0.77)

	require.NotNil(t, got.Rival)
	assert.Equal(t, entity(kube.KindConfigMap, "settings"), got.Rival.Root)
	assert.LessOrEqual(t, got.Score, rootcause.RivalCap)
}

// An alternative that outscores the chosen cause is always a rival, however
// far above it scores: the message must not state the lower one alone.
func TestCauseHasARivalThatOutscoresIt(t *testing.T) {
	got := rivalOf(t, 0.50, 0.95)

	require.NotNil(t, got.Rival)
	assert.Equal(t, entity(kube.KindConfigMap, "settings"), got.Rival.Root)
	assert.LessOrEqual(t, got.Score, rootcause.RivalCap)
}

// An alternative far below the chosen cause is not a rival.
func TestCauseHasNoRivalFarBelow(t *testing.T) {
	got := rivalOf(t, 0.90, 0.30)

	assert.Nil(t, got.Rival)
}

// A workload failing on its own is not a second explanation: it says no
// outside cause was found, so it never makes the chosen cause a hedge.
func TestSelfAlternativeIsNotARival(t *testing.T) {
	got := rivalWithRow(t, 0.80, 0.90, "self")

	assert.Nil(t, got.Rival)
}

// upstreamRival raises one failure explained by a server Deployment
// while the solver also weighed the scheduler at a higher score,
// covering the failure and, when ownPod, the server's own pod.
func upstreamRival(t *testing.T, ownPod bool) *rootcause.CauseRecord {
	t.Helper()
	r := newRig(t, Config{})
	pod := entity(kube.KindPod, "api")
	server := r.ownedPod("storage", "nfs")
	deploy := inventory.CoreID(kube.KindDeployment, "storage", "nfs")
	c := r.cause(pod, deploy, "the server is down")
	c.Raw, c.Confidence = 0.70, 0.9
	r.rule.causes[pod] = c
	covers := []inventory.EntityID{pod}
	if ownPod {
		covers = append(covers, server)
	}
	r.rule.alternatives = map[inventory.EntityID][]explain.Cause{
		pod: {{Root: inventory.CoreID(
			explain.KindScheduling, "", "Insufficient memory"),
			Row: "scheduler-capacity", Raw: 0.95, Confidence: 0.9,
			Covers: covers}}}

	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))

	got := r.only().Cause
	require.NotNil(t, got)
	return got
}

// What keeps the cause's own pod failing is the cause's cause, a step
// of its chain, not a second explanation.
func TestRivalUpstreamOfTheCauseIsNotARival(t *testing.T) {
	assert.Nil(t, upstreamRival(t, true).Rival)
}

// The same alternative that leaves the cause's pods alone is a rival.
func TestRivalBesideTheCauseIsStillARival(t *testing.T) {
	assert.NotNil(t, upstreamRival(t, false).Rival)
}

// A pod the cause explains itself, as a rollout explains its own pods,
// is a failure both claim, not one upstream of the cause.
func TestExplainsOwnPodsLeavesOutPodsTheCauseExplains(t *testing.T) {
	r := newRig(t, Config{})
	pod := r.ownedPod("shop", "checkout")
	cause := explain.Cause{
		Root:   inventory.CoreID(kube.KindDeployment, "shop", "checkout"),
		Covers: []inventory.EntityID{pod}}
	alt := explain.Cause{Root: entity(kube.KindSecret, "keys"),
		Covers: []inventory.EntityID{pod}}

	assert.False(t, explainsOwnPods(r.model, alt, cause))
	cause.Covers = nil
	assert.True(t, explainsOwnPods(r.model, alt, cause))
}

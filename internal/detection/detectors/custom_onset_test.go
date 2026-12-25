package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var onsetSource = inventory.EntityID{Group: "source.toolkit.fluxcd.io",
	Kind: "gitrepository", Namespace: "shop", Name: "src"}

// readyIs is a custom object whose Ready condition has status since at.
func readyIs(
	m *inventory.Model, id inventory.EntityID, status string, at time.Time,
	extra map[string]inventory.Value,
) {
	key := kube.ConditionKey("Ready")
	attributes := map[string]inventory.Value{
		kube.AttrCustom:                inventory.Bool(true),
		key:                            inventory.Text(status),
		key + kube.AttrConditionSince:  inventory.Time(at),
		key + kube.AttrConditionReason: inventory.Text("GitOperationFailed"),
	}
	for name, value := range extra {
		attributes[name] = value
	}
	m.Apply(inventory.Observation{Kind: inventory.Observed, At: at,
		Entity: id, Attributes: attributes})
}

// A controller that tries again every minute moves the condition's time
// each time: the failure is as old as its first showing.
func TestRetriedConditionKeepsItsFirstTime(t *testing.T) {
	m := inventory.NewModel(inventory.Options{})
	registry := detection.NewRegistry(nil, Custom{})
	found := 0
	for minute := range 4 {
		at := t0.Add(time.Duration(minute) * time.Minute)
		readyIs(m, onsetSource, "Unknown", at, nil)
		registry.Evaluate(m, at, onsetSource)
		at = at.Add(5 * time.Second)
		readyIs(m, onsetSource, "False", at, nil)
		found = len(registry.Evaluate(m, at, onsetSource).Findings)
	}
	assert.Equal(t, 1, found)
}

// A failed condition set after the spec changed answers it, whatever
// generation the controller says it observed.
func TestFailedConditionAnswersTheLatestSpec(t *testing.T) {
	m := inventory.NewModel(inventory.Options{})
	generation := map[string]inventory.Value{
		kube.AttrGeneration:  inventory.Number(1),
		kube.AttrObservedGen: inventory.Number(-1)}
	readyIs(m, onsetSource, "Unknown", t0, generation)
	later := t0.Add(DefaultGenerationGrace)
	assert.Contains(t, modes(evaluate(Generic{}, m, later, onsetSource,
		nil).Findings), "NotReconciling")

	readyIs(m, onsetSource, "False", t0.Add(time.Minute), generation)
	assert.NotContains(t, modes(evaluate(Generic{}, m, later,
		onsetSource, nil).Findings), "NotReconciling")
}

// The maker of a Secret a pod waits for is judged at once; one nothing
// waits for keeps its grace.
func TestNeededMakerIsJudgedAtOnce(t *testing.T) {
	maker := inventory.EntityID{Group: "external-secrets.io",
		Kind: "externalsecret", Namespace: "shop", Name: "creds"}
	secret := inventory.CoreID(kube.KindSecret, "shop", "creds")
	m := inventory.NewModel(inventory.Options{})
	readyIs(m, maker, "False", t0, nil)
	m.Apply(inventory.Observation{Kind: inventory.Related, At: t0,
		Entity: maker, Relation: inventory.Produces,
		Targets: []inventory.EntityID{secret}})
	now := t0.Add(time.Second)
	assert.Empty(t, evaluate(Custom{}, m, now, maker, nil).Findings)

	pod := inventory.CoreID(kube.KindPod, "shop", "web-1")
	m.Apply(inventory.Observation{Kind: inventory.Related, At: t0,
		Entity: pod, Relation: inventory.References,
		Targets: []inventory.EntityID{secret}})
	assert.Len(t, evaluate(Custom{}, m, now, maker, nil).Findings, 1)
}

// A Ready that only names another condition is told by that one's message.
func TestReadyPointsAtTheConditionThatSaysWhy(t *testing.T) {
	claim := inventory.EntityID{Group: "karpenter.sh", Kind: "nodeclaim",
		Name: "batch-x7k2p"}
	m := inventory.NewModel(inventory.Options{})
	readyIs(m, claim, "False", t0, map[string]inventory.Value{
		kube.ConditionKey("Ready") + kube.AttrConditionMessage: inventory.
			Text("Launched=Unknown, Registered=Unknown"),
		kube.ConditionKey("Launched") + kube.AttrConditionMessage: inventory.
			Text("insufficient capacity")})
	got := evaluate(Custom{}, m, t0.Add(time.Hour), claim, nil).Findings
	assert.Len(t, got, 1)
	assert.Contains(t, got[0].Evidence, detection.Evidence{
		Label: "message", Value: "insufficient capacity"})
}

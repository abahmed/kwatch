package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// blindFixture holds a view with one blind candidate over failure and
// the candidates ranked against it.
func blindFixture(t *testing.T) (*view, inventory.EntityID, []scored) {
	t.Helper()
	f := newFixture(t)
	failure := inventory.CoreID(kube.KindPod, "shop", "p")
	other := inventory.CoreID(kube.KindPod, "shop", "q")
	v := newView(f.snapshot())
	covering := func(name string, raw float64,
		effects ...inventory.EntityID) scored {
		c := &candidate{id: inventory.CoreID(kube.KindNode, "", name),
			covers: map[inventory.EntityID]coverage{}}
		for _, effect := range effects {
			c.setCover(effect, coverage{})
		}
		return scored{c: c, raw: raw, confidence: raw}
	}
	blind := covering("blind", 0.8, failure)
	v.blind[blind.c.id] = blindNote{raw: 0.8,
		effects: []inventory.EntityID{failure}, notes: []string{"services"}}
	blind.raw, blind.confidence = HiddenCauseMaxConfidence,
		HiddenCauseMaxConfidence
	return v, failure, []scored{blind, covering("weaker", 0.6, failure),
		covering("stronger", 0.9, failure), covering("apart", 0.6, other)}
}

// A cause that scored less than the blind one over the same failure is
// held back with it; a stronger one, or one over other failures, is not.
func TestHiddenUpstreamHoldsRivalsBelowTheBlindCause(t *testing.T) {
	v, failure, ranked := blindFixture(t)

	got := v.holdRivals(ranked)

	for _, s := range got {
		held := s.confidence <= HiddenCauseMaxConfidence
		want := s.c.id.Name == "blind" || s.c.id.Name == "weaker"
		if held != want {
			t.Errorf("%s: held = %v (confidence %.2f), want %v",
				s.c.id.Name, held, s.confidence, want)
		}
	}
	if notes := v.unverified[failure]; len(notes) != 1 ||
		notes[0] != "services" {
		t.Errorf("unverified = %v, want [services]", notes)
	}
}

// The blind candidate itself is left as the gate capped it.
func TestHiddenUpstreamRivalOfNoneIsNoRival(t *testing.T) {
	v, _, ranked := blindFixture(t)
	if _, ok := v.rivalOf(ranked[0]); ok {
		t.Fatal("the blind candidate is its own rival")
	}
	if _, ok := v.rivalOf(ranked[2]); ok {
		t.Fatal("a stronger candidate is held back")
	}
}

// A webhook that rejects, read while the Services behind it are
// unreadable, leaves the Deployments whose creates it refuses without
// a cause: they are not blamed for what the webhook may have done.
func TestHiddenUpstreamDoesNotPromoteTheWorkloadItself(t *testing.T) {
	tc := familyCase(t, RuleWebhookRejects,
		"validatingwebhookconfiguration//policy")
	f := newFixture(t)
	effect := tc.build(f)
	for _, name := range []string{"api", "service-a"} {
		f.change(inventory.CoreID(kube.KindDeployment, "shop", name), 1,
			"spec.template")
	}

	e := Explain(hide(f.snapshot(), kube.KindService))

	requireNoted(t, e, effect, "services")
}

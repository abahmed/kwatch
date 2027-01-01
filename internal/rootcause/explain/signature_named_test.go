package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// stormSignature is the failure signature signatureStorm's pods share.
func stormSignature() inventory.EntityID {
	return inventory.CoreID(KindFailureSignature, "", signatureName(
		normalizeSignature("panic: license check failed for tenant 0")))
}

// An error an open incident already names keeps the failures that still
// share it when one of its workloads says something else: two workloads
// are enough to keep it, three to name it.
func TestNamedSignatureKeepsTwoWorkloads(t *testing.T) {
	f := newFixture(t)
	effects := signatureStorm(f, 2)
	s := f.snapshot()
	s.Named = map[inventory.EntityID]bool{stormSignature(): true}

	e := Explain(s)

	for _, effect := range effects {
		requireCause(t, e, effect, stormSignature().String())
	}
}

// One workload alone shares its error with nobody, named or not.
func TestNamedSignatureNeedsAnotherWorkload(t *testing.T) {
	f := newFixture(t)
	effects := signatureStorm(f, 1)
	s := f.snapshot()
	s.Named = map[inventory.EntityID]bool{stormSignature(): true}

	c, ok := Explain(s).CauseOf(effects[0])

	if ok && c.Root.Kind == KindFailureSignature {
		t.Fatalf("one workload kept a signature incident: %v", c.Root)
	}
}

// Naming another error still takes three workloads.
func TestOtherNamedSignatureKeepsNothing(t *testing.T) {
	f := newFixture(t)
	effects := signatureStorm(f, 2)
	s := f.snapshot()
	other := inventory.CoreID(KindFailureSignature, "",
		"error: cannot connect to the cache servers")
	s.Named = map[inventory.EntityID]bool{other: true}

	c, ok := Explain(s).CauseOf(effects[0])

	if ok && c.Root.Kind == KindFailureSignature {
		t.Fatalf("two workloads made a signature incident: %v", c.Root)
	}
}

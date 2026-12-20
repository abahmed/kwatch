package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A cause held back for an unreadable kind states nothing, and still
// anchors the failures it covered, as it did when it was stated.
func TestHeldCauseKeepsTheFailuresItCoveredTogether(t *testing.T) {
	root := "apiservice//v1beta1.metrics.k8s.io"
	tc := familyCase(t, "metrics-api-down", root)
	f := newFixture(t)
	effect := tc.build(f)

	e := Explain(hide(f.snapshot(), kube.KindService))

	if _, ok := e.CauseOf(effect); ok {
		t.Fatal("a cause is stated with the Service unreadable")
	}
	for _, area := range e.Areas {
		for _, held := range area.Held {
			if held.Root.String() == root &&
				containsID(held.Covers, effect) {
				return
			}
		}
	}
	t.Fatalf("areas = %+v, want %s held over %s", e.Areas, root, effect)
}

// With everything readable nothing is held.
func TestNothingIsHeldWhenTheKindIsReadable(t *testing.T) {
	tc := familyCase(t, "metrics-api-down",
		"apiservice//v1beta1.metrics.k8s.io")
	f := newFixture(t)
	tc.build(f)
	for _, area := range f.explain().Areas {
		if len(area.Held) != 0 {
			t.Fatalf("held = %+v, want none", area.Held)
		}
	}
}

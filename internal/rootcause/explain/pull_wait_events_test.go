package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The kubelet gives the reason of a failed pull in an event, and the
// back-off replaces it in the container's status. A kwatch that cannot
// read events never heard the reason, so the silence of several images
// blames no registry: the login, the node or the tag may be why.
func TestPullSilenceBlamesNoRegistryWhenEventsAreUnreadable(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, MinSilentImages+1, backoffOnly)
	failingFor(f, 4*PullReasonWait)
	if !blamesRegistry(f, first) {
		t.Fatal("the fixture no longer blames the registry with events")
	}
	s := f.snapshot()
	s.Verifiable = func(kind inventory.Kind) bool {
		return kind != kube.KindEvent
	}
	if c, ok := Explain(s).CauseOf(first); ok &&
		c.Root.Kind == kube.KindRegistry {
		t.Errorf("silence blamed %s with events unreadable", c.Root)
	}
}

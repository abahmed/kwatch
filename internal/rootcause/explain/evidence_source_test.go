package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// withEvidenceSources runs f with only the given sources registered.
func withEvidenceSources(t *testing.T, sources []evidenceSource) {
	t.Helper()
	saved := evidenceSources
	evidenceSources = sources
	t.Cleanup(func() { evidenceSources = saved })
}

func TestEvidenceModesConsultsRegisteredSource(t *testing.T) {
	asked := 0
	withEvidenceSources(t, nil)
	registerEvidence(evidenceSource{name: "fake",
		kind: KindExternalEndpoint, link: LinkCalls,
		modes: func(_ *view, _, _ inventory.EntityID) []modeHealth {
			asked++
			return pseudoFailing("Fake")
		}})
	endpoint := inventory.CoreID(KindExternalEndpoint, "", "db:5432")
	v := &view{}

	if got := v.evidenceModes(endpoint, inventory.EntityID{},
		LinkCalls); len(got) != 1 || asked != 1 {
		t.Fatalf("registered source: modes %v, asked %d", got, asked)
	}
	for name, id := range map[string]inventory.EntityID{
		"another kind": inventory.CoreID("Pod", "ns", "p"),
	} {
		if got := v.evidenceModes(id, inventory.EntityID{},
			LinkCalls); got != nil || asked != 1 {
			t.Errorf("%s: modes %v, asked %d", name, got, asked)
		}
	}
	if got := v.evidenceModes(endpoint, inventory.EntityID{},
		LinkBacks); got != nil || asked != 1 {
		t.Errorf("another link: modes %v, asked %d", got, asked)
	}
}

func TestEvidenceModesWithoutSourceSaysNothing(t *testing.T) {
	withEvidenceSources(t, nil)
	endpoint := inventory.CoreID(KindExternalEndpoint, "", "db:5432")
	if got := (&view{}).evidenceModes(endpoint, inventory.EntityID{},
		LinkCalls); got != nil {
		t.Fatalf("no source registered, got %v", got)
	}
}

func TestEvidenceModesFirstAnswerWins(t *testing.T) {
	quiet := func(*view, inventory.EntityID, inventory.EntityID) []modeHealth {
		return nil
	}
	withEvidenceSources(t, nil)
	registerEvidence(evidenceSource{name: "quiet", kind: AnyKind,
		link: LinkBacks, modes: quiet})
	registerEvidence(evidenceSource{name: "loud", kind: AnyKind,
		link: LinkBacks, modes: func(*view, inventory.EntityID,
			inventory.EntityID) []modeHealth {
			return pseudoFailing("Loud")
		}})
	if got := (&view{}).evidenceModes(inventory.CoreID("Pod", "ns", "p"),
		inventory.EntityID{}, LinkBacks); len(got) != 1 {
		t.Fatalf("want the loud source's mode, got %v", got)
	}
}

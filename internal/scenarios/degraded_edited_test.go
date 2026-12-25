package scenarios

import "testing"

// editedBeforeStartScenarios edit a Secret or ConfigMap that pods read
// and roll them out later. A kwatch that starts between the two never
// saw the edit as an event; it dates it from the object's managed
// fields, so the rollout is not blamed instead (class D of the
// degraded known list).
var editedBeforeStartScenarios = []string{
	"borderline-init-after-rotation",
	"coupled-silent-config-fault-state",
	"coupled-silent-secret-fault-secret",
	"errdict-password-rejected-secret",
	"heldout-pull-secret-rotated",
}

func TestLateStartBlamesAnEditMadeBeforeStart(t *testing.T) {
	t.Parallel()
	byName := map[string]restoreScenario{}
	for _, s := range restoreScenarios(t) {
		byName[s.name] = s
	}
	for _, name := range editedBeforeStartScenarios {
		s, ok := byName[name]
		if !ok {
			t.Fatalf("scenario %s is gone", name)
		}
		log, e, base := replayScenario(t, s.dir, s.name)
		owners := ownershipOf(log)
		for _, d := range degradationsOf(log, e, base) {
			if d.family != "late-start" {
				continue
			}
			got, err := runDegraded(d)
			if err != nil {
				t.Fatalf("%s (%s): %v", name, d.label, err)
			}
			for _, h := range honestyHits(e, owners, base, got,
				d.family) {
				t.Errorf("%s (%s): %s %s", name, d.label, h.kind,
					h.detail)
			}
		}
	}
}

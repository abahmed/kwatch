package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// blindNote is what a candidate that stands on an unreadable kind could
// not check, kept to hold back the causes ranked below it.
type blindNote struct {
	// raw is the candidate's score before the cap.
	raw float64
	// effects are the failures the candidate covers.
	effects []inventory.EntityID
	notes   []string
}

// holdRivals caps the candidates ranked below a candidate that was
// capped for an unreadable kind, when it covers all their failures. The
// unreadable kind may be why those failures happen, so a cause that
// scored less than the blind one is no better placed to be stated: it
// would be promoted only because the stronger one could not be checked.
// It records on their failures what is unreadable.
func (v *view) holdRivals(ranked []scored) []scored {
	for i, s := range ranked {
		note, ok := v.rivalOf(s)
		if !ok {
			continue
		}
		for _, effect := range s.c.direct() {
			v.unverified[effect] = rootcause.MergeUnverified(
				v.unverified[effect], note.notes)
		}
		ranked[i].raw = min(s.raw, HiddenCauseMaxConfidence)
		ranked[i].confidence = min(s.confidence, HiddenCauseMaxConfidence)
	}
	return ranked
}

// within reports a non-empty list all of whose failures are in set.
func within(list, set []inventory.EntityID) bool {
	for _, id := range list {
		if !slices.Contains(set, id) {
			return false
		}
	}
	return len(list) > 0
}

// rivalOf finds the blind candidate that outscored s and covers every
// failure s covers: s would be stated only for lack of it.
func (v *view) rivalOf(s scored) (blindNote, bool) {
	if _, blind := v.blind[s.c.id]; blind ||
		!rootcause.AtLeast(s.confidence, ConfidenceFloor) {
		return blindNote{}, false
	}
	ids := make([]inventory.EntityID, 0, len(v.blind))
	for id := range v.blind {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b inventory.EntityID) int {
		return strings.Compare(a.String(), b.String())
	})
	var best blindNote
	found := false
	for _, id := range ids {
		note := v.blind[id]
		if note.raw < s.raw || !within(s.c.direct(), note.effects) {
			continue
		}
		if !found || note.raw > best.raw {
			best, found = note, true
		}
	}
	return best, found
}

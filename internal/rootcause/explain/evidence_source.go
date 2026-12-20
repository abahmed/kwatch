package explain

import "github.com/abahmed/kwatch/internal/inventory"

// An evidence source is knowledge that does not come from findings or
// the propagation table: what a probe saw of an endpoint, what a metrics
// backend measured about a workload. Each source writes it into the
// inventory (an attribute or a noted observation) and the engine reads
// it back here, never querying the source itself.
//
// Sources enter the engine at different layers, and only the layer they
// share is unified:
//
//   - Pseudo modes of a hop (this file). A source registers an
//     evidenceSource from its own init(); the view asks the registry at
//     the one place that reads the modes of that kind of hop.
//   - Score adjustments are a scorer: append it to scorers from init()
//     (scorer_metrics.go).
//   - Detector findings (node health) are not in explain at all: the
//     source is a function called from its entity's Detect, see
//     doc.go.
type evidenceSource struct {
	// name says which source it is, for tests and traces.
	name string
	// kind is the kind of entity the source reads; AnyKind reads any.
	kind inventory.Kind
	// link is the hop the entity is reached by.
	link LinkType
	// modes reads the source's evidence about id as the cause of effect
	// and returns the pseudo modes it puts id in, or nil to say nothing.
	// It must be a pure read of the view, and it must not overlap
	// another source of the same kind and link: the first to answer
	// wins, in registration order.
	modes func(v *view, id, effect inventory.EntityID) []modeHealth
}

// evidenceSources are the registered sources, in registration order.
var evidenceSources []evidenceSource

// registerEvidence adds a source; call it from init().
func registerEvidence(s evidenceSource) {
	evidenceSources = append(evidenceSources, s)
}

// evidenceModes asks the sources registered for id's kind and the link
// it is reached by, and returns the first answer. No source, or none
// with something to say, is nil: the caller's other reads go on.
func (v *view) evidenceModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	for _, s := range evidenceSources {
		if s.link != link || (s.kind != AnyKind && s.kind != id.Kind) {
			continue
		}
		if modes := s.modes(v, id, effect); len(modes) > 0 {
			return modes
		}
	}
	return nil
}

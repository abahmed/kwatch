package release

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// blamable reports an incident that may speak against a release of
// workload id: it is about the workload (its root or a member) and is
// not rooted in another namespace (foreignRoot).
func blamable(
	model inventory.Reader, p incident.Incident, id inventory.EntityID,
) bool {
	return !foreignRoot(model, p, id) && about(model, p, id)
}

// foreignRoot reports an incident rooted at an object of another
// namespace than workload id. It is the story of that object: the
// workload's pods among its members are what it affects, not a release
// that went wrong, and failing at the same time is no causal link.
func foreignRoot(
	model inventory.Reader, p incident.Incident, id inventory.EntityID,
) bool {
	return p.Root.Namespace != "" && p.Root.Namespace != id.Namespace &&
		!ownedBy(model, p.Root, id)
}

// unlinkStale drops r's link to an incident whose cause was revised
// since to a root of another namespace. The bad verdict the link set
// goes with it, so the look judges the release afresh.
func unlinkStale(r *Record, v View, id inventory.EntityID) {
	if r.Incident == "" {
		return
	}
	for _, p := range v.Incidents {
		if p.ID == r.Incident && foreignRoot(v.Model, p, id) {
			r.Incident, r.Verdict = "", ""
			return
		}
	}
}

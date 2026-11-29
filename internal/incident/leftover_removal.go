package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The leftovers of one removed install are one incident. Low findings
// link as leftover_link.go says. A finding that is not low alone, such
// as a webhook that fails closed and calls the Service of a removed
// control plane, keeps its own incident while its backend is only
// stopped: a stopped controller may come back, and what it blocks is
// news of its own. When the install is gone (its workload or Service
// does not exist, no workload is left behind its Service, or its Helm
// release is stuck uninstalling) the webhook is one more thing it left
// behind: it joins the group, and the group takes the tier of its
// loudest member.

// removalClue is the clue of a webhook finding that is not low alone
// about a backend that is gone or has nothing ready: anchored at the
// Service it calls. ok is false for any other finding.
func removalClue(
	model inventory.Reader, f detection.Finding,
) (leftoverClue, bool) {
	if f.Advisory || lowAlone(f) || !f.Leftover.IsZero() ||
		(f.Reason != reasons.WebhookBackendNotFound &&
			f.Reason != reasons.WebhookNoEndpoints) {
		return leftoverClue{}, false
	}
	backend := calledBackend(model, f)
	if backend.IsZero() {
		return leftoverClue{}, false
	}
	return leftoverClue{key: f.Key(), entity: f.Entity, anchor: backend,
		scope: backend.Namespace, names: anchorNames(model, backend),
		domains: webhookDomains(model, f.Entity),
		releases: splitMarks(textAttr(model, f.Entity,
			kube.AttrRelease))}, true
}

// calledBackend is the Service a webhook finding is about: of the
// Services its configuration calls, the first by name that does not
// exist for a backend that is gone, else the first by name.
func calledBackend(
	model inventory.Reader, f detection.Finding,
) inventory.EntityID {
	called := slices.Clone(model.Related(f.Entity, inventory.Serves,
		inventory.Outgoing))
	slices.SortFunc(called, compareIDs)
	if f.Reason == reasons.WebhookBackendNotFound {
		for _, id := range called {
			if !model.Exists(id) {
				return id
			}
		}
	}
	if len(called) == 0 {
		return inventory.EntityID{}
	}
	return called[0]
}

// removalMarks marks the findings of each linked group of all clues,
// low or not, whose root was removed: every low one, and every other
// one whose own backend is not already that root. A webhook already
// placed at the root it calls needs no mark: its incident is the
// root's. removed lists the keys of the findings marked that are not
// low alone.
func removalMarks(
	model inventory.Reader, clues []leftoverClue,
	marks map[detection.Key]inventory.EntityID,
) (removed map[detection.Key]bool) {
	for _, group := range linkClues(clues) {
		root, ok := groupRoot(group)
		if !ok || objects(group) < minLeftovers ||
			!rootRemoved(model, root) || allLow(group) {
			continue
		}
		for _, c := range group {
			switch {
			case c.low:
				marks[c.key] = root
			case c.anchor != root:
				marks[c.key] = root
				if removed == nil {
					removed = map[detection.Key]bool{}
				}
				removed[c.key] = true
			}
		}
	}
	return removed
}

// allLow reports a group of low clues only: the first pass marked it.
func allLow(group []leftoverClue) bool {
	for _, c := range group {
		if !c.low {
			return false
		}
	}
	return true
}

// rootRemoved reports a root of leftovers that was removed: a Helm
// release (only one stuck uninstalling roots a group), a workload or
// Service that does not exist, or a Service no workload of its
// namespace selects any more.
func rootRemoved(model inventory.Reader, root inventory.EntityID) bool {
	switch {
	case root.Kind == kube.KindHelmRelease:
		return true
	case IsWorkload(root.Kind):
		return !model.Exists(root)
	case root.Kind == kube.KindService:
		return !model.Exists(root) || !selectedByWorkload(model, root)
	}
	return false
}

// selectedByWorkload reports a workload of service's namespace whose
// pods service selects.
func selectedByWorkload(
	model inventory.Reader, service inventory.EntityID,
) bool {
	for _, kind := range kube.WorkloadKinds {
		for _, id := range model.EntitiesIn(kind, service.Namespace) {
			e, ok := model.Entity(id)
			if ok && slices.Contains(kube.ServicesSelecting(model, e),
				service) {
				return true
			}
		}
	}
	return false
}

// groupable reports a finding that may be grouped as a leftover: one
// that is low alone, or one this solve marked a leftover of a removed
// install (removalMarks).
func (m *Manager) groupable(f detection.Finding) bool {
	return lowAlone(f) || m.removals[f.Key()]
}

// leftoverRootGone reports a leftover group of p rooted at a workload
// or Service that does not exist (Incident.RootMissing): it was
// removed, so it is worded as removed, never as a controller that has
// no ready pods. It is recomputed with the impact.
func leftoverRootGone(model inventory.Reader, p *Incident) bool {
	if model == nil || !(IsWorkload(p.Root.Kind) ||
		p.Root.Kind == kube.KindService) || model.Exists(p.Root) {
		return false
	}
	_, ok := p.Leftovers()
	return ok
}

// LowAlone reports a finding that alone would only reach the digest.
func LowAlone(f detection.Finding) bool { return lowAlone(f) }

package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// releaseStays reports a failed Helm release in the announced incident
// previous of a workload it deploys, when nothing explains the release any
// more. A release keeps its failed status until the next upgrade, long
// after the pods it waited for are up: that is the end of the same story,
// not a failure of its own.
func (m *Manager) releaseStays(
	previous string, s detection.Finding, where placement,
) bool {
	p := m.incidents[previous]
	return p != nil && m.model != nil && wasAnnounced(p) &&
		s.Entity.Kind == kube.KindHelmRelease &&
		where.cause == nil && where.root == s.Entity &&
		slices.Contains(m.model.Related(p.Root, inventory.DeployedBy,
			inventory.Outgoing), s.Entity)
}

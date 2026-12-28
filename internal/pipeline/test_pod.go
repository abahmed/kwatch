package pipeline

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// withTestPod marks a decision about a Pod labelled as a test, so its
// message says that it is one.
func (a *announcer) withTestPod(d incident.Decision) incident.Decision {
	if a.history == nil {
		return d
	}
	root, ok := a.history.Entity(d.Incident.Root)
	d.Facts.TestPod = ok && kube.IsTestPod(root)
	return d
}

package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// onlyCertificate reports a missing Secret that an effect uses while the
// Service it routes to is missing too. Without the certificate the route
// still answers, with a default one; without the Service it does not, so
// the Secret does not explain that the route is down.
func (v *view) onlyCertificate(id, effect inventory.EntityID) bool {
	return id.Kind == kube.KindSecret && slices.ContainsFunc(
		v.s.Findings[effect], func(f detection.Finding) bool {
			return f.Mode == detection.ModeBackendMissing
		})
}

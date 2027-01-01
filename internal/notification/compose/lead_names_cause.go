package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// namesCause reports a symptom state that names the cause's root, or an
// object on the cause's chain that is not the subject's own: "api
// references api-tls, which does not exist" names the Certificate the
// missing issuer leaves unmade. The cause explains that object, so the
// lead says the subject's state words and the cause says the rest.
func namesCause(f caseFacts, subject inventory.EntityID, state string) bool {
	cause := f.p.Cause
	if cause.Root.Name != "" && strings.Contains(state, cause.Root.Name) {
		return true
	}
	for _, id := range cause.Chain {
		if id.Name == "" || id == subject || f.owns(subject, id) {
			continue
		}
		if strings.Contains(state, id.Name) {
			return true
		}
	}
	return false
}
